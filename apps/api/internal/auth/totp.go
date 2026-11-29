package auth

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
)

const (
	totpSecretBytes = 20
	totpCodeLength  = 6
	totpPeriod      = 30 * time.Second
	totpWindow      = 1
)

func NewTOTPSecret() (string, error) {
	secret := make([]byte, totpSecretBytes)
	if _, err := io.ReadFull(rand.Reader, secret); err != nil {
		return "", fmt.Errorf("generate TOTP secret: %w", err)
	}
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(secret), nil
}

func VerifyTOTP(secret, code string, now time.Time) bool {
	if len(code) != totpCodeLength || now.Before(time.Unix(0, 0)) {
		return false
	}
	for _, digit := range code {
		if digit < '0' || digit > '9' {
			return false
		}
	}

	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(strings.ToUpper(secret))
	if err != nil || len(key) == 0 {
		return false
	}

	counter := uint64(now.Unix() / int64(totpPeriod/time.Second))
	valid := 0
	for offset := -totpWindow; offset <= totpWindow; offset++ {
		if offset < 0 && counter < uint64(-offset) {
			continue
		}
		candidate := uint64(int64(counter) + int64(offset))
		expected := totpCode(key, candidate)
		valid |= subtle.ConstantTimeCompare([]byte(expected), []byte(code))
	}
	return valid == 1
}

func EncryptTOTPSecret(key []byte, secret string) ([]byte, error) {
	if len(key) != 32 {
		return nil, errors.New("TOTP encryption key must be 32 bytes")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("create TOTP cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("create TOTP authenticator: %w", err)
	}

	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, fmt.Errorf("generate TOTP nonce: %w", err)
	}
	return gcm.Seal(nonce, nonce, []byte(secret), nil), nil
}

func DecryptTOTPSecret(key, encrypted []byte) (string, error) {
	if len(key) != 32 {
		return "", errors.New("TOTP encryption key must be 32 bytes")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", fmt.Errorf("create TOTP cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("create TOTP authenticator: %w", err)
	}
	if len(encrypted) < gcm.NonceSize()+gcm.Overhead() {
		return "", errors.New("encrypted TOTP secret is invalid")
	}
	nonce, ciphertext := encrypted[:gcm.NonceSize()], encrypted[gcm.NonceSize():]
	secret, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", errors.New("encrypted TOTP secret is invalid")
	}
	return string(secret), nil
}

func totpCode(secret []byte, counter uint64) string {
	var message [8]byte
	binary.BigEndian.PutUint64(message[:], counter)
	mac := hmac.New(sha1.New, secret)
	_, _ = mac.Write(message[:])
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	value := binary.BigEndian.Uint32(sum[offset:offset+4]) & 0x7fffffff
	modulus := uint32(1_000_000)
	code := strconv.FormatUint(uint64(value%modulus), 10)
	return strings.Repeat("0", totpCodeLength-len(code)) + code
}
