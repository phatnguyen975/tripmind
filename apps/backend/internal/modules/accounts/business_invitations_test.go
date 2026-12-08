package accounts

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

type fakeBusinessInvitationStore struct {
	createFn  func(ctx context.Context, record CreateBusinessInvitationRecord) (BusinessInvitationSummary, error)
	updateFn  func(ctx context.Context, invitationID uuid.UUID, state string, errorCode *string) (BusinessInvitationDetail, error)
	listFn    func(ctx context.Context, filter ListBusinessInvitationsFilter) ([]ListBusinessInvitationsRow, error)
	reissueFn func(ctx context.Context, record ReissueBusinessInvitationRecord) (BusinessInvitationSummary, error)
	revokeFn  func(ctx context.Context, accountID uuid.UUID, now time.Time) (BusinessInvitationSummary, error)
}

func (f *fakeBusinessInvitationStore) CreateBusinessInvitation(ctx context.Context, record CreateBusinessInvitationRecord) (BusinessInvitationSummary, error) {
	return f.createFn(ctx, record)
}

func (f *fakeBusinessInvitationStore) UpdateBusinessInvitationDelivery(ctx context.Context, invitationID uuid.UUID, state string, errorCode *string) (BusinessInvitationDetail, error) {
	return f.updateFn(ctx, invitationID, state, errorCode)
}

func (f *fakeBusinessInvitationStore) ListBusinessInvitations(ctx context.Context, filter ListBusinessInvitationsFilter) ([]ListBusinessInvitationsRow, error) {
	return f.listFn(ctx, filter)
}

func (f *fakeBusinessInvitationStore) ReissueBusinessInvitation(ctx context.Context, record ReissueBusinessInvitationRecord) (BusinessInvitationSummary, error) {
	return f.reissueFn(ctx, record)
}

func (f *fakeBusinessInvitationStore) RevokeBusinessInvitation(ctx context.Context, accountID uuid.UUID, now time.Time) (BusinessInvitationSummary, error) {
	return f.revokeFn(ctx, accountID, now)
}

type fakeBusinessInvitationDelivery struct {
	sentToken string
	err       error
}

func (f *fakeBusinessInvitationDelivery) SendBusinessInvitation(_ context.Context, _ string, _ string, rawToken string, _ time.Time) error {
	f.sentToken = rawToken
	return f.err
}

func TestBusinessInvitationProvisioner(t *testing.T) {
	now := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)
	adminID := uuid.New()

	t.Run("provisions pending business and records sent delivery", func(t *testing.T) {
		var committed bool
		delivery := &fakeBusinessInvitationDelivery{}
		store := &fakeBusinessInvitationStore{
			createFn: func(_ context.Context, rec CreateBusinessInvitationRecord) (BusinessInvitationSummary, error) {
				committed = true
				if len(rec.TokenDigest) != 32 {
					t.Fatalf("expected 32-byte digest, got %d", len(rec.TokenDigest))
				}
				return BusinessInvitationSummary{
					AccountID:     rec.AccountID,
					DisplayName:   rec.DisplayName,
					Email:         rec.Email,
					AccountStatus: StatusPendingActivation,
					CreatedAt:     rec.IssuedAt,
					LatestInvitation: BusinessInvitationDetail{
						ID:              rec.InvitationID,
						Status:          InvitationStatusOpen,
						IssuedAt:        rec.IssuedAt,
						ExpiresAt:       rec.ExpiresAt,
						DeliveryState:   DeliveryStatePending,
						IssuedByAdminID: rec.AdminID,
					},
				}, nil
			},
			updateFn: func(_ context.Context, id uuid.UUID, state string, code *string) (BusinessInvitationDetail, error) {
				if !committed {
					t.Fatal("expected store commit before delivery update")
				}
				return BusinessInvitationDetail{
					ID:                id,
					Status:            InvitationStatusOpen,
					IssuedAt:          now,
					ExpiresAt:         now.Add(72 * time.Hour),
					DeliveryState:     state,
					DeliveryErrorCode: code,
					IssuedByAdminID:   adminID,
				}, nil
			},
		}

		p := NewBusinessInvitationProvisioner(store, delivery, func() time.Time { return now })
		summary, err := p.Provision(context.Background(), adminID, "  Saigon Craft Coffee  ", "HELLO@SaigonCraft.example")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if summary.DisplayName != "Saigon Craft Coffee" || summary.Email != "hello@saigoncraft.example" {
			t.Fatalf("unexpected normalized fields: %+v", summary)
		}
		if summary.LatestInvitation.DeliveryState != DeliveryStateSent || summary.LatestInvitation.DeliveryErrorCode != nil {
			t.Fatalf("unexpected delivery state: %+v", summary.LatestInvitation)
		}
		if delivery.sentToken == "" {
			t.Fatal("expected raw token to be passed to delivery")
		}
	})

	t.Run("records failed delivery without rolling back pending account", func(t *testing.T) {
		delivery := &fakeBusinessInvitationDelivery{err: errors.New("smtp down")}
		store := &fakeBusinessInvitationStore{
			createFn: func(_ context.Context, rec CreateBusinessInvitationRecord) (BusinessInvitationSummary, error) {
				return BusinessInvitationSummary{
					AccountID:     rec.AccountID,
					DisplayName:   rec.DisplayName,
					Email:         rec.Email,
					AccountStatus: StatusPendingActivation,
					CreatedAt:     rec.IssuedAt,
				}, nil
			},
			updateFn: func(_ context.Context, id uuid.UUID, state string, code *string) (BusinessInvitationDetail, error) {
				return BusinessInvitationDetail{
					ID:                id,
					Status:            InvitationStatusOpen,
					IssuedAt:          now,
					ExpiresAt:         now.Add(72 * time.Hour),
					DeliveryState:     state,
					DeliveryErrorCode: code,
					IssuedByAdminID:   adminID,
				}, nil
			},
		}

		p := NewBusinessInvitationProvisioner(store, delivery, func() time.Time { return now })
		summary, err := p.Provision(context.Background(), adminID, "District 1 Tea", "tea@d1.example")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if summary.LatestInvitation.DeliveryState != DeliveryStateFailed || summary.LatestInvitation.DeliveryErrorCode == nil || *summary.LatestInvitation.DeliveryErrorCode != DeliveryErrorProviderUnavailable {
			t.Fatalf("expected failed delivery state, got %+v", summary.LatestInvitation)
		}
	})

	t.Run("validates displayName and email", func(t *testing.T) {
		p := NewBusinessInvitationProvisioner(&fakeBusinessInvitationStore{}, &fakeBusinessInvitationDelivery{}, nil)
		_, err := p.Provision(context.Background(), adminID, "   ", "not-an-email")
		var valErr *BusinessInvitationValidationError
		if !errors.As(err, &valErr) || len(valErr.Fields) != 2 {
			t.Fatalf("expected 2 validation errors, got %v", err)
		}
		_, err = p.Provision(context.Background(), adminID, strings.Repeat("a", 121), "ok@example.com")
		if !errors.As(err, &valErr) || len(valErr.Fields) != 1 || valErr.Fields[0].Code != "tooLong" {
			t.Fatalf("expected tooLong validation error, got %v", err)
		}
	})
}

func TestBusinessInvitationLister(t *testing.T) {
	now := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)
	id1 := uuid.New()
	id2 := uuid.New()

	t.Run("rejects invalid filters, limit, and cursor", func(t *testing.T) {
		l := NewBusinessInvitationLister(&fakeBusinessInvitationStore{}, func() time.Time { return now })
		badStatus := "unknown"
		if _, err := l.List(context.Background(), ListBusinessInvitationsInput{AccountStatus: &badStatus}); !errors.Is(err, ErrInvalidBusinessInvitationQuery) {
			t.Fatalf("expected ErrInvalidBusinessInvitationQuery, got %v", err)
		}
		badLimit := int32(51)
		if _, err := l.List(context.Background(), ListBusinessInvitationsInput{Limit: &badLimit}); !errors.Is(err, ErrInvalidBusinessInvitationQuery) {
			t.Fatalf("expected ErrInvalidBusinessInvitationQuery for limit 51, got %v", err)
		}
		badCursor := "not-base64!"
		if _, err := l.List(context.Background(), ListBusinessInvitationsInput{Cursor: &badCursor}); !errors.Is(err, ErrInvalidBusinessInvitationQuery) {
			t.Fatalf("expected ErrInvalidBusinessInvitationQuery for bad cursor, got %v", err)
		}
	})

	t.Run("computes nextCursor and reissueAvailableAt for 24h cap", func(t *testing.T) {
		oldest := now.Add(-2 * time.Hour)
		latest := now.Add(-10 * time.Second)
		limit := int32(1)
		store := &fakeBusinessInvitationStore{
			listFn: func(_ context.Context, f ListBusinessInvitationsFilter) ([]ListBusinessInvitationsRow, error) {
				if f.Limit != 2 {
					t.Fatalf("expected limit+1=2, got %d", f.Limit)
				}
				return []ListBusinessInvitationsRow{
					{
						AccountID:         id1,
						DisplayName:       "Biz 1",
						Email:             "b1@example.com",
						AccountStatus:     StatusPendingActivation,
						CreatedAt:         now,
						Trailing24hCount:  5,
						Oldest24hIssuedAt: &oldest,
						LatestInvitation: BusinessInvitationDetail{
							ID:            uuid.New(),
							Status:        InvitationStatusOpen,
							IssuedAt:      latest,
							ExpiresAt:     latest.Add(72 * time.Hour),
							DeliveryState: DeliveryStateSent,
						},
					},
					{
						AccountID:     id2,
						DisplayName:   "Biz 2",
						Email:         "b2@example.com",
						AccountStatus: StatusActive,
						CreatedAt:     now.Add(-time.Hour),
					},
				}, nil
			},
		}
		l := NewBusinessInvitationLister(store, func() time.Time { return now })
		res, err := l.List(context.Background(), ListBusinessInvitationsInput{Limit: &limit})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(res.Items) != 1 || res.NextCursor == nil {
			t.Fatalf("expected 1 item and non-nil nextCursor, got %+v", res)
		}
		expectedReissue := oldest.Add(24 * time.Hour)
		if res.Items[0].ReissueAvailableAt == nil || !res.Items[0].ReissueAvailableAt.Equal(expectedReissue) {
			t.Fatalf("expected reissueAvailableAt=%v, got %v", expectedReissue, res.Items[0].ReissueAvailableAt)
		}
	})
}

func TestBusinessInvitationReissuer(t *testing.T) {
	now := time.Date(2026, 12, 8, 9, 5, 0, 0, time.UTC)
	adminID := uuid.New()
	accountID := uuid.New()

	t.Run("reissues 72h invitation and records sent delivery", func(t *testing.T) {
		delivery := &fakeBusinessInvitationDelivery{}
		store := &fakeBusinessInvitationStore{
			reissueFn: func(_ context.Context, rec ReissueBusinessInvitationRecord) (BusinessInvitationSummary, error) {
				if rec.AccountID != accountID || rec.AdminID != adminID {
					t.Fatalf("unexpected IDs: %+v", rec)
				}
				if len(rec.TokenDigest) != 32 {
					t.Fatalf("expected 32-byte digest, got %d", len(rec.TokenDigest))
				}
				if !rec.ExpiresAt.Equal(now.Add(72 * time.Hour)) {
					t.Fatalf("expected 72h expiry, got %v", rec.ExpiresAt)
				}
				return BusinessInvitationSummary{
					AccountID:     accountID,
					DisplayName:   "Saigon Craft Coffee",
					Email:         "hello@saigoncraft.example",
					AccountStatus: StatusPendingActivation,
					CreatedAt:     now.Add(-5 * time.Minute),
					LatestInvitation: BusinessInvitationDetail{
						ID:              rec.InvitationID,
						Status:          InvitationStatusOpen,
						IssuedAt:        rec.IssuedAt,
						ExpiresAt:       rec.ExpiresAt,
						DeliveryState:   DeliveryStatePending,
						IssuedByAdminID: rec.AdminID,
					},
				}, nil
			},
			updateFn: func(_ context.Context, id uuid.UUID, state string, code *string) (BusinessInvitationDetail, error) {
				return BusinessInvitationDetail{
					ID:                id,
					Status:            InvitationStatusOpen,
					IssuedAt:          now,
					ExpiresAt:         now.Add(72 * time.Hour),
					DeliveryState:     state,
					DeliveryErrorCode: code,
					IssuedByAdminID:   adminID,
				}, nil
			},
		}

		r := NewBusinessInvitationReissuer(store, delivery, func() time.Time { return now })
		res, err := r.Reissue(context.Background(), adminID, accountID)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if res.LatestInvitation.DeliveryState != DeliveryStateSent || delivery.sentToken == "" {
			t.Fatalf("expected sent delivery, got %+v", res.LatestInvitation)
		}
	})

	t.Run("records failed delivery without failing reissue", func(t *testing.T) {
		delivery := &fakeBusinessInvitationDelivery{err: errors.New("smtp down")}
		store := &fakeBusinessInvitationStore{
			reissueFn: func(_ context.Context, rec ReissueBusinessInvitationRecord) (BusinessInvitationSummary, error) {
				return BusinessInvitationSummary{
					AccountID:     accountID,
					DisplayName:   "Saigon Craft Coffee",
					Email:         "hello@saigoncraft.example",
					AccountStatus: StatusPendingActivation,
				}, nil
			},
			updateFn: func(_ context.Context, id uuid.UUID, state string, code *string) (BusinessInvitationDetail, error) {
				return BusinessInvitationDetail{
					ID:                id,
					Status:            InvitationStatusOpen,
					DeliveryState:     state,
					DeliveryErrorCode: code,
				}, nil
			},
		}

		r := NewBusinessInvitationReissuer(store, delivery, func() time.Time { return now })
		res, err := r.Reissue(context.Background(), adminID, accountID)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if res.LatestInvitation.DeliveryState != DeliveryStateFailed || res.LatestInvitation.DeliveryErrorCode == nil {
			t.Fatalf("expected failed delivery state, got %+v", res.LatestInvitation)
		}
	})

	t.Run("propagates store errors without calling delivery", func(t *testing.T) {
		delivery := &fakeBusinessInvitationDelivery{}
		rateErr := &BusinessInvitationRateLimitError{
			RetryAfterSeconds: 45,
			RetryAvailableAt:  now.Add(45 * time.Second),
		}
		store := &fakeBusinessInvitationStore{
			reissueFn: func(_ context.Context, _ ReissueBusinessInvitationRecord) (BusinessInvitationSummary, error) {
				return BusinessInvitationSummary{}, rateErr
			},
		}

		r := NewBusinessInvitationReissuer(store, delivery, func() time.Time { return now })
		_, err := r.Reissue(context.Background(), adminID, accountID)
		if !errors.Is(err, rateErr) {
			t.Fatalf("expected rate limit error, got %v", err)
		}
		if delivery.sentToken != "" {
			t.Fatal("expected delivery not to be called when store rejects reissue")
		}
	})
}

func TestBusinessInvitationRevoker(t *testing.T) {
	now := time.Date(2026, 12, 8, 9, 3, 0, 0, time.UTC)
	accountID := uuid.New()

	t.Run("revokes open invitation and keeps account pending", func(t *testing.T) {
		store := &fakeBusinessInvitationStore{
			revokeFn: func(_ context.Context, id uuid.UUID, gotNow time.Time) (BusinessInvitationSummary, error) {
				if id != accountID || !gotNow.Equal(now) {
					t.Fatalf("unexpected args: id=%s now=%v", id, gotNow)
				}
				return BusinessInvitationSummary{
					AccountID:     accountID,
					AccountStatus: StatusPendingActivation,
					LatestInvitation: BusinessInvitationDetail{
						Status:    InvitationStatusRevoked,
						RevokedAt: &now,
					},
				}, nil
			},
		}

		r := NewBusinessInvitationRevoker(store, func() time.Time { return now })
		res, err := r.Revoke(context.Background(), accountID)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if res.AccountStatus != StatusPendingActivation || res.LatestInvitation.Status != InvitationStatusRevoked {
			t.Fatalf("unexpected revoke result: %+v", res)
		}
	})
}
