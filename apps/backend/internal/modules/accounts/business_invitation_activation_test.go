package accounts

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

type activationStoreStub struct {
	previewFn  func(ctx context.Context, tokenDigest []byte) (BusinessInvitationPreviewRecord, error)
	activateFn func(ctx context.Context, record ActivateBusinessAccountRecord) (SessionAccount, error)
}

func (s *activationStoreStub) GetBusinessInvitationPreview(ctx context.Context, tokenDigest []byte) (BusinessInvitationPreviewRecord, error) {
	return s.previewFn(ctx, tokenDigest)
}

func (s *activationStoreStub) ActivateBusinessAccount(ctx context.Context, record ActivateBusinessAccountRecord) (SessionAccount, error) {
	return s.activateFn(ctx, record)
}

type avatarStorageStub struct {
	uploadFn func(ctx context.Context, accountID uuid.UUID, contentType string, data []byte) (string, string, error)
	deleteFn func(ctx context.Context, objectKey string) error
	deleted  []string
}

func (s *avatarStorageStub) UploadBusinessAvatar(ctx context.Context, accountID uuid.UUID, contentType string, data []byte) (string, string, error) {
	return s.uploadFn(ctx, accountID, contentType, data)
}

func (s *avatarStorageStub) DeleteObject(ctx context.Context, objectKey string) error {
	s.deleted = append(s.deleted, objectKey)
	if s.deleteFn != nil {
		return s.deleteFn(ctx, objectKey)
	}
	return nil
}

func TestBusinessInvitationPreviewer(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)
	expires := now.Add(72 * time.Hour)
	consumed := now.Add(-time.Minute)
	revoked := now.Add(-time.Minute)

	cases := []struct {
		name    string
		token   string
		rec     BusinessInvitationPreviewRecord
		storeEr error
		now     time.Time
		wantErr error
	}{
		{
			name:  "valid pending business",
			token: "valid-token",
			rec: BusinessInvitationPreviewRecord{
				DisplayName:   "Saigon Craft Coffee",
				Email:         "hello@saigoncraft.example",
				AccountRole:   RoleBusiness,
				AccountStatus: StatusPendingActivation,
				ExpiresAt:     expires,
			},
			now: now,
		},
		{
			name:    "blank token",
			token:   "   ",
			wantErr: ErrBusinessInvitationUnusable,
		},
		{
			name:    "unknown token",
			token:   "missing",
			storeEr: ErrBusinessInvitationUnusable,
			now:     now,
			wantErr: ErrBusinessInvitationUnusable,
		},
		{
			name:  "expired at exact deadline",
			token: "expired-token",
			rec: BusinessInvitationPreviewRecord{
				AccountRole:   RoleBusiness,
				AccountStatus: StatusPendingActivation,
				ExpiresAt:     expires,
			},
			now:     expires,
			wantErr: ErrBusinessInvitationExpired,
		},
		{
			name:  "revoked",
			token: "revoked-token",
			rec: BusinessInvitationPreviewRecord{
				AccountRole:   RoleBusiness,
				AccountStatus: StatusPendingActivation,
				ExpiresAt:     expires,
				RevokedAt:     &revoked,
			},
			now:     now,
			wantErr: ErrBusinessInvitationUnusable,
		},
		{
			name:  "consumed",
			token: "consumed-token",
			rec: BusinessInvitationPreviewRecord{
				AccountRole:   RoleBusiness,
				AccountStatus: StatusPendingActivation,
				ExpiresAt:     expires,
				ConsumedAt:    &consumed,
			},
			now:     now,
			wantErr: ErrBusinessInvitationUnusable,
		},
		{
			name:  "suspended account returns non-leaking unusable",
			token: "suspended-token",
			rec: BusinessInvitationPreviewRecord{
				AccountRole:   RoleBusiness,
				AccountStatus: StatusSuspended,
				ExpiresAt:     expires,
			},
			now:     now,
			wantErr: ErrBusinessInvitationUnusable,
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			store := &activationStoreStub{
				previewFn: func(_ context.Context, _ []byte) (BusinessInvitationPreviewRecord, error) {
					return tc.rec, tc.storeEr
				},
			}
			p := NewBusinessInvitationPreviewer(store, func() time.Time { return tc.now })
			got, err := p.Preview(context.Background(), tc.token)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("got err %v, want %v", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got.DisplayName != tc.rec.DisplayName || got.Email != tc.rec.Email || !got.ExpiresAt.Equal(tc.rec.ExpiresAt) {
				t.Fatalf("unexpected preview: %+v", got)
			}
		})
	}
}

func TestBusinessAccountActivatorCleansUpOrphanAvatarOnCommitFailure(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)
	accountID := uuid.New()
	store := &activationStoreStub{
		previewFn: func(_ context.Context, _ []byte) (BusinessInvitationPreviewRecord, error) {
			return BusinessInvitationPreviewRecord{
				AccountID:     accountID,
				AccountRole:   RoleBusiness,
				AccountStatus: StatusPendingActivation,
				ExpiresAt:     now.Add(72 * time.Hour),
			}, nil
		},
		activateFn: func(_ context.Context, _ ActivateBusinessAccountRecord) (SessionAccount, error) {
			return SessionAccount{}, ErrBusinessInvitationUnusable
		},
	}
	avatars := &avatarStorageStub{
		uploadFn: func(_ context.Context, _ uuid.UUID, _ string, _ []byte) (string, string, error) {
			return "https://media.example.test/avatars/test.png", "avatars/test.png", nil
		},
	}

	activator := NewBusinessAccountActivator(
		store,
		avatars,
		NewPasswords(),
		NewAccessTokens([]byte("01234567890123456789012345678901")),
		func() time.Time { return now },
	)

	_, err := activator.Activate(context.Background(), ActivateBusinessAccountInput{
		Token:             "live-token",
		Password:          "Craft#2026!",
		HasAvatar:         true,
		AvatarContentType: "image/png",
		AvatarData:        []byte{0x89, 'P', 'N', 'G'},
	})
	if !errors.Is(err, ErrBusinessInvitationUnusable) {
		t.Fatalf("got err %v, want ErrBusinessInvitationUnusable", err)
	}
	if len(avatars.deleted) != 1 || avatars.deleted[0] != "avatars/test.png" {
		t.Fatalf("expected orphan cleanup for avatars/test.png, got %v", avatars.deleted)
	}
}
