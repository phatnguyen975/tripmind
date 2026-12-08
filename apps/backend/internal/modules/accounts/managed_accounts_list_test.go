package accounts_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
)

type fakeManagedAccountListStore struct {
	browseFn func(ctx context.Context, query accounts.ManagedAccountBrowseQuery) ([]accounts.ManagedAccountSummary, error)
	searchFn func(ctx context.Context, query accounts.ManagedAccountSearchQuery) ([]accounts.ManagedAccountSearchRow, error)
}

func (f *fakeManagedAccountListStore) ListManagedAccountsBrowse(ctx context.Context, query accounts.ManagedAccountBrowseQuery) ([]accounts.ManagedAccountSummary, error) {
	return f.browseFn(ctx, query)
}

func (f *fakeManagedAccountListStore) ListManagedAccountsSearch(ctx context.Context, query accounts.ManagedAccountSearchQuery) ([]accounts.ManagedAccountSearchRow, error) {
	return f.searchFn(ctx, query)
}

func TestListManagedAccountsBrowseAndPagination(t *testing.T) {
	id1 := uuid.MustParse("11111111-1111-4111-8111-111111111111")
	id2 := uuid.MustParse("22222222-2222-4222-8222-222222222222")
	t1 := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)

	store := &fakeManagedAccountListStore{
		browseFn: func(_ context.Context, query accounts.ManagedAccountBrowseQuery) ([]accounts.ManagedAccountSummary, error) {
			if query.Limit != 2 {
				t.Fatalf("expected fetch limit 2 (limit+1), got %d", query.Limit)
			}
			return []accounts.ManagedAccountSummary{
				{AccountID: id1, DisplayName: "Linh Tran", Email: "linh@example.com", Role: accounts.RoleMember, Status: accounts.StatusActive, CreatedAt: t1, ActivatedAt: &t1},
				{AccountID: id2, DisplayName: "Saigon Craft", Email: "hello@saigoncraft.example", Role: accounts.RoleBusiness, Status: accounts.StatusPendingActivation, CreatedAt: t2},
			}, nil
		},
	}

	svc := accounts.NewManagedAccountListService(store)
	page, err := svc.List(context.Background(), accounts.ListManagedAccountsInput{
		Q:     "   ",
		Limit: 1,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(page.Items) != 1 || page.Items[0].AccountID != id1 {
		t.Fatalf("unexpected page items: %+v", page.Items)
	}
	if page.NextCursor == nil || *page.NextCursor == "" {
		t.Fatal("expected non-empty nextCursor")
	}
}

func TestListManagedAccountsValidationErrors(t *testing.T) {
	svc := accounts.NewManagedAccountListService(&fakeManagedAccountListStore{})

	cases := []struct {
		name  string
		input accounts.ListManagedAccountsInput
		param string
	}{
		{name: "role admin", input: accounts.ListManagedAccountsInput{Role: "admin", Limit: 20}, param: "role"},
		{name: "unsupported status", input: accounts.ListManagedAccountsInput{Status: "deleted", Limit: 20}, param: "status"},
		{name: "q too long", input: accounts.ListManagedAccountsInput{Q: strings.Repeat("a", 255), Limit: 20}, param: "q"},
		{name: "limit zero", input: accounts.ListManagedAccountsInput{Limit: 0}, param: "limit"},
		{name: "limit over 50", input: accounts.ListManagedAccountsInput{Limit: 51}, param: "limit"},
		{name: "malformed cursor", input: accounts.ListManagedAccountsInput{Limit: 20, Cursor: "not-valid-base64!"}, param: "cursor"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := svc.List(context.Background(), tc.input)
			var qErr *accounts.InvalidManagedAccountQueryError
			if !errors.As(err, &qErr) {
				t.Fatalf("expected InvalidManagedAccountQueryError, got %v", err)
			}
			if len(qErr.InvalidParameters) == 0 || qErr.InvalidParameters[0].Name != tc.param {
				t.Fatalf("expected invalid parameter %q, got %+v", tc.param, qErr.InvalidParameters)
			}
		})
	}
}
