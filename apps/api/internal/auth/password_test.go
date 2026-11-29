package auth

import (
	"encoding/base64"
	"errors"
	"strings"
	"testing"
)

func TestHashAndVerifyPassword(t *testing.T) {
	password := "correct horse battery staple"
	encoded, err := HashPassword(password)
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	if !strings.HasPrefix(encoded, "$argon2id$v=19$m=65536,t=3,p=2$") {
		t.Fatalf("unexpected Argon2id encoding: %q", encoded)
	}

	matched, err := VerifyPassword(password, encoded)
	if err != nil {
		t.Fatalf("verify password: %v", err)
	}
	if !matched {
		t.Fatal("expected password to match")
	}

	matched, err = VerifyPassword("incorrect password", encoded)
	if err != nil {
		t.Fatalf("verify incorrect password: %v", err)
	}
	if matched {
		t.Fatal("expected incorrect password not to match")
	}
}

func TestHashPasswordEnforcesLengthBounds(t *testing.T) {
	if _, err := HashPassword("short"); !errors.Is(err, ErrPasswordTooShort) {
		t.Fatalf("expected short-password error, got %v", err)
	}
	if _, err := HashPassword(strings.Repeat("a", MaxPasswordLength+1)); !errors.Is(err, ErrPasswordTooLong) {
		t.Fatalf("expected long-password error, got %v", err)
	}
	if _, err := HashPassword(string([]byte{0xff})); !errors.Is(err, ErrPasswordInvalidUTF8) {
		t.Fatalf("expected invalid UTF-8 error, got %v", err)
	}
}

func TestValidatePasswordAcceptsEightAndRejectsSevenCharacters(t *testing.T) {
	if err := ValidatePassword("12345678"); err != nil {
		t.Fatalf("expected an eight-character password to be accepted, got %v", err)
	}
	if _, err := HashPassword("12345678"); err != nil {
		t.Fatalf("expected an eight-character password to be hashable, got %v", err)
	}
	if err := ValidatePassword("1234567"); !errors.Is(err, ErrPasswordTooShort) {
		t.Fatalf("expected a seven-character password to be rejected, got %v", err)
	}
}

func TestValidatePasswordCountsUnicodeCodePoints(t *testing.T) {
	if err := ValidatePassword(strings.Repeat("🔐", MinPasswordLength)); err != nil {
		t.Fatalf("expected minimum-length Unicode passphrase to be accepted, got %v", err)
	}
	if err := ValidatePassword(strings.Repeat("é", MaxPasswordLength)); err != nil {
		t.Fatalf("expected maximum-length Unicode passphrase to be accepted, got %v", err)
	}
	if err := ValidatePassword(strings.Repeat("é", MaxPasswordLength+1)); !errors.Is(err, ErrPasswordTooLong) {
		t.Fatalf("expected overlong Unicode passphrase to be rejected, got %v", err)
	}
}

func TestVerifyPasswordRejectsUnsafeHashParameters(t *testing.T) {
	salt := base64.RawStdEncoding.EncodeToString(make([]byte, argonSaltLength))
	digest := base64.RawStdEncoding.EncodeToString(make([]byte, 32))
	encoded := "$argon2id$v=19$m=131073,t=3,p=2$" + salt + "$" + digest

	if _, err := VerifyPassword("password", encoded); err == nil {
		t.Fatal("expected excessive memory parameters to be rejected")
	}
}

func TestVerifyPasswordRejectsMalformedHash(t *testing.T) {
	if _, err := VerifyPassword("password", "not-a-password-hash"); err == nil {
		t.Fatal("expected malformed hash to be rejected")
	}
}
