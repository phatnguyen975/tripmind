package accounts

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"strings"
)

type ActivationCodes struct{ key []byte }

func NewActivationCodes(key []byte) ActivationCodes { return ActivationCodes{key: bytes.Clone(key)} }

func (a ActivationCodes) Generate() (string, error) { return newActivationCode(rand.Reader) }

func newActivationCode(random io.Reader) (string, error) {
	n, err := rand.Int(random, big.NewInt(1_000_000))
	if err != nil {
		return "", ErrInvalidRegistrationCredential
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}

func (a ActivationCodes) Digest(challengeID, accountID, email, code string) ([32]byte, error) {
	if len(a.key) < 32 || challengeID == "" || accountID == "" || email == "" ||
		email != strings.ToLower(strings.TrimSpace(email)) || len(code) != 6 {
		return [32]byte{}, ErrInvalidRegistrationCredential
	}
	for _, c := range code {
		if c < '0' || c > '9' {
			return [32]byte{}, ErrInvalidRegistrationCredential
		}
	}
	// A structured tuple prevents ambiguity between adjacent context fields.
	payload, err := json.Marshal([5]string{"member-activation-code-v1", challengeID, accountID, email, code})
	if err != nil {
		return [32]byte{}, ErrInvalidRegistrationCredential
	}
	mac := hmac.New(sha256.New, a.key)
	mac.Write(payload)
	var digest [32]byte
	copy(digest[:], mac.Sum(nil))
	return digest, nil
}

func (a ActivationCodes) Verify(want [32]byte, challengeID, accountID, email, code string) bool {
	got, err := a.Digest(challengeID, accountID, email, code)
	return err == nil && hmac.Equal(want[:], got[:])
}
