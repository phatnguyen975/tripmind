package accounts

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

var ErrInvalidNewPassword = errors.New("invalid new password")

// ValidNewPassword applies the new-password contract, not established sign-in rules.
func ValidNewPassword(password string) bool {
	if !utf8.ValidString(password) {
		return false
	}
	length := utf8.RuneCountInString(password)
	if length < 8 || length > 128 {
		return false
	}
	var upper, lower, digit, special bool
	for _, c := range password {
		upper = upper || unicode.IsUpper(c)
		lower = lower || unicode.IsLower(c)
		digit = digit || unicode.IsDigit(c)
		special = special || unicode.IsPunct(c) || unicode.IsSymbol(c)
	}
	return upper && lower && digit && special
}

func (p *Passwords) Hash(ctx context.Context, password string) (string, error) {
	if !ValidNewPassword(password) {
		return "", ErrInvalidNewPassword
	}
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case p.slots <- struct{}{}:
	}
	defer func() { <-p.slots }()
	if err := ctx.Err(); err != nil {
		return "", err
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", errors.New("cannot generate password salt")
	}
	key := argon2.IDKey([]byte(password), salt, 2, 19456, 1, 32)
	if err := ctx.Err(); err != nil {
		return "", err
	}
	encoding := base64.RawStdEncoding
	return "$argon2id$v=19$m=19456,t=2,p=1$" + encoding.EncodeToString(salt) + "$" + encoding.EncodeToString(key), nil
}

type Passwords struct {
	slots chan struct{}
}

// NewPasswords creates a shared hashing budget. Reuse one instance across sign-in and registration.
func NewPasswords() *Passwords {
	return &Passwords{slots: make(chan struct{}, 2)}
}

func (p *Passwords) Verify(ctx context.Context, encoded, password string) bool {
	const maxPHCLength = 256
	if len(encoded) > maxPHCLength {
		return false
	}
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" || parts[2] != "v=19" {
		return false
	}
	var memory, iterations uint32
	var lanes uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &iterations, &lanes); err != nil ||
		parts[3] != fmt.Sprintf("m=%d,t=%d,p=%d", memory, iterations, lanes) ||
		lanes == 0 || lanes > 4 || memory < 8*uint32(lanes) || memory > 64*1024 ||
		iterations == 0 || iterations > 4 {
		return false
	}
	encoding := base64.RawStdEncoding.Strict()
	salt, saltErr := encoding.DecodeString(parts[4])
	want, keyErr := encoding.DecodeString(parts[5])
	if saltErr != nil || keyErr != nil || len(salt) < 16 || len(salt) > 32 || len(want) != 32 {
		return false
	}
	select {
	case <-ctx.Done():
		return false
	case p.slots <- struct{}{}:
	}
	defer func() { <-p.slots }()
	if ctx.Err() != nil {
		return false
	}
	got := argon2.IDKey([]byte(password), salt, iterations, memory, lanes, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1
}
