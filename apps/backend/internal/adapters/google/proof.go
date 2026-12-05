package google

import (
	"context"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
)

// ProofVerifier adapts Google ID-token verification to the account operation
// boundary while keeping provider claim types inside this adapter.
type ProofVerifier struct {
	Tokens *IDTokenVerifier
}

func (p ProofVerifier) Verify(ctx context.Context, raw string, nonce [32]byte, now time.Time) (accounts.GoogleProof, error) {
	if p.Tokens == nil {
		return accounts.GoogleProof{}, ErrInvalidIDToken
	}
	identity, err := p.Tokens.Verify(ctx, raw, nonce, now)
	if err != nil {
		return accounts.GoogleProof{}, err
	}
	return accounts.GoogleProof{
		Subject: identity.Subject, Name: identity.Name, Email: identity.Email,
		EmailVerified: identity.EmailVerified, EmailAuthoritative: identity.EmailAuthoritative,
		PictureURL: identity.PictureURL,
	}, nil
}
