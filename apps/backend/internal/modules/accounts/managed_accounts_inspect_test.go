package accounts_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
)

type fakeManagedAccountInspectStore struct {
	getFn func(ctx context.Context, accountID uuid.UUID) (accounts.ManagedAccountDetail, error)
}

func (f *fakeManagedAccountInspectStore) GetManagedAccount(ctx context.Context, accountID uuid.UUID) (accounts.ManagedAccountDetail, error) {
	return f.getFn(ctx, accountID)
}

func TestGetManagedAccountSuccessAndNotFound(t *testing.T) {
	targetID := uuid.MustParse("9d4e2f10-3a8b-4c6d-8e1f-2b5a7c9d0e11")
	now := time.Date(2026, 12, 9, 5, 0, 0, 0, time.UTC)

	store := &fakeManagedAccountInspectStore{
		getFn: func(_ context.Context, id uuid.UUID) (accounts.ManagedAccountDetail, error) {
			if id != targetID {
				return accounts.ManagedAccountDetail{}, accounts.ErrManagedAccountNotFound
			}
			return accounts.ManagedAccountDetail{
				AccountID:   targetID,
				DisplayName: "Linh Tran",
				Email:       "linh@example.com",
				Role:        accounts.RoleMember,
				Status:      accounts.StatusActive,
				CreatedAt:   now,
				ActivatedAt: &now,
				SignInMethods: accounts.SignInMethods{
					HasLocalPassword: true,
					LinkedProviders:  []string{"google"},
				},
				ActiveSessionCount: 1,
				StatusHistory:      []accounts.StatusActionEntry{},
			}, nil
		},
	}

	svc := accounts.NewManagedAccountInspectService(store)

	detail, err := svc.Get(context.Background(), targetID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if detail.AccountID != targetID || !detail.SignInMethods.HasLocalPassword || detail.ActiveSessionCount != 1 {
		t.Fatalf("unexpected detail: %+v", detail)
	}

	_, err = svc.Get(context.Background(), uuid.New())
	if !errors.Is(err, accounts.ErrManagedAccountNotFound) {
		t.Fatalf("expected ErrManagedAccountNotFound, got %v", err)
	}
}
