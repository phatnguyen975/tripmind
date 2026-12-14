package planningapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

type stubAgentAllowanceGetter struct {
	allowance planning.AgentAllowance
	err       error
}

func (s stubAgentAllowanceGetter) Get(context.Context, planning.Actor, string) (planning.AgentAllowance, error) {
	return s.allowance, s.err
}

func newAllowanceTestRouter(t *testing.T, status, role string, getter AgentAllowanceGetter) (*gin.Engine, string) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	tokens := accounts.NewAccessTokens(bytes.Repeat([]byte{0x47}, 32))
	token, err := tokens.Issue("member-1", 1, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	router := httpapi.NewRouter("")
	RegisterRoutes(router, Services{
		Authorization:  accounts.Authorization{Tokens: tokens, Store: authorityStub{member(status, role)}},
		AgentAllowance: getter,
	})
	return router, token
}

func TestGetAgentAllowanceHTTP(t *testing.T) {
	hoChiMinh := time.FixedZone("Asia/Ho_Chi_Minh", 7*3600)
	resetAt := time.Date(2026, 12, 21, 0, 0, 0, 0, hoChiMinh)

	t.Run("200 available individual allowance", func(t *testing.T) {
		router, token := newAllowanceTestRouter(t, "active", "member", stubAgentAllowanceGetter{
			allowance: planning.AgentAllowance{
				Scope:          planning.AgentUsageScopeIndividual,
				Status:         planning.AgentAllowanceStatusAvailable,
				DailyLimit:     5,
				Used:           3,
				Remaining:      2,
				AccountingDate: "2026-12-20",
				ResetAt:        resetAt,
			},
		})
		req := httptest.NewRequest(http.MethodGet, "/planning-sessions/22222222-2222-2222-2222-222222222222/agent-allowance", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("got status %d, want 200: %s", rec.Code, rec.Body.String())
		}
		if got := rec.Header().Get("Cache-Control"); got != "no-store" {
			t.Fatalf("got Cache-Control=%q, want no-store", got)
		}
		var body agentAllowanceBody
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if body.Scope != "individual" || body.Status != "available" || body.DailyLimit != 5 || body.Used != 3 || body.Remaining != 2 {
			t.Fatalf("unexpected body: %+v", body)
		}
		if body.AccountingDate != "2026-12-20" || body.ResetAt != "2026-12-21T00:00:00+07:00" {
			t.Fatalf("unexpected dates: %+v", body)
		}
	})

	t.Run("404 planning-session-not-found", func(t *testing.T) {
		router, token := newAllowanceTestRouter(t, "active", "member", stubAgentAllowanceGetter{err: planning.ErrSessionNotFound})
		req := httptest.NewRequest(http.MethodGet, "/planning-sessions/22222222-2222-2222-2222-222222222222/agent-allowance", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusNotFound {
			t.Fatalf("got status %d, want 404", rec.Code)
		}
		if got := rec.Header().Get("Cache-Control"); got != "no-store" {
			t.Fatalf("got Cache-Control=%q, want no-store", got)
		}
	})

	t.Run("401 unauthenticated and 403 non-member", func(t *testing.T) {
		router, token := newAllowanceTestRouter(t, "active", "admin", stubAgentAllowanceGetter{})
		req := httptest.NewRequest(http.MethodGet, "/planning-sessions/22222222-2222-2222-2222-222222222222/agent-allowance", nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("unauthenticated got %d, want 401", rec.Code)
		}

		req.Header.Set("Authorization", "Bearer "+token)
		rec = httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("non-member got %d, want 403", rec.Code)
		}
	})

	t.Run("500 internal error hides details", func(t *testing.T) {
		router, token := newAllowanceTestRouter(t, "active", "member", stubAgentAllowanceGetter{err: errors.New("secret db error")})
		req := httptest.NewRequest(http.MethodGet, "/planning-sessions/22222222-2222-2222-2222-222222222222/agent-allowance", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("got status %d, want 500", rec.Code)
		}
	})
}
