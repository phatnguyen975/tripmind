package accounts

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"
)

var (
	ErrRegistrationUnavailable     = errors.New("registration unavailable")
	ErrRegistrationAccountNotFound = errors.New("registration account not found")
	ErrRegistrationRateLimited     = errors.New("registration issuance rate limited")
	ErrInvalidRegistrationInput    = errors.New("invalid registration input")
)

const (
	RegistrationNameMaxLength  = 120
	RegistrationEmailMaxLength = 254
	ActivationCodeLifetime     = 10 * time.Minute
	ActivationResendCooldown   = time.Minute
)

type RegistrationAccount struct {
	ID          string
	DisplayName string
	Email       string
	Role        string
	Status      string
	StartedAt   *time.Time
	AuthVersion int64
}

type ActivationChallenge struct {
	ID         string
	AccountID  string
	Email      string
	Digest     [32]byte
	CreatedAt  time.Time
	ExpiresAt  time.Time
	ConsumedAt *time.Time
	RevokedAt  *time.Time
}

type ActivationIssuanceHistory struct {
	Count      int
	EarliestAt *time.Time
	LatestAt   *time.Time
}

type RegistrationTransaction interface {
	FindRegistrationAccount(context.Context, string) (RegistrationAccount, error)
	ActivationIssuanceHistory(context.Context, string, time.Time) (ActivationIssuanceHistory, error)
	CreatePendingMember(context.Context, RegistrationAccount, string, time.Time) (time.Time, error)
	RestartPendingMember(context.Context, string, string, time.Time) (time.Time, error)
	RevokeOpenActivationChallenges(context.Context, string, time.Time) error
	ReleaseProvisionalGoogleIdentity(context.Context, string) error
	InsertActivationChallenge(context.Context, ActivationChallenge) error
}

type RegistrationStore interface {
	WithRegistrationTransaction(context.Context, func(RegistrationTransaction) error) error
}

type RegistrationInput struct {
	DisplayName string
	Email       string
	Password    string
}

type RegistrationResult struct {
	Outcome           string    `json:"outcome"`
	RegistrationRef   string    `json:"registrationRef"`
	Delivery          string    `json:"delivery"`
	ExpiresAt         time.Time `json:"expiresAt"`
	ResendAvailableAt time.Time `json:"resendAvailableAt"`
}

type RegistrationDelivery interface {
	SendActivation(context.Context, string, string) error
}

type RegistrationRateLimitError struct {
	RetryAfter time.Duration
}

func (e *RegistrationRateLimitError) Error() string { return ErrRegistrationRateLimited.Error() }

func (e *RegistrationRateLimitError) Is(target error) bool {
	return target == ErrRegistrationRateLimited
}

func (e *RegistrationRateLimitError) RetryAfterSeconds() int {
	if e.RetryAfter <= 0 {
		return 1
	}
	return int((e.RetryAfter + time.Second - 1) / time.Second)
}

type RegistrationStart struct {
	Store      RegistrationStore
	References RegistrationReferences
	Codes      ActivationCodes
	Delivery   RegistrationDelivery
}

func (s RegistrationStart) Start(ctx context.Context, input RegistrationInput, now time.Time) (RegistrationResult, error) {
	name := strings.TrimSpace(input.DisplayName)
	email := CanonicalRegistrationEmail(input.Email)
	if !ValidRegistrationDisplayName(name) || email == "" || !ValidNewPassword(input.Password) {
		return RegistrationResult{}, ErrInvalidRegistrationInput
	}
	if s.Store == nil || s.Delivery == nil {
		return RegistrationResult{}, errors.New("registration is not configured")
	}
	now = now.UTC().Truncate(time.Microsecond)
	accountID, err := newRegistrationID()
	if err != nil {
		return RegistrationResult{}, errors.New("cannot create registration identity")
	}
	challengeID, err := newRegistrationID()
	if err != nil {
		return RegistrationResult{}, errors.New("cannot create activation challenge")
	}
	code, err := s.Codes.Generate()
	if err != nil {
		return RegistrationResult{}, errors.New("cannot create activation challenge")
	}

	var startedAt time.Time
	var challenge ActivationChallenge
	err = s.Store.WithRegistrationTransaction(ctx, func(tx RegistrationTransaction) error {
		account, findErr := tx.FindRegistrationAccount(ctx, email)
		switch {
		case errors.Is(findErr, ErrRegistrationAccountNotFound):
			startedAt = now
			account = RegistrationAccount{ID: accountID, DisplayName: name, Email: email, Role: "member", Status: "pending_activation", StartedAt: &now}
			storedStart, createErr := tx.CreatePendingMember(ctx, account, name, now)
			if createErr != nil {
				return createErr
			}
			startedAt = storedStart.UTC()
		case findErr != nil:
			return findErr
		default:
			if account.Role != "member" || account.Status != "pending_activation" || account.StartedAt == nil ||
				now.Before(account.StartedAt.Add(RegistrationLifetime)) {
				return ErrRegistrationUnavailable
			}
			history, historyErr := tx.ActivationIssuanceHistory(ctx, account.ID, now.Add(-30*time.Minute))
			if historyErr != nil {
				return historyErr
			}
			if retryAfter := registrationIssuanceRetry(history, now); retryAfter > 0 {
				return &RegistrationRateLimitError{RetryAfter: retryAfter}
			}
			if err := tx.ReleaseProvisionalGoogleIdentity(ctx, account.ID); err != nil {
				return err
			}
			if err := tx.RevokeOpenActivationChallenges(ctx, account.ID, now); err != nil {
				return err
			}
			startedAt, err = tx.RestartPendingMember(ctx, account.ID, name, now)
			if err != nil {
				return err
			}
			startedAt = startedAt.UTC()
		}

		digest, digestErr := s.Codes.Digest(challengeID, account.ID, email, code)
		if digestErr != nil {
			return digestErr
		}
		deadline := startedAt.Add(RegistrationLifetime)
		challengeExpiry := now.Add(ActivationCodeLifetime)
		if deadline.Before(challengeExpiry) {
			challengeExpiry = deadline
		}
		challenge = ActivationChallenge{
			ID: challengeID, AccountID: account.ID, Email: email, Digest: digest,
			CreatedAt: now, ExpiresAt: challengeExpiry,
		}
		return tx.InsertActivationChallenge(ctx, challenge)
	})
	if err != nil {
		return RegistrationResult{}, err
	}
	reference, err := s.References.Issue(challenge.AccountID, startedAt)
	if err != nil {
		return RegistrationResult{}, err
	}
	delivery := "queued"
	if s.Delivery.SendActivation(ctx, email, code) != nil {
		delivery = "unavailable"
	}
	return RegistrationResult{
		Outcome: "verificationRequired", RegistrationRef: reference, Delivery: delivery,
		ExpiresAt: challenge.ExpiresAt, ResendAvailableAt: challenge.CreatedAt.Add(ActivationResendCooldown),
	}, nil
}

func registrationIssuanceRetry(history ActivationIssuanceHistory, now time.Time) time.Duration {
	var retryAfter time.Duration
	if history.LatestAt != nil {
		if remaining := history.LatestAt.Add(ActivationResendCooldown).Sub(now); remaining > retryAfter {
			retryAfter = remaining
		}
	}
	if history.Count >= 4 && history.EarliestAt != nil {
		if remaining := history.EarliestAt.Add(30 * time.Minute).Sub(now); remaining > retryAfter {
			retryAfter = remaining
		}
	}
	return retryAfter
}

func ValidRegistrationDisplayName(name string) bool {
	return utf8.ValidString(name) && strings.TrimSpace(name) != "" && utf8.RuneCountInString(name) <= RegistrationNameMaxLength
}

func CanonicalRegistrationEmail(raw string) string {
	address, err := mail.ParseAddress(raw)
	if err != nil || address.Name != "" || address.Address != strings.TrimSpace(raw) ||
		utf8.RuneCountInString(address.Address) > RegistrationEmailMaxLength {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(address.Address))
}

func newRegistrationID() (string, error) {
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return "", err
	}
	id[6] = id[6]&0x0f | 0x40
	id[8] = id[8]&0x3f | 0x80
	encoded := hex.EncodeToString(id[:])
	return fmt.Sprintf("%s-%s-%s-%s-%s", encoded[:8], encoded[8:12], encoded[12:16], encoded[16:20], encoded[20:]), nil
}
