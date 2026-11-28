package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

const (
	MinPasswordLength = 15
	MaxPasswordLength = 128

	argonMemory      = 64 * 1024
	argonIterations  = 3
	argonParallelism = 2
	argonSaltLength  = 16
	argonKeyLength   = 32

	maxVerifyMemory      = 128 * 1024
	maxVerifyIterations  = 6
	maxVerifyParallelism = 4
)

var (
	ErrPasswordTooShort    = errors.New("password is too short")
	ErrPasswordTooLong     = errors.New("password is too long")
	ErrPasswordInvalidUTF8 = errors.New("password must be valid UTF-8")
)

type argonParams struct {
	memory      uint32
	iterations  uint32
	parallelism uint8
}

func HashPassword(password string) (string, error) {
	if err := ValidatePassword(password); err != nil {
		return "", err
	}

	salt := make([]byte, argonSaltLength)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return "", fmt.Errorf("generate password salt: %w", err)
	}

	hash := argon2.IDKey(
		[]byte(password),
		salt,
		argonIterations,
		argonMemory,
		argonParallelism,
		argonKeyLength,
	)
	return fmt.Sprintf(
		"$argon2id$v=19$m=%d,t=%d,p=%d$%s$%s",
		argonMemory,
		argonIterations,
		argonParallelism,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(hash),
	), nil
}

func ValidatePassword(password string) error {
	if !utf8.ValidString(password) {
		return ErrPasswordInvalidUTF8
	}
	length := utf8.RuneCountInString(password)
	if length < MinPasswordLength {
		return ErrPasswordTooShort
	}
	if length > MaxPasswordLength {
		return ErrPasswordTooLong
	}
	return nil
}

func VerifyPassword(password, encodedHash string) (bool, error) {
	params, salt, expected, err := parsePasswordHash(encodedHash)
	if err != nil {
		return false, err
	}
	if !utf8.ValidString(password) || utf8.RuneCountInString(password) > MaxPasswordLength {
		return false, nil
	}

	actual := argon2.IDKey(
		[]byte(password),
		salt,
		params.iterations,
		params.memory,
		params.parallelism,
		uint32(len(expected)),
	)
	return subtle.ConstantTimeCompare(actual, expected) == 1, nil
}

func parsePasswordHash(encoded string) (argonParams, []byte, []byte, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" || parts[2] != "v=19" {
		return argonParams{}, nil, nil, errors.New("unsupported password hash format")
	}

	params, err := parseArgonParams(parts[3])
	if err != nil {
		return argonParams{}, nil, nil, err
	}

	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(salt) < argonSaltLength || len(salt) > 64 {
		return argonParams{}, nil, nil, errors.New("invalid password hash salt")
	}
	hash, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(hash) < 16 || len(hash) > 64 {
		return argonParams{}, nil, nil, errors.New("invalid password hash digest")
	}

	return params, salt, hash, nil
}

func parseArgonParams(encoded string) (argonParams, error) {
	fields := strings.Split(encoded, ",")
	if len(fields) != 3 {
		return argonParams{}, errors.New("invalid password hash parameters")
	}

	memory, err := parseParameter(fields[0], "m")
	if err != nil || memory < 32*1024 || memory > maxVerifyMemory {
		return argonParams{}, errors.New("unsupported password hash memory parameter")
	}
	iterations, err := parseParameter(fields[1], "t")
	if err != nil || iterations < 1 || iterations > maxVerifyIterations {
		return argonParams{}, errors.New("unsupported password hash iteration parameter")
	}
	parallelism, err := parseParameter(fields[2], "p")
	if err != nil || parallelism < 1 || parallelism > maxVerifyParallelism {
		return argonParams{}, errors.New("unsupported password hash parallelism parameter")
	}

	return argonParams{
		memory:      uint32(memory),
		iterations:  uint32(iterations),
		parallelism: uint8(parallelism),
	}, nil
}

func parseParameter(encoded, name string) (int, error) {
	key, value, ok := strings.Cut(encoded, "=")
	if !ok || key != name {
		return 0, fmt.Errorf("invalid password hash parameter %q", name)
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return 0, fmt.Errorf("invalid password hash parameter %q: %w", name, err)
	}
	return parsed, nil
}
