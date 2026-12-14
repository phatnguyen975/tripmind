package accounts

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
)

const PasswordRecoveryLifetime = 30 * time.Minute

var (
	ErrPasswordRecoveryAccountNotFound = errors.New("password recovery account not found")
	ErrInvalidPasswordRecoveryEmail    = errors.New("invalid password recovery email")
)

type PasswordRecoveryAccount struct {
	ID, Email, Role, Status string
	HasPassword             bool
}

// CanRecoverPassword is checked when issuing a link and again when using it.
func (a PasswordRecoveryAccount) CanRecoverPassword() bool {
	return (a.Role == RoleMember || a.Role == RoleBusiness) && a.Status == StatusActive && a.HasPassword
}

type PasswordRecoveryChallenge struct {
	TokenDigest [32]byte
	AccountID   string
	CreatedAt   time.Time
	ExpiresAt   time.Time
	ConsumedAt  *time.Time
	RevokedAt   *time.Time
}

type PasswordRecoveryRequestTransaction interface {
	FindPasswordRecoveryAccount(context.Context, string) (PasswordRecoveryAccount, error)
	ReplacePasswordRecoveryChallenge(context.Context, PasswordRecoveryChallenge) error
}

type PasswordRecoveryRequestStore interface {
	WithPasswordRecoveryRequestTransaction(context.Context, func(PasswordRecoveryRequestTransaction) error) error
}

type PasswordRecoveryDelivery interface {
	SendPasswordRecovery(context.Context, string, string) error
}

type PasswordRecoveryRequestResult struct {
	DeliveryFailed bool
}

type PasswordRecoveryRequest struct {
	Store     PasswordRecoveryRequestStore
	Delivery  PasswordRecoveryDelivery
	WebOrigin string
}

func (s PasswordRecoveryRequest) Request(ctx context.Context, rawEmail string, now time.Time) (PasswordRecoveryRequestResult, error) {
	email := CanonicalEmail(rawEmail)
	if email == "" {
		return PasswordRecoveryRequestResult{}, ErrInvalidPasswordRecoveryEmail
	}
	if s.Store == nil || s.Delivery == nil || s.WebOrigin == "" {
		return PasswordRecoveryRequestResult{}, errors.New("password recovery is not configured")
	}

	now = now.UTC().Truncate(time.Microsecond)
	var challenge PasswordRecoveryChallenge
	var challengeEmail, challengeLink string
	eligible := false
	err := s.Store.WithPasswordRecoveryRequestTransaction(ctx, func(tx PasswordRecoveryRequestTransaction) error {
		account, err := tx.FindPasswordRecoveryAccount(ctx, email)
		if errors.Is(err, ErrPasswordRecoveryAccountNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if !account.CanRecoverPassword() {
			return nil
		}

		token, digest, err := newPasswordRecoveryToken()
		if err != nil {
			return fmt.Errorf("create password recovery token: %w", err)
		}
		challenge = PasswordRecoveryChallenge{
			TokenDigest: digest,
			AccountID:   account.ID,
			CreatedAt:   now,
			ExpiresAt:   now.Add(PasswordRecoveryLifetime),
		}
		link := strings.TrimRight(s.WebOrigin, "/") + "/reset-password?token=" + url.QueryEscape(token)
		if err := tx.ReplacePasswordRecoveryChallenge(ctx, challenge); err != nil {
			return err
		}
		challengeLink = link
		challengeEmail = account.Email
		eligible = true
		return nil
	})
	if err != nil {
		return PasswordRecoveryRequestResult{}, err
	}
	if !eligible {
		return PasswordRecoveryRequestResult{}, nil
	}
	if err := s.Delivery.SendPasswordRecovery(ctx, challengeEmail, challengeLink); err != nil {
		return PasswordRecoveryRequestResult{DeliveryFailed: true}, nil
	}
	return PasswordRecoveryRequestResult{}, nil
}

func newPasswordRecoveryToken() (string, [32]byte, error) {
	var token [32]byte
	if _, err := rand.Read(token[:]); err != nil {
		return "", [32]byte{}, err
	}
	raw := base64.RawURLEncoding.EncodeToString(token[:])
	return raw, sha256.Sum256([]byte(raw)), nil
}

func passwordRecoveryDigest(raw string) ([32]byte, error) {
	decoded, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil || len(decoded) != 32 || base64.RawURLEncoding.EncodeToString(decoded) != raw {
		return [32]byte{}, ErrPasswordRecoveryRejected
	}
	return sha256.Sum256([]byte(raw)), nil
}
