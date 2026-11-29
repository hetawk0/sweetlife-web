package notifications

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
)

type PayloadCipher struct {
	aead cipher.AEAD
}

type PayloadContext struct {
	Category       string
	TemplateKey    string
	RecipientEmail string
	IdempotencyKey string
}

func NewPayloadCipher(rootKey []byte) (*PayloadCipher, error) {
	if len(rootKey) != 32 {
		return nil, errors.New("notification encryption root key must be 32 bytes")
	}
	mac := hmac.New(sha256.New, rootKey)
	_, _ = mac.Write([]byte("sweetlife/email-outbox/payload/v1"))
	key := mac.Sum(nil)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("create notification payload cipher: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("create notification payload authenticator: %w", err)
	}
	return &PayloadCipher{aead: aead}, nil
}

func (payloadCipher *PayloadCipher) Seal(plaintext []byte, payloadContext PayloadContext) ([]byte, error) {
	if payloadCipher == nil || payloadCipher.aead == nil {
		return nil, errors.New("notification payload encryption is unavailable")
	}
	nonce := make([]byte, payloadCipher.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("generate notification payload nonce: %w", err)
	}
	return payloadCipher.aead.Seal(nonce, nonce, plaintext, payloadContext.bytes()), nil
}

func (payloadCipher *PayloadCipher) Open(sealed []byte, payloadContext PayloadContext) ([]byte, error) {
	if payloadCipher == nil || payloadCipher.aead == nil {
		return nil, errors.New("notification payload decryption is unavailable")
	}
	if len(sealed) < payloadCipher.aead.NonceSize()+payloadCipher.aead.Overhead() {
		return nil, errors.New("encrypted notification payload is invalid")
	}
	nonce := sealed[:payloadCipher.aead.NonceSize()]
	plaintext, err := payloadCipher.aead.Open(
		nil, nonce, sealed[payloadCipher.aead.NonceSize():], payloadContext.bytes(),
	)
	if err != nil {
		return nil, errors.New("encrypted notification payload authentication failed")
	}
	return plaintext, nil
}

func (payloadContext PayloadContext) bytes() []byte {
	return []byte(
		payloadContext.Category + "\x00" + payloadContext.TemplateKey + "\x00" +
			payloadContext.RecipientEmail + "\x00" + payloadContext.IdempotencyKey,
	)
}
