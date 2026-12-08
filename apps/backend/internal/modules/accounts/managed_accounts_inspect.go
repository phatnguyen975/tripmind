package accounts

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

// ErrManagedAccountNotFound is returned when the target account does not exist or is an admin account.
var ErrManagedAccountNotFound = errors.New("managed account not found")

// SignInMethods summarizes non-sensitive authentication methods for a managed account.
type SignInMethods struct {
	HasLocalPassword bool
	LinkedProviders  []string
}

// StatusActionActor identifies the administrator who performed a status action.
type StatusActionActor struct {
	AccountID   uuid.UUID
	DisplayName string
	Email       string
}

// StatusActionEntry represents one persisted suspension or reactivation record.
type StatusActionEntry struct {
	ActionID          uuid.UUID
	Action            string
	Reason            *string
	ActedAt           time.Time
	Actor             StatusActionActor
	DeliveryState     string
	DeliveryErrorCode *string
}

// ManagedAccountDetail represents the administrative detail view of a managed account.
type ManagedAccountDetail struct {
	AccountID          uuid.UUID
	DisplayName        string
	Email              string
	AvatarURL          *string
	Role               string
	Status             string
	CreatedAt          time.Time
	ActivatedAt        *time.Time
	SignInMethods      SignInMethods
	ActiveSessionCount int64
	StatusHistory      []StatusActionEntry
}

// ManagedAccountInspectStore defines the persistence port for inspecting a managed account.
type ManagedAccountInspectStore interface {
	GetManagedAccount(ctx context.Context, accountID uuid.UUID) (ManagedAccountDetail, error)
}

// ManagedAccountInspectService retrieves non-private administrative details for a managed account.
type ManagedAccountInspectService struct {
	store ManagedAccountInspectStore
}

// NewManagedAccountInspectService constructs a ManagedAccountInspectService.
func NewManagedAccountInspectService(store ManagedAccountInspectStore) *ManagedAccountInspectService {
	return &ManagedAccountInspectService{store: store}
}

// Get returns the administrative detail view for a managed member or business account.
func (s *ManagedAccountInspectService) Get(ctx context.Context, accountID uuid.UUID) (ManagedAccountDetail, error) {
	if accountID == uuid.Nil {
		return ManagedAccountDetail{}, ErrManagedAccountNotFound
	}
	return s.store.GetManagedAccount(ctx, accountID)
}
