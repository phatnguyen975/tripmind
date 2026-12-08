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
	// ErrAccountAlreadySuspended is returned when suspending an already-suspended account.
	ErrAccountAlreadySuspended = errors.New("account already suspended")
	// ErrInvalidSuspensionReason is returned when the suspension reason is blank or exceeds 500 characters.
	ErrInvalidSuspensionReason = errors.New("invalid suspension reason")
)

// SuspendManagedAccountInput carries the parameters for suspending a managed account.
type SuspendManagedAccountInput struct {
	AccountID uuid.UUID
	AdminID   uuid.UUID
	Reason    string
}

// SuspendManagedAccountStore defines the persistence port for suspending a managed account.
type SuspendManagedAccountStore interface {
	SuspendManagedAccount(ctx context.Context, input SuspendManagedAccountInput, actionID uuid.UUID, actedAt time.Time) (ManagedAccountDetail, error)
	UpdateStatusActionDelivery(ctx context.Context, actionID uuid.UUID, state string, errorCode *string) error
}

// ManagedAccountSuspendService suspends managed accounts and sends post-commit notification emails.
type ManagedAccountSuspendService struct {
	store    SuspendManagedAccountStore
	delivery AccountStatusDelivery
	now      func() time.Time
	newID    func() uuid.UUID
}

// NewManagedAccountSuspendService constructs a ManagedAccountSuspendService.
func NewManagedAccountSuspendService(store SuspendManagedAccountStore, delivery AccountStatusDelivery) *ManagedAccountSuspendService {
	return &ManagedAccountSuspendService{
		store:    store,
		delivery: delivery,
		now:      func() time.Time { return time.Now().UTC() },
		newID:    uuid.New,
	}
}

// Suspend locks and suspends a managed account, then sends a post-commit notification email.
func (s *ManagedAccountSuspendService) Suspend(ctx context.Context, input SuspendManagedAccountInput) (ManagedAccountDetail, error) {
	if input.AccountID == uuid.Nil {
		return ManagedAccountDetail{}, ErrManagedAccountNotFound
	}
	trimmed := strings.TrimSpace(input.Reason)
	if trimmed == "" || utf8.RuneCountInString(trimmed) > 500 {
		return ManagedAccountDetail{}, ErrInvalidSuspensionReason
	}
	input.Reason = trimmed

	actionID := s.newID()
	actedAt := s.now()
	detail, err := s.store.SuspendManagedAccount(ctx, input, actionID, actedAt)
	if err != nil {
		return ManagedAccountDetail{}, err
	}

	if s.delivery == nil {
		return detail, nil
	}

	deliveryState := DeliveryStateSent
	var errCode *string
	if sendErr := s.delivery.SendAccountSuspended(ctx, detail.Email, detail.DisplayName, input.Reason); sendErr != nil {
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
