package accounts

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

type fakeSuspendStore struct {
	detail      ManagedAccountDetail
	suspendErr  error
	updateState string
	updateCode  *string
}

func (f *fakeSuspendStore) SuspendManagedAccount(_ context.Context, input SuspendManagedAccountInput, actionID uuid.UUID, actedAt time.Time) (ManagedAccountDetail, error) {
	if f.suspendErr != nil {
		return ManagedAccountDetail{}, f.suspendErr
	}
	reason := input.Reason
	f.detail.Status = StatusSuspended
	f.detail.ActiveSessionCount = 0
	f.detail.StatusHistory = []StatusActionEntry{{
		ActionID:      actionID,
		Action:        "suspend",
		Reason:        &reason,
		ActedAt:       actedAt,
		Actor:         StatusActionActor{AccountID: input.AdminID, DisplayName: "Admin", Email: "admin@tripmind.example"},
		DeliveryState: DeliveryStatePending,
	}}
	return f.detail, nil
}

func (f *fakeSuspendStore) UpdateStatusActionDelivery(_ context.Context, _ uuid.UUID, state string, errorCode *string) error {
	f.updateState = state
	f.updateCode = errorCode
	return nil
}

type fakeStatusDelivery struct {
	suspendErr    error
	reactivateErr error
	sentCount     int
}

func (f *fakeStatusDelivery) SendAccountSuspended(_ context.Context, _, _, _ string) error {
	f.sentCount++
	return f.suspendErr
}

func (f *fakeStatusDelivery) SendAccountReactivated(_ context.Context, _, _ string, _ *string) error {
	f.sentCount++
	return f.reactivateErr
}

func TestManagedAccountSuspendServiceValidationAndDelivery(t *testing.T) {
	t.Parallel()

	accountID := uuid.New()
	adminID := uuid.New()

	t.Run("rejects blank or overlong reason without calling store or delivery", func(t *testing.T) {
		store := &fakeSuspendStore{}
		delivery := &fakeStatusDelivery{}
		svc := NewManagedAccountSuspendService(store, delivery)

		for _, bad := range []string{"", "   \t\n ", strings.Repeat("a", 501)} {
			_, err := svc.Suspend(context.Background(), SuspendManagedAccountInput{
				AccountID: accountID,
				AdminID:   adminID,
				Reason:    bad,
			})
			if !errors.Is(err, ErrInvalidSuspensionReason) {
				t.Fatalf("expected ErrInvalidSuspensionReason for %q, got %v", bad, err)
			}
		}
		if delivery.sentCount != 0 {
			t.Fatalf("expected 0 emails sent, got %d", delivery.sentCount)
		}
	})

	t.Run("records sent delivery state on success", func(t *testing.T) {
		store := &fakeSuspendStore{detail: ManagedAccountDetail{AccountID: accountID, Email: "linh@example.com", DisplayName: "Linh"}}
		delivery := &fakeStatusDelivery{}
		svc := NewManagedAccountSuspendService(store, delivery)

		detail, err := svc.Suspend(context.Background(), SuspendManagedAccountInput{
			AccountID: accountID,
			AdminID:   adminID,
			Reason:    "  Repeated spam  ",
		})
		if err != nil {
			t.Fatalf("Suspend error = %v", err)
		}
		if detail.Status != StatusSuspended || detail.StatusHistory[0].DeliveryState != DeliveryStateSent {
			t.Fatalf("unexpected detail: %+v", detail)
		}
		if *detail.StatusHistory[0].Reason != "Repeated spam" {
			t.Fatalf("expected trimmed reason, got %q", *detail.StatusHistory[0].Reason)
		}
	})

	t.Run("keeps suspension when email delivery fails", func(t *testing.T) {
		store := &fakeSuspendStore{detail: ManagedAccountDetail{AccountID: accountID, Email: "linh@example.com", DisplayName: "Linh"}}
		delivery := &fakeStatusDelivery{suspendErr: errors.New("smtp down")}
		svc := NewManagedAccountSuspendService(store, delivery)

		detail, err := svc.Suspend(context.Background(), SuspendManagedAccountInput{
			AccountID: accountID,
			AdminID:   adminID,
			Reason:    "Terms violation",
		})
		if err != nil {
			t.Fatalf("Suspend error = %v", err)
		}
		if detail.Status != StatusSuspended || detail.StatusHistory[0].DeliveryState != DeliveryStateFailed {
			t.Fatalf("expected suspended + failed delivery, got %+v", detail)
		}
		if detail.StatusHistory[0].DeliveryErrorCode == nil || *detail.StatusHistory[0].DeliveryErrorCode != DeliveryErrorProviderUnavailable {
			t.Fatalf("expected provider_unavailable error code, got %v", detail.StatusHistory[0].DeliveryErrorCode)
		}
	})
}
