package planningapi_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi/planningapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

type stubAdminAuthStore struct{}

func (stubAdminAuthStore) FindCurrentAuthority(_ context.Context, accountID string) (accounts.Authority, error) {
	role := "member"
	if accountID == "0c1d2e3f-4a5b-4c6d-8e7f-9a0b1c2d3e4f" {
		role = "admin"
	}
	return accounts.Authority{AccountID: accountID, Role: role, Status: "active", AuthVersion: 1}, nil
}

type stubAdminUsageLimits struct {
	limits    planning.AgentUsageLimits
	updated   planning.AgentUsageLimit
	changeErr error
	page      planning.AgentUsageLimitChangePage
}

func (s *stubAdminUsageLimits) Get(context.Context) (planning.AgentUsageLimits, error) {
	return s.limits, nil
}

func (s *stubAdminUsageLimits) Change(context.Context, string, planning.AgentUsageScope, int, int64) (planning.AgentUsageLimit, error) {
	return s.updated, s.changeErr
}

func (s *stubAdminUsageLimits) ListChanges(context.Context, planning.AgentUsageLimitChangeFilter) (planning.AgentUsageLimitChangePage, error) {
	return s.page, nil
}

func newAdminLimitsRouter(t *testing.T, mgr planningapi.AgentUsageLimitsManager) (*gin.Engine, accounts.AccessTokens) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	tokens := accounts.NewAccessTokens([]byte("0123456789abcdef0123456789abcdef"))
	auth := accounts.Authorization{
		Tokens: tokens,
		Store:  stubAdminAuthStore{},
	}
	router := gin.New()
	planningapi.RegisterRoutes(router, planningapi.Services{
		Authorization:    auth,
		AgentUsageLimits: mgr,
	})
	return router, tokens
}

func TestAdminAgentUsageLimitsHTTPContracts(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 20, 2, 15, 0, 0, time.UTC)
	mgr := &stubAdminUsageLimits{
		limits: planning.AgentUsageLimits{
			Individual: planning.AgentUsageLimit{Scope: planning.AgentUsageScopeIndividual, DailyLimit: 5, DefaultLimit: 5, IsDefault: true, Revision: 1},
			Group:      planning.AgentUsageLimit{Scope: planning.AgentUsageScopeGroup, DailyLimit: 10, DefaultLimit: 10, IsDefault: true, Revision: 1},
		},
		updated: planning.AgentUsageLimit{Scope: planning.AgentUsageScopeIndividual, DailyLimit: 8, DefaultLimit: 5, IsDefault: false, Revision: 2, LastChangedAt: &now},
		page: planning.AgentUsageLimitChangePage{
			Items: []planning.AgentUsageLimitChange{
				{
					ChangeID:      "9a8b7c6d-5e4f-4a3b-8c2d-1e0f9a8b7c6d",
					Scope:         planning.AgentUsageScopeIndividual,
					PreviousLimit: 5,
					NewLimit:      8,
					Revision:      2,
					ChangedAt:     now,
					ChangedBy:     planning.AgentUsageLimitActor{AccountID: "0c1d2e3f-4a5b-4c6d-8e7f-9a0b1c2d3e4f", DisplayName: "TripMind Admin"},
				},
			},
		},
	}

	router, tokens := newAdminLimitsRouter(t, mgr)
	issuedAt := time.Now()
	adminTok, err := tokens.Issue("0c1d2e3f-4a5b-4c6d-8e7f-9a0b1c2d3e4f", 1, issuedAt)
	if err != nil {
		t.Fatal(err)
	}
	memberTok, err := tokens.Issue("1c1d2e3f-4a5b-4c6d-8e7f-9a0b1c2d3e4f", 1, issuedAt)
	if err != nil {
		t.Fatal(err)
	}

	t.Run("enforces active admin and Cache-Control: no-store", func(t *testing.T) {
		for _, tc := range []struct {
			method string
			path   string
			token  string
			want   int
		}{
			{http.MethodGet, "/admin/agent-usage-limits", "", http.StatusUnauthorized},
			{http.MethodGet, "/admin/agent-usage-limits", memberTok, http.StatusForbidden},
			{http.MethodPut, "/admin/agent-usage-limits/individual", memberTok, http.StatusForbidden},
			{http.MethodGet, "/admin/agent-usage-limit-changes", memberTok, http.StatusForbidden},
		} {
			req := httptest.NewRequest(tc.method, tc.path, nil)
			if tc.token != "" {
				req.Header.Set("Authorization", "Bearer "+tc.token)
			}
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("%s %s status = %d, want %d", tc.method, tc.path, rec.Code, tc.want)
			}
			if rec.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("%s %s Cache-Control = %q, want no-store", tc.method, tc.path, rec.Header().Get("Cache-Control"))
			}
		}
	})

	t.Run("PUT validates scope, content-type, json, and fields", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			path string
			ct   string
			body string
			want int
		}{
			{"unknown scope", "/admin/agent-usage-limits/weekly", "application/json", `{"dailyLimit":5,"revision":1}`, http.StatusNotFound},
			{"unsupported media type", "/admin/agent-usage-limits/individual", "text/plain", `{"dailyLimit":5,"revision":1}`, http.StatusUnsupportedMediaType},
			{"invalid json", "/admin/agent-usage-limits/individual", "application/json", `{`, http.StatusBadRequest},
			{"negative limit", "/admin/agent-usage-limits/individual", "application/json", `{"dailyLimit":-1,"revision":1}`, http.StatusUnprocessableEntity},
			{"fractional limit", "/admin/agent-usage-limits/individual", "application/json", `{"dailyLimit":2.5,"revision":1}`, http.StatusUnprocessableEntity},
			{"over max limit", "/admin/agent-usage-limits/individual", "application/json", `{"dailyLimit":101,"revision":1}`, http.StatusUnprocessableEntity},
			{"missing limit", "/admin/agent-usage-limits/individual", "application/json", `{"revision":1}`, http.StatusUnprocessableEntity},
		} {
			req := httptest.NewRequest(http.MethodPut, tc.path, strings.NewReader(tc.body))
			req.Header.Set("Authorization", "Bearer "+adminTok)
			req.Header.Set("Content-Type", tc.ct)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("%s: status = %d, want %d (%s)", tc.name, rec.Code, tc.want, rec.Body.String())
			}
		}
	})

	t.Run("PUT returns 409 with currentLimit on stale revision", func(t *testing.T) {
		mgr.changeErr = &planning.AgentUsageLimitRevisionStaleError{
			CurrentLimit: planning.AgentUsageLimit{Scope: planning.AgentUsageScopeGroup, DailyLimit: 12, DefaultLimit: 10, IsDefault: false, Revision: 4, LastChangedAt: &now},
		}
		req := httptest.NewRequest(http.MethodPut, "/admin/agent-usage-limits/group", strings.NewReader(`{"dailyLimit":15,"revision":3}`))
		req.Header.Set("Authorization", "Bearer "+adminTok)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusConflict {
			t.Fatalf("status = %d, want 409", rec.Code)
		}
		var body map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if body["type"] != "urn:tripmind:problem:agent-usage-limit-revision-stale" || body["currentLimit"] == nil {
			t.Fatalf("unexpected 409 body: %+v", body)
		}
	})

	t.Run("GET changes rejects invalid query parameters with 400", func(t *testing.T) {
		for _, q := range []string{"scope=weekly", "limit=0", "limit=51", "cursor=bad", "unknown=1"} {
			req := httptest.NewRequest(http.MethodGet, "/admin/agent-usage-limit-changes?"+q, nil)
			req.Header.Set("Authorization", "Bearer "+adminTok)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("query %q status = %d, want 400", q, rec.Code)
			}
		}
	})
}
