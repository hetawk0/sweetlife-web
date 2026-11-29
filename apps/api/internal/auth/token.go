package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
)

const opaqueTokenBytes = 32

func NewOpaqueToken() (string, [sha256.Size]byte, error) {
	random := make([]byte, opaqueTokenBytes)
	if _, err := io.ReadFull(rand.Reader, random); err != nil {
		return "", [sha256.Size]byte{}, fmt.Errorf("generate opaque token: %w", err)
	}
	value := base64.RawURLEncoding.EncodeToString(random)
	return value, sha256.Sum256([]byte(value)), nil
}

func HashOpaqueToken(value string) ([sha256.Size]byte, error) {
	if len(value) != base64.RawURLEncoding.EncodedLen(opaqueTokenBytes) {
		return [sha256.Size]byte{}, errors.New("invalid opaque token")
	}
	random, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil || len(random) != opaqueTokenBytes {
		return [sha256.Size]byte{}, errors.New("invalid opaque token")
	}
	return sha256.Sum256([]byte(value)), nil
}
