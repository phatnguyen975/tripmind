package accounts

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"time"
)

// SessionAccount is the account projection carried by a session response.
type SessionAccount struct {
	ID          string
	Role        string
	DisplayName string
	Email       string
	AvatarURL   *string
}

// Session is one issued application session and its refresh deadline.
type Session struct {
	Account          SessionAccount
	AccessToken      string
	RefreshToken     string
	RefreshExpiresAt time.Time
}

// newRefreshCredential returns the presented refresh secret and its stored
// digest. Only the digest is persisted.
func newRefreshCredential() (string, [32]byte, error) {
	var secret [32]byte
	if _, err := rand.Read(secret[:]); err != nil {
		return "", [32]byte{}, err
	}
	raw := base64.RawURLEncoding.EncodeToString(secret[:])
	return raw, sha256.Sum256([]byte(raw)), nil
}
