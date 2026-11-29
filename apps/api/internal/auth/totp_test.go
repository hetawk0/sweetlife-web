package auth

import (
	"encoding/base32"
	"strings"
	"testing"
	"time"
)

func TestVerifyTOTPUsesAdjacentTimeStepWindow(t *testing.T) {
	t.Parallel()

	secret := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString([]byte("12345678901234567890"))
	if !VerifyTOTP(secret, "287082", time.Unix(59, 0)) {
		t.Fatal("expected RFC 6238 test code to be valid")
	}
	if VerifyTOTP(secret, "287082", time.Unix(150, 0)) {
		t.Fatal("expected code outside the accepted time window to be invalid")
	}
	if VerifyTOTP(secret, "28x082", time.Unix(59, 0)) {
		t.Fatal("expected non-numeric code to be invalid")
	}
	if VerifyTOTP(secret, "28708", time.Unix(59, 0)) {
		t.Fatal("expected code with an invalid length to be rejected")
	}
}

func TestTOTPSecretEncryptionAuthenticatesCiphertext(t *testing.T) {
	t.Parallel()

	key := []byte(strings.Repeat("k", 32))
	encrypted, err := EncryptTOTPSecret(key, "JBSWY3DPEHPK3PXP")
	if err != nil {
		t.Fatalf("encrypt secret: %v", err)
	}
	decrypted, err := DecryptTOTPSecret(key, encrypted)
	if err != nil {
		t.Fatalf("decrypt secret: %v", err)
	}
	if decrypted != "JBSWY3DPEHPK3PXP" {
		t.Fatalf("decrypted secret = %q", decrypted)
	}

	encrypted[len(encrypted)-1] ^= 0xff
	if _, err := DecryptTOTPSecret(key, encrypted); err == nil {
		t.Fatal("expected modified ciphertext to fail authentication")
	}
}

func TestTOTPSecretGenerationProducesValidBase32(t *testing.T) {
	t.Parallel()

	secret, err := NewTOTPSecret()
	if err != nil {
		t.Fatalf("generate secret: %v", err)
	}
	decoded, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(secret)
	if err != nil {
		t.Fatalf("decode generated secret: %v", err)
	}
	if len(decoded) != totpSecretBytes {
		t.Fatalf("secret is %d bytes, want %d", len(decoded), totpSecretBytes)
	}
}
