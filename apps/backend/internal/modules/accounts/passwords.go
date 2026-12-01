package accounts

import (
	"context"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

type Passwords struct {
	slots chan struct{}
}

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
