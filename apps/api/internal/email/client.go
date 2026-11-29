package email

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/mail"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	defaultAPIURL    = "https://es.ekddigital.com/api/v1"
	defaultTimeout   = 10 * time.Second
	maxResponseBytes = 32 * 1024
	maxBodyBytes     = 256 * 1024
	maxRecipients    = 50
	maxTags          = 10
)

var ErrNotConfigured = errors.New("EKDSend is not configured")

type Config struct {
	APIKey  string
	APIURL  string
	From    string
	Timeout time.Duration
}

type Message struct {
	To             []string
	Subject        string
	HTML           string
	Text           string
	Tags           []string
	IdempotencyKey string
}

type Receipt struct {
	ID       string `json:"id"`
	Status   string `json:"status"`
	QueuedAt string `json:"queuedAt"`
}

type Client struct {
	apiKey     string
	endpoint   string
	from       string
	httpClient *http.Client
}

type RequestError struct {
	StatusCode int
	RequestID  string
}

func (e *RequestError) Error() string {
	if e.RequestID == "" {
		return fmt.Sprintf("EKDSend returned HTTP %d", e.StatusCode)
	}
	return fmt.Sprintf("EKDSend returned HTTP %d (request ID %s)", e.StatusCode, e.RequestID)
}

func NewClient(cfg Config, httpClient *http.Client) (*Client, error) {
	apiKey := strings.TrimSpace(cfg.APIKey)
	if apiKey == "" {
		return nil, ErrNotConfigured
	}
	if len(apiKey) > 512 || strings.ContainsAny(apiKey, " \t\r\n") {
		return nil, errors.New("invalid EKDSend API key configuration")
	}

	from, err := canonicalAddress(strings.TrimSpace(cfg.From))
	if err != nil {
		return nil, fmt.Errorf("invalid EKDSend sender address: %w", err)
	}

	apiURL := strings.TrimSpace(cfg.APIURL)
	if apiURL == "" {
		apiURL = defaultAPIURL
	}
	parsedURL, err := url.Parse(apiURL)
	if err != nil || parsedURL.Host == "" || parsedURL.User != nil || parsedURL.RawQuery != "" || parsedURL.Fragment != "" {
		return nil, errors.New("invalid EKDSend API URL")
	}
	if parsedURL.Scheme != "https" && !(parsedURL.Scheme == "http" && isLoopback(parsedURL.Hostname())) {
		return nil, errors.New("EKDSend API URL must use HTTPS except for loopback development")
	}
	endpoint := strings.TrimRight(parsedURL.String(), "/") + "/send"

	timeout := cfg.Timeout
	if timeout == 0 {
		timeout = defaultTimeout
	}
	if timeout < time.Second || timeout > time.Minute {
		return nil, errors.New("EKDSend timeout must be between 1 second and 1 minute")
	}

	disableRedirects := func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	if httpClient == nil {
		httpClient = &http.Client{Timeout: timeout, CheckRedirect: disableRedirects}
	} else {
		clone := *httpClient
		clone.Timeout = timeout
		clone.CheckRedirect = disableRedirects
		httpClient = &clone
	}

	return &Client{
		apiKey:     apiKey,
		endpoint:   endpoint,
		from:       from,
		httpClient: httpClient,
	}, nil
}

func (c *Client) Send(ctx context.Context, message Message) (Receipt, error) {
	if err := validateMessage(message); err != nil {
		return Receipt{}, err
	}

	payload := struct {
		Type           string   `json:"type"`
		To             []string `json:"to"`
		From           string   `json:"from"`
		Subject        string   `json:"subject"`
		Body           string   `json:"body,omitempty"`
		Text           string   `json:"text,omitempty"`
		Tags           []string `json:"tags,omitempty"`
		IdempotencyKey string   `json:"idempotencyKey,omitempty"`
	}{
		Type:           "email",
		To:             message.To,
		From:           c.from,
		Subject:        message.Subject,
		Body:           message.HTML,
		Text:           message.Text,
		Tags:           message.Tags,
		IdempotencyKey: message.IdempotencyKey,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return Receipt{}, fmt.Errorf("encode EKDSend request: %w", err)
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(body))
	if err != nil {
		return Receipt{}, fmt.Errorf("create EKDSend request: %w", err)
	}
	request.Header.Set("Authorization", "Bearer "+c.apiKey)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")

	response, err := c.httpClient.Do(request)
	if err != nil {
		return Receipt{}, fmt.Errorf("send transactional email: %w", err)
	}
	defer response.Body.Close()

	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		requestID := response.Header.Get("X-Request-ID")
		if len(requestID) > 128 {
			requestID = ""
		}
		return Receipt{}, &RequestError{StatusCode: response.StatusCode, RequestID: requestID}
	}

	responseBody, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes+1))
	if err != nil {
		return Receipt{}, fmt.Errorf("read EKDSend response: %w", err)
	}
	if len(responseBody) > maxResponseBytes {
		return Receipt{}, errors.New("EKDSend response exceeded the size limit")
	}

	var result struct {
		ID        string `json:"id"`
		MessageID string `json:"messageId"`
		Status    string `json:"status"`
		QueuedAt  string `json:"queuedAt"`
		CreatedAt string `json:"createdAt"`
		Success   *bool  `json:"success"`
	}
	if err := json.Unmarshal(responseBody, &result); err != nil {
		return Receipt{}, fmt.Errorf("decode EKDSend response: %w", err)
	}
	if result.Success != nil && !*result.Success {
		return Receipt{}, errors.New("EKDSend did not accept the email")
	}
	id := result.ID
	if id == "" {
		id = result.MessageID
	}
	if id == "" {
		return Receipt{}, errors.New("EKDSend response is missing the message ID")
	}
	status := result.Status
	if status == "" {
		if result.Success == nil {
			return Receipt{}, errors.New("EKDSend response is missing the message status")
		}
		status = "queued"
	}
	queuedAt := result.QueuedAt
	if queuedAt == "" {
		queuedAt = result.CreatedAt
	}
	return Receipt{ID: id, Status: status, QueuedAt: queuedAt}, nil
}

func validateMessage(message Message) error {
	if len(message.To) == 0 || len(message.To) > maxRecipients {
		return fmt.Errorf("recipient count must be between 1 and %d", maxRecipients)
	}
	for _, recipient := range message.To {
		if strings.TrimSpace(recipient) != recipient {
			return errors.New("recipient address must not contain surrounding whitespace")
		}
		if err := validateAddress(recipient); err != nil {
			return fmt.Errorf("invalid recipient address: %w", err)
		}
	}
	if strings.TrimSpace(message.Subject) == "" || len(message.Subject) > 998 || strings.ContainsAny(message.Subject, "\r\n") {
		return errors.New("subject must be non-empty, at most 998 bytes, and contain no line breaks")
	}
	if message.HTML == "" && message.Text == "" {
		return errors.New("email must include an HTML or text body")
	}
	if len(message.HTML) > maxBodyBytes || len(message.Text) > maxBodyBytes {
		return errors.New("email body exceeds the size limit")
	}
	if !utf8.ValidString(message.HTML) || !utf8.ValidString(message.Text) {
		return errors.New("email body must be valid UTF-8")
	}
	if len(message.Tags) > maxTags {
		return fmt.Errorf("email may have at most %d tags", maxTags)
	}
	for _, tag := range message.Tags {
		if strings.TrimSpace(tag) == "" || len(tag) > 64 {
			return errors.New("email tags must be non-empty and at most 64 bytes")
		}
	}
	if len(message.IdempotencyKey) > 200 || strings.ContainsAny(message.IdempotencyKey, "\r\n") {
		return errors.New("idempotency key is invalid")
	}
	return nil
}

func validateAddress(value string) error {
	_, err := canonicalAddress(value)
	return err
}

func canonicalAddress(value string) (string, error) {
	if value == "" || strings.ContainsAny(value, "\r\n") {
		return "", errors.New("address is required")
	}
	parsed, err := mail.ParseAddress(value)
	if err != nil {
		return "", errors.New("address is invalid")
	}
	if parsed.Address == "" {
		return "", errors.New("address is invalid")
	}
	return parsed.Address, nil
}

func isLoopback(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
