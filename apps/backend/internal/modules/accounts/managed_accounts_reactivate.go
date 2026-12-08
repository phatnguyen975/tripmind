package accounts

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

var (
	// ErrAccountNotSuspended is returned when reactivating an account that is not suspended.
	ErrAccountNotSuspended = errors.New("account is not suspended")
	// ErrInvalidReactivationReason is returned when the reactivation reason exceeds 500 characters.
	ErrInvalidReactivationReason = errors.New("invalid reactivation reason")
)

// ReactivateManagedAccountInput carries the parameters for reactivating a suspended managed account.
type ReactivateManagedAccountInput struct {
	AccountID uuid.UUID
	AdminID   uuid.UUID
	Reason    *string
}

// ReactivateManagedAccountStore defines the persistence port for reactivating a suspended managed account.
type ReactivateManagedAccountStore interface {
	ReactivateManagedAccount(ctx context.Context, input ReactivateManagedAccountInput, actionID uuid.UUID, actedAt time.Time) (ManagedAccountDetail, error)
	UpdateStatusActionDelivery(ctx context.Context, actionID uuid.UUID, state string, errorCode *string) error
}

// ManagedAccountReactivateService reactivates suspended managed accounts and sends post-commit notification emails.
type ManagedAccountReactivateService struct {
	store    ReactivateManagedAccountStore
	delivery AccountStatusDelivery
	now      func() time.Time
	newID    func() uuid.UUID
}

// NewManagedAccountReactivateService constructs a ManagedAccountReactivateService.
func NewManagedAccountReactivateService(store ReactivateManagedAccountStore, delivery AccountStatusDelivery) *ManagedAccountReactivateService {
	return &ManagedAccountReactivateService{
		store:    store,
		delivery: delivery,
		now:      func() time.Time { return time.Now().UTC() },
		newID:    uuid.New,
	}
}

// Reactivate locks and reactivates a suspended managed account, then sends a post-commit notification email.
func (s *ManagedAccountReactivateService) Reactivate(ctx context.Context, input ReactivateManagedAccountInput) (ManagedAccountDetail, error) {
	if input.AccountID == uuid.Nil {
		return ManagedAccountDetail{}, ErrManagedAccountNotFound
	}
	if input.Reason != nil {
		trimmed := strings.TrimSpace(*input.Reason)
		if trimmed == "" {
			input.Reason = nil
		} else if utf8.RuneCountInString(trimmed) > 500 {
			return ManagedAccountDetail{}, ErrInvalidReactivationReason
		} else {
			input.Reason = &trimmed
		}
	}

	actionID := s.newID()
	actedAt := s.now()
	detail, err := s.store.ReactivateManagedAccount(ctx, input, actionID, actedAt)
	if err != nil {
		return ManagedAccountDetail{}, err
	}

	if s.delivery == nil {
		return detail, nil
	}

	deliveryState := DeliveryStateSent
	var errCode *string
	if sendErr := s.delivery.SendAccountReactivated(ctx, detail.Email, detail.DisplayName, input.Reason); sendErr != nil {
		deliveryState = DeliveryStateFailed
		code := SafeDeliveryErrorCode(sendErr)
		errCode = &code
	}

	if updateErr := s.store.UpdateStatusActionDelivery(ctx, actionID, deliveryState, errCode); updateErr == nil {
		for i := range detail.StatusHistory {
			if detail.StatusHistory[i].ActionID == actionID {
				detail.StatusHistory[i].DeliveryState = deliveryState
				detail.StatusHistory[i].DeliveryErrorCode = errCode
				break
			}
		}
	}
	return detail, nil
}
