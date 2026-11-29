package notifications

import (
	"bytes"
	"testing"
)

func TestPayloadCipherSealsAndAuthenticatesPayload(t *testing.T) {
	t.Parallel()

	payloadCipher, err := NewPayloadCipher(bytes.Repeat([]byte{7}, 32))
	if err != nil {
		t.Fatalf("create payload cipher: %v", err)
	}
	payload := []byte(`{"actionUrl":"https://sweetlife.example/reset?token=secret"}`)
	payloadContext := PayloadContext{
		Category: "account_security", TemplateKey: "password_reset",
		RecipientEmail: "person@example.test", IdempotencyKey: "password-reset:hash",
	}
	sealed, err := payloadCipher.Seal(payload, payloadContext)
	if err != nil {
		t.Fatalf("seal payload: %v", err)
	}
	if bytes.Contains(sealed, []byte("secret")) {
		t.Fatal("encrypted payload must not contain the plaintext action token")
	}
	opened, err := payloadCipher.Open(sealed, payloadContext)
	if err != nil || !bytes.Equal(opened, payload) {
		t.Fatalf("open payload: value=%q err=%v", opened, err)
	}
	sealed[len(sealed)-1] ^= 1
	if _, err := payloadCipher.Open(sealed, payloadContext); err == nil {
		t.Fatal("tampered payload must fail authentication")
	}
	if _, err := payloadCipher.Open(sealed, PayloadContext{TemplateKey: "user_invitation"}); err == nil {
		t.Fatal("payload must be bound to its recipient and event")
	}
}

func TestPayloadCipherRequiresIndependentKeyMaterialLength(t *testing.T) {
	t.Parallel()

	if _, err := NewPayloadCipher([]byte("short")); err == nil {
		t.Fatal("expected invalid encryption key length to be rejected")
	}
}
