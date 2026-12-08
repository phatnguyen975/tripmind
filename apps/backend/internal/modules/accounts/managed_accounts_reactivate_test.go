package accounts

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

type fakeReactivateStore struct {
	detail        ManagedAccountDetail
	reactivateErr error
}

func (f *fakeReactivateStore) ReactivateManagedAccount(_ context.Context, input ReactivateManagedAccountInput, actionID uuid.UUID, actedAt time.Time) (ManagedAccountDetail, error) {
	if f.reactivateErr != nil {
		return ManagedAccountDetail{}, f.reactivateErr
	}
	if f.detail.ActivatedAt != nil {
		f.detail.Status = StatusActive
	} else {
		f.detail.Status = StatusPendingActivation
	}
	f.detail.StatusHistory = []StatusActionEntry{{
		ActionID:      actionID,
		Action:        "reactivate",
		Reason:        input.Reason,
		ActedAt:       actedAt,
		Actor:         StatusActionActor{AccountID: input.AdminID, DisplayName: "Admin", Email: "admin@tripmind.example"},
		DeliveryState: DeliveryStatePending,
	}}
	return f.detail, nil
}

func (f *fakeReactivateStore) UpdateStatusActionDelivery(_ context.Context, _ uuid.UUID, _ string, _ *string) error {
	return nil
}

func TestManagedAccountReactivateServiceValidationAndDelivery(t *testing.T) {
	t.Parallel()

	accountID := uuid.New()
	adminID := uuid.New()
	now := time.Now().UTC()

	t.Run("rejects overlong reason without calling store or delivery", func(t *testing.T) {
		store := &fakeReactivateStore{}
		delivery := &fakeStatusDelivery{}
		svc := NewManagedAccountReactivateService(store, delivery)

		overlong := strings.Repeat("a", 501)
		_, err := svc.Reactivate(context.Background(), ReactivateManagedAccountInput{
			AccountID: accountID,
			AdminID:   adminID,
			Reason:    &overlong,
		})
		if !errors.Is(err, ErrInvalidReactivationReason) {
			t.Fatalf("expected ErrInvalidReactivationReason, got %v", err)
		}
		if delivery.sentCount != 0 {
			t.Fatalf("expected 0 emails sent, got %d", delivery.sentCount)
		}
	})

	t.Run("normalizes blank reason to nil and records sent delivery", func(t *testing.T) {
		store := &fakeReactivateStore{detail: ManagedAccountDetail{AccountID: accountID, Email: "linh@example.com", DisplayName: "Linh", ActivatedAt: &now}}
		delivery := &fakeStatusDelivery{}
		svc := NewManagedAccountReactivateService(store, delivery)

		blank := "   "
		detail, err := svc.Reactivate(context.Background(), ReactivateManagedAccountInput{
			AccountID: accountID,
			AdminID:   adminID,
			Reason:    &blank,
		})
		if err != nil {
			t.Fatalf("Reactivate error = %v", err)
		}
		if detail.Status != StatusActive || detail.StatusHistory[0].Reason != nil || detail.StatusHistory[0].DeliveryState != DeliveryStateSent {
			t.Fatalf("unexpected detail: %+v", detail)
		}
	})

	t.Run("keeps reactivation when email delivery fails", func(t *testing.T) {
		store := &fakeReactivateStore{detail: ManagedAccountDetail{AccountID: accountID, Email: "biz@example.com", DisplayName: "Biz"}}
		delivery := &fakeStatusDelivery{reactivateErr: errors.New("smtp down")}
		svc := NewManagedAccountReactivateService(store, delivery)

		detail, err := svc.Reactivate(context.Background(), ReactivateManagedAccountInput{
			AccountID: accountID,
			AdminID:   adminID,
		})
		if err != nil {
			t.Fatalf("Reactivate error = %v", err)
		}
		if detail.Status != StatusPendingActivation || detail.StatusHistory[0].DeliveryState != DeliveryStateFailed {
			t.Fatalf("unexpected detail: %+v", detail)
		}
	})
}
