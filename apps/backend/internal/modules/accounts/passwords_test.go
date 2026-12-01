package accounts

import (
	"encoding/base64"
	"testing"

	"golang.org/x/crypto/argon2"
)

func TestPasswordsVerifyEstablishedCredential(t *testing.T) {
	salt := []byte("synthetic-salt12")
	key := argon2.IDKey([]byte("old"), salt, 2, 19456, 1, 32)
	encoding := base64.RawStdEncoding
	hash := "$argon2id$v=19$m=19456,t=2,p=1$" + encoding.EncodeToString(salt) + "$" + encoding.EncodeToString(key)
	passwords := NewPasswords()
	if !passwords.Verify(t.Context(), hash, "old") {
		t.Fatal("existing password should verify regardless of new-password rules")
	}
	if passwords.Verify(t.Context(), hash, "different") || passwords.Verify(t.Context(), "malformed", "old") {
		t.Fatal("incorrect password or malformed hash verified")
	}
}
