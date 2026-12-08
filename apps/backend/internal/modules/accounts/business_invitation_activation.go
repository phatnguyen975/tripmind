package accounts

import (
	"context"
	"crypto/sha256"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
)

var (
	ErrBusinessInvitationExpired       = errors.New("business invitation expired")
	ErrBusinessInvitationUnusable      = errors.New("business invitation unusable")
	ErrBusinessAvatarTooLarge          = errors.New("business avatar too large")
	ErrBusinessAvatarInvalid           = errors.New("business avatar invalid")
	ErrBusinessAvatarUploadUnavailable = errors.New("business avatar upload unavailable")
)

// BusinessInvitationPreview is the non-consuming read-only context for an invitation link.
type BusinessInvitationPreview struct {
	DisplayName string
	Email       string
	ExpiresAt   time.Time
}

// BusinessInvitationPreviewRecord is the persistence projection for previewing an invitation.
type BusinessInvitationPreviewRecord struct {
	InvitationID  uuid.UUID
	AccountID     uuid.UUID
	DisplayName   string
	Email         string
	AccountRole   string
	AccountStatus string
	ExpiresAt     time.Time
	ConsumedAt    *time.Time
	RevokedAt     *time.Time
}

// ActivateBusinessAccountRecord is the persistence payload for atomic business activation.
type ActivateBusinessAccountRecord struct {
	TokenDigest      []byte
	PasswordHash     string
	AvatarURL        *string
	Now              time.Time
	RefreshGrantID   uuid.UUID
	RefreshTokenID   uuid.UUID
	RefreshDigest    [32]byte
	RefreshExpiresAt time.Time
}

// BusinessInvitationActivationStore persists preview lookups and atomic business activations.
type BusinessInvitationActivationStore interface {
	GetBusinessInvitationPreview(ctx context.Context, tokenDigest []byte) (BusinessInvitationPreviewRecord, error)
	ActivateBusinessAccount(ctx context.Context, record ActivateBusinessAccountRecord) (SessionAccount, error)
}

// BusinessAvatarStorage uploads and deletes optional business avatar images outside transactions.
type BusinessAvatarStorage interface {
	UploadBusinessAvatar(ctx context.Context, accountID uuid.UUID, contentType string, data []byte) (publicURL string, objectKey string, err error)
	DeleteObject(ctx context.Context, objectKey string) error
}

// BusinessInvitationPreviewer inspects an invitation token without consuming it.
type BusinessInvitationPreviewer struct {
	store BusinessInvitationActivationStore
	now   func() time.Time
}

// NewBusinessInvitationPreviewer constructs a BusinessInvitationPreviewer.
func NewBusinessInvitationPreviewer(store BusinessInvitationActivationStore, now func() time.Time) *BusinessInvitationPreviewer {
	if now == nil {
		now = time.Now
	}
	return &BusinessInvitationPreviewer{store: store, now: now}
}

// Preview validates a raw invitation token without mutating state.
func (p *BusinessInvitationPreviewer) Preview(ctx context.Context, rawToken string) (BusinessInvitationPreview, error) {
	if strings.TrimSpace(rawToken) == "" {
		return BusinessInvitationPreview{}, ErrBusinessInvitationUnusable
	}
	digest := sha256.Sum256([]byte(rawToken))
	rec, err := p.store.GetBusinessInvitationPreview(ctx, digest[:])
	if err != nil {
		return BusinessInvitationPreview{}, err
	}
	if err := validateInvitationEligibility(rec, p.now().UTC()); err != nil {
		return BusinessInvitationPreview{}, err
	}
	return BusinessInvitationPreview{
		DisplayName: rec.DisplayName,
		Email:       rec.Email,
		ExpiresAt:   rec.ExpiresAt.UTC(),
	}, nil
}

func validateInvitationEligibility(rec BusinessInvitationPreviewRecord, now time.Time) error {
	if rec.AccountRole != RoleBusiness || rec.AccountStatus != StatusPendingActivation {
		return ErrBusinessInvitationUnusable
	}
	if rec.ConsumedAt != nil || rec.RevokedAt != nil {
		return ErrBusinessInvitationUnusable
	}
	if !now.Before(rec.ExpiresAt) {
		return ErrBusinessInvitationExpired
	}
	return nil
}

// ActivateBusinessAccountInput carries the recipient's activation submission.
type ActivateBusinessAccountInput struct {
	Token             string
	Password          string
	AvatarContentType string
	AvatarData        []byte
	HasAvatar         bool
}

// BusinessAccountActivator activates a pending business account and issues a session.
type BusinessAccountActivator struct {
	store     BusinessInvitationActivationStore
	avatars   BusinessAvatarStorage
	passwords *Passwords
	tokens    AccessTokens
	now       func() time.Time
}

// NewBusinessAccountActivator constructs a BusinessAccountActivator.
func NewBusinessAccountActivator(
	store BusinessInvitationActivationStore,
	avatars BusinessAvatarStorage,
	passwords *Passwords,
	tokens AccessTokens,
	now func() time.Time,
) *BusinessAccountActivator {
	if now == nil {
		now = time.Now
	}
	return &BusinessAccountActivator{
		store:     store,
		avatars:   avatars,
		passwords: passwords,
		tokens:    tokens,
		now:       now,
	}
}

// Activate validates password and optional avatar, uploads the avatar outside the
// transaction, atomically activates the account and consumes the invitation, and
// issues a business session.
func (a *BusinessAccountActivator) Activate(ctx context.Context, input ActivateBusinessAccountInput) (Session, error) {
	if strings.TrimSpace(input.Token) == "" {
		return Session{}, ErrBusinessInvitationUnusable
	}
	if !ValidNewPassword(input.Password) {
		return Session{}, &BusinessInvitationValidationError{
			Fields: []BusinessInvitationFieldError{{
				Pointer: "/password",
				Code:    "weakPassword",
				Message: "Use 8 to 128 characters with uppercase, lowercase, a digit, and a special character.",
			}},
		}
	}

	now := a.now().UTC()
	digest := sha256.Sum256([]byte(input.Token))

	var avatarURL *string
	var uploadedKey string
	if input.HasAvatar {
		preview, err := a.store.GetBusinessInvitationPreview(ctx, digest[:])
		if err != nil {
			return Session{}, err
		}
		if err := validateInvitationEligibility(preview, now); err != nil {
			return Session{}, err
		}
		if a.avatars == nil {
			return Session{}, ErrBusinessAvatarUploadUnavailable
		}
		publicURL, objectKey, err := a.avatars.UploadBusinessAvatar(ctx, preview.AccountID, input.AvatarContentType, input.AvatarData)
		if err != nil {
			return Session{}, err
		}
		avatarURL = &publicURL
		uploadedKey = objectKey
	}

	passwordHash, err := a.passwords.Hash(ctx, input.Password)
	if err != nil {
		a.cleanupOrphanAvatar(uploadedKey)
		return Session{}, err
	}

	refreshToken, refreshDigest, err := newRefreshCredential()
	if err != nil {
		a.cleanupOrphanAvatar(uploadedKey)
		return Session{}, err
	}

	refreshExpiresAt := now.Add(RefreshFamilyLifetime)
	account, err := a.store.ActivateBusinessAccount(ctx, ActivateBusinessAccountRecord{
		TokenDigest:      digest[:],
		PasswordHash:     passwordHash,
		AvatarURL:        avatarURL,
		Now:              now,
		RefreshGrantID:   uuid.New(),
		RefreshTokenID:   uuid.New(),
		RefreshDigest:    refreshDigest,
		RefreshExpiresAt: refreshExpiresAt,
	})
	if err != nil {
		a.cleanupOrphanAvatar(uploadedKey)
		return Session{}, err
	}

	accessToken, err := a.tokens.Issue(account.ID, 1, now)
	if err != nil {
		return Session{}, err
	}

	return Session{
		AccessToken:      accessToken,
		Account:          account,
		RefreshToken:     refreshToken,
		RefreshExpiresAt: refreshExpiresAt,
	}, nil
}

func (a *BusinessAccountActivator) cleanupOrphanAvatar(objectKey string) {
	if a.avatars == nil || objectKey == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = a.avatars.DeleteObject(ctx, objectKey)
}
