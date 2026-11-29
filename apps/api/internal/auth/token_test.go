package auth

import (
	"testing"
)

func TestOpaqueTokensAreURLSafeAndHashable(t *testing.T) {
	t.Parallel()

	value, expectedHash, err := NewOpaqueToken()
	if err != nil {
		t.Fatalf("generate token: %v", err)
	}
	actualHash, err := HashOpaqueToken(value)
	if err != nil {
		t.Fatalf("hash token: %v", err)
	}
	if actualHash != expectedHash {
		t.Fatal("hash of generated token does not match")
	}

	otherValue, _, err := NewOpaqueToken()
	if err != nil {
		t.Fatalf("generate second token: %v", err)
	}
	if value == otherValue {
		t.Fatal("generated tokens must be unique")
	}
}

func TestHashOpaqueTokenRejectsMalformedValues(t *testing.T) {
	t.Parallel()

	for _, value := range []string{"", "short", "!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!"} {
		if _, err := HashOpaqueToken(value); err == nil {
			t.Fatalf("expected malformed token %q to be rejected", value)
		}
	}
}
