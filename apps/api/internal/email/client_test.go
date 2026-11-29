package email

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestSendUsesEKDSendUnifiedEndpoint(t *testing.T) {
	t.Parallel()

	const apiKey = "ek_test_example_key"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/send" {
			t.Errorf("unexpected request target: %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer "+apiKey {
			t.Error("expected server-side bearer authorization")
		}

		var payload map[string]any
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Errorf("decode request: %v", err)
		}
		if payload["type"] != "email" || payload["from"] != "mail@example.com" ||
			payload["subject"] != "Reset your password" || payload["idempotencyKey"] != "reset-123" ||
			payload["body"] != "<p>Use your secure reset link.</p>" || payload["text"] != "Use your secure reset link." {
			t.Errorf("unexpected request payload: %#v", payload)
		}
		if _, ok := payload["html"]; ok {
			t.Error("EKDSend HTML content must use the body field")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"success":true,"messageId":"message-123","type":"email","queuedAt":"2026-11-29T00:00:00Z"}`))
	}))
	defer server.Close()

	client, err := NewClient(Config{
		APIKey: apiKey,
		APIURL: server.URL + "/api/v1",
		From:   "Sweet Life <mail@example.com>",
	}, nil)
	if err != nil {
		t.Fatalf("create client: %v", err)
	}

	receipt, err := client.Send(context.Background(), Message{
		To:             []string{"owner@example.com"},
		Subject:        "Reset your password",
		HTML:           "<p>Use your secure reset link.</p>",
		Text:           "Use your secure reset link.",
		IdempotencyKey: "reset-123",
	})
	if err != nil {
		t.Fatalf("send email: %v", err)
	}
	if receipt.ID != "message-123" || receipt.Status != "queued" || receipt.QueuedAt == "" {
		t.Fatalf("unexpected receipt: %#v", receipt)
	}
}

func TestSendDoesNotExposeProviderErrorBody(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-Request-ID", "request-123")
		http.Error(w, "provider response contains private data", http.StatusUnauthorized)
	}))
	defer server.Close()

	client := newTestClient(t, server.URL)
	_, err := client.Send(context.Background(), validMessage())
	var requestErr *RequestError
	if !errors.As(err, &requestErr) || requestErr.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected safe provider status error, got %v", err)
	}
	if strings.Contains(err.Error(), "private data") || requestErr.RequestID != "request-123" {
		t.Fatalf("provider error was not safely represented: %v", err)
	}
}

func TestSendDoesNotFollowRedirects(t *testing.T) {
	t.Parallel()

	var redirected atomic.Bool
	destination := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		redirected.Store(true)
	}))
	defer destination.Close()

	redirector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, destination.URL, http.StatusTemporaryRedirect)
	}))
	defer redirector.Close()

	client, err := NewClient(Config{
		APIKey:  "ek_test_example_key",
		APIURL:  redirector.URL,
		From:    "mail@example.com",
		Timeout: time.Second,
	}, nil)
	if err != nil {
		t.Fatalf("create client: %v", err)
	}

	_, err = client.Send(context.Background(), validMessage())
	var requestErr *RequestError
	if !errors.As(err, &requestErr) || requestErr.StatusCode != http.StatusTemporaryRedirect {
		t.Fatalf("expected redirect response to be rejected, got %v", err)
	}
	if redirected.Load() {
		t.Fatal("client followed redirect and may have exposed credentials")
	}
}

func TestNewClientValidatesConfiguration(t *testing.T) {
	t.Parallel()

	if _, err := NewClient(Config{}, nil); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("expected missing key to return ErrNotConfigured, got %v", err)
	}
	if _, err := NewClient(Config{
		APIKey: "ek_test_key\ninjected",
		From:   "mail@example.com",
	}, nil); err == nil {
		t.Fatal("expected invalid API key characters to be rejected")
	}
	if _, err := NewClient(Config{
		APIKey: "ek_test_example_key",
		APIURL: "http://example.com/api/v1",
		From:   "mail@example.com",
	}, nil); err == nil {
		t.Fatal("expected non-loopback HTTP API URL to be rejected")
	}
}

func TestSendValidatesMessageBeforeNetworkRequest(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("invalid message must not trigger a network request")
	}))
	defer server.Close()

	client := newTestClient(t, server.URL)
	message := validMessage()
	message.Subject = "reset\r\nBcc: other@example.com"
	if _, err := client.Send(context.Background(), message); err == nil {
		t.Fatal("expected invalid subject to be rejected")
	}
}

func newTestClient(t *testing.T, apiURL string) *Client {
	t.Helper()

	client, err := NewClient(Config{
		APIKey: "ek_test_example_key",
		APIURL: apiURL,
		From:   "mail@example.com",
	}, nil)
	if err != nil {
		t.Fatalf("create client: %v", err)
	}
	return client
}

func validMessage() Message {
	return Message{
		To:      []string{"owner@example.com"},
		Subject: "Sweet Life notification",
		Text:    "A secure notification.",
	}
}
