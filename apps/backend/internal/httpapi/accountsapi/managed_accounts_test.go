package accountsapi_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi/accountsapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
)

type stubManagedAccountLister struct {
	fn func(ctx context.Context, input accounts.ListManagedAccountsInput) (accounts.ManagedAccountPage, error)
}

func (s *stubManagedAccountLister) List(ctx context.Context, input accounts.ListManagedAccountsInput) (accounts.ManagedAccountPage, error) {
	return s.fn(ctx, input)
}

type stubManagedAccountInspector struct {
	fn func(ctx context.Context, accountID uuid.UUID) (accounts.ManagedAccountDetail, error)
}

func (s *stubManagedAccountInspector) Get(ctx context.Context, accountID uuid.UUID) (accounts.ManagedAccountDetail, error) {
	return s.fn(ctx, accountID)
}

type stubAuthorityStore struct {
	fn func(ctx context.Context, accountID string) (accounts.Authority, error)
}

func (s *stubAuthorityStore) FindCurrentAuthority(ctx context.Context, accountID string) (accounts.Authority, error) {
	return s.fn(ctx, accountID)
}

func testAuthAndTokens(t *testing.T, role string) (accounts.Authorization, string) {
	t.Helper()
	tokens := accounts.NewAccessTokens([]byte("01234567890123456789012345678901"))
	accountID := uuid.NewString()
	tok, err := tokens.Issue(accountID, 1, time.Now().UTC())
	if err != nil {
		t.Fatalf("issue token: %v", err)
	}
	auth := accounts.Authorization{
		Tokens: tokens,
		Store: &stubAuthorityStore{
			fn: func(_ context.Context, id string) (accounts.Authority, error) {
				return accounts.Authority{AccountID: id, Role: role, Status: accounts.StatusActive, AuthVersion: 1}, nil
			},
		},
	}
	return auth, tok
}

func TestManagedAccountsAuthorizationAndCacheControl(t *testing.T) {
	memberAuth, memberTok := testAuthAndTokens(t, accounts.RoleMember)
	bizAuth, bizTok := testAuthAndTokens(t, accounts.RoleBusiness)

	for _, tc := range []struct {
		name   string
		auth   accounts.Authorization
		path   string
		header string
		status int
	}{
		{name: "signed out list", auth: memberAuth, path: "/admin/accounts", status: http.StatusUnauthorized},
		{name: "member list", auth: memberAuth, path: "/admin/accounts", header: "Bearer " + memberTok, status: http.StatusForbidden},
		{name: "business inspect", auth: bizAuth, path: "/admin/accounts/" + uuid.NewString(), header: "Bearer " + bizTok, status: http.StatusForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			router := httpapi.NewRouter("http://localhost:5173")
			accountsapi.RegisterRoutes(router, "http://localhost:5173", accountsapi.Services{
				Authorization: tc.auth,
			})
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			if tc.header != "" {
				req.Header.Set("Authorization", tc.header)
			}
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != tc.status {
				t.Fatalf("expected %d, got %d (%s)", tc.status, rec.Code, rec.Body.String())
			}
			if got := rec.Header().Get("Cache-Control"); got != "no-store" {
				t.Fatalf("expected Cache-Control: no-store, got %q", got)
			}
		})
	}
}

func TestListAndInspectManagedAccountsHTTP(t *testing.T) {
	targetID := uuid.MustParse("9d4e2f10-3a8b-4c6d-8e1f-2b5a7c9d0e11")
	now := time.Date(2026, 12, 9, 5, 0, 0, 0, time.UTC)

	adminAuth, adminTok := testAuthAndTokens(t, accounts.RoleAdmin)
	router := httpapi.NewRouter("http://localhost:5173")
	accountsapi.RegisterRoutes(router, "http://localhost:5173", accountsapi.Services{
		Authorization: adminAuth,
		ManagedAccountLister: &stubManagedAccountLister{
			fn: func(_ context.Context, input accounts.ListManagedAccountsInput) (accounts.ManagedAccountPage, error) {
				if input.Role == "admin" {
					return accounts.ManagedAccountPage{}, &accounts.InvalidManagedAccountQueryError{
						InvalidParameters: []accounts.InvalidQueryParameter{{Name: "role", Code: "invalidValue", Message: "Choose member or business."}},
					}
				}
				return accounts.ManagedAccountPage{
					Items: []accounts.ManagedAccountSummary{
						{AccountID: targetID, DisplayName: "Linh Tran", Email: "linh@example.com", Role: accounts.RoleMember, Status: accounts.StatusActive, CreatedAt: now, ActivatedAt: &now},
					},
				}, nil
			},
		},
		ManagedAccountInspector: &stubManagedAccountInspector{
			fn: func(_ context.Context, id uuid.UUID) (accounts.ManagedAccountDetail, error) {
				if id != targetID {
					return accounts.ManagedAccountDetail{}, accounts.ErrManagedAccountNotFound
				}
				return accounts.ManagedAccountDetail{
					AccountID:          targetID,
					DisplayName:        "Linh Tran",
					Email:              "linh@example.com",
					Role:               accounts.RoleMember,
					Status:             accounts.StatusActive,
					CreatedAt:          now,
					ActivatedAt:        &now,
					SignInMethods:      accounts.SignInMethods{HasLocalPassword: true, LinkedProviders: []string{"google"}},
					ActiveSessionCount: 1,
					StatusHistory:      []accounts.StatusActionEntry{},
				}, nil
			},
		},
	})

	// 200 list
	req := httptest.NewRequest(http.MethodGet, "/admin/accounts?limit=20", nil)
	req.Header.Set("Authorization", "Bearer "+adminTok)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("unexpected list response: %d %s", rec.Code, rec.Body.String())
	}

	// 400 unknown query parameter
	req = httptest.NewRequest(http.MethodGet, "/admin/accounts?unknown=1", nil)
	req.Header.Set("Authorization", "Bearer "+adminTok)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for unknown param, got %d", rec.Code)
	}

	// 400 role=admin
	req = httptest.NewRequest(http.MethodGet, "/admin/accounts?role=admin", nil)
	req.Header.Set("Authorization", "Bearer "+adminTok)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for role=admin, got %d", rec.Code)
	}

	// 200 inspect
	req = httptest.NewRequest(http.MethodGet, "/admin/accounts/"+targetID.String(), nil)
	req.Header.Set("Authorization", "Bearer "+adminTok)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 inspect, got %d (%s)", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal inspect response: %v", err)
	}
	if body["accountId"] != targetID.String() {
		t.Fatalf("unexpected accountId: %v", body["accountId"])
	}

	// 404 malformed UUID
	req = httptest.NewRequest(http.MethodGet, "/admin/accounts/not-a-uuid", nil)
	req.Header.Set("Authorization", "Bearer "+adminTok)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for malformed UUID, got %d", rec.Code)
	}
}

type stubManagedAccountSuspender struct {
	detail accounts.ManagedAccountDetail
	err    error
}

func (s stubManagedAccountSuspender) Suspend(_ context.Context, _ accounts.SuspendManagedAccountInput) (accounts.ManagedAccountDetail, error) {
	return s.detail, s.err
}

type stubManagedAccountReactivator struct {
	detail accounts.ManagedAccountDetail
	err    error
}

func (s stubManagedAccountReactivator) Reactivate(_ context.Context, _ accounts.ReactivateManagedAccountInput) (accounts.ManagedAccountDetail, error) {
	return s.detail, s.err
}

func TestManagedAccountsSuspendAndReactivateHTTP(t *testing.T) {
	t.Parallel()

	adminID := uuid.New()
	targetID := uuid.New()
	now := time.Now().UTC()

	tokens := accounts.NewAccessTokens([]byte("0123456789abcdef0123456789abcdef"))
	adminTok, err := tokens.Issue(adminID.String(), 1, now)
	if err != nil {
		t.Fatalf("issue admin token: %v", err)
	}
	authStore := &stubAuthorityStore{
		fn: func(_ context.Context, accountID string) (accounts.Authority, error) {
			if accountID == adminID.String() {
				return accounts.Authority{AccountID: adminID.String(), Role: accounts.RoleAdmin, Status: accounts.StatusActive, AuthVersion: 1}, nil
			}
			return accounts.Authority{}, accounts.ErrInvalidAccessToken
		},
	}

	router := httpapi.NewRouter("http://localhost:5173")
	accountsapi.RegisterRoutes(router, "https://tripmind.example", accountsapi.Services{
		Authorization: accounts.Authorization{Tokens: tokens, Store: authStore},
		ManagedAccountSuspender: stubManagedAccountSuspender{
			detail: accounts.ManagedAccountDetail{
				AccountID: targetID, DisplayName: "Linh", Email: "linh@example.com", Role: accounts.RoleMember,
				Status: accounts.StatusSuspended, CreatedAt: now,
			},
		},
		ManagedAccountReactivator: stubManagedAccountReactivator{
			err: accounts.ErrAccountNotSuspended,
		},
	})

	// 401 signed out
	req := httptest.NewRequest(http.MethodPost, "/admin/accounts/"+targetID.String()+"/suspension", strings.NewReader(`{"reason":"spam"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}

	// 422 blank reason
	req = httptest.NewRequest(http.MethodPost, "/admin/accounts/"+targetID.String()+"/suspension", strings.NewReader(`{"reason":"   "}`))
	req.Header.Set("Authorization", "Bearer "+adminTok)
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("expected 422 + no-store, got %d (%s)", rec.Code, rec.Body.String())
	}

	// 200 suspend
	req = httptest.NewRequest(http.MethodPost, "/admin/accounts/"+targetID.String()+"/suspension", strings.NewReader(`{"reason":"Repeated spam"}`))
	req.Header.Set("Authorization", "Bearer "+adminTok)
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("expected 200 + no-store, got %d (%s)", rec.Code, rec.Body.String())
	}

	// 409 reactivate when not suspended
	req = httptest.NewRequest(http.MethodPost, "/admin/accounts/"+targetID.String()+"/reactivation", strings.NewReader(`{}`))
	req.Header.Set("Authorization", "Bearer "+adminTok)
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("expected 409 + no-store, got %d (%s)", rec.Code, rec.Body.String())
	}
}
