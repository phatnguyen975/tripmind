package planningapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

type quotaStartStub struct {
	err error
}

func (s quotaStartStub) StartWithResult(context.Context, planning.Actor, planning.AgentStartRequest) (planning.AgentAdmissionResult, error) {
	return planning.AgentAdmissionResult{}, s.err
}

func newQuotaStartRouter(t *testing.T, err error) (*gin.Engine, string) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	tokens := accounts.NewAccessTokens(bytes.Repeat([]byte{0x47}, 32))
	token, tokenErr := tokens.Issue("member-1", 1, time.Now())
	if tokenErr != nil {
		t.Fatal(tokenErr)
	}
	router := httpapi.NewRouter("")
	registerAgentStart(router, accounts.Authorization{Tokens: tokens, Store: authorityStub{member("active", "member")}}, quotaStartStub{err: err}, nil)
	return router, token
}

func TestStartAgentRun429AllowanceProblems(t *testing.T) {
	resetAt := time.Date(2026, 12, 21, 0, 0, 0, 0, time.FixedZone("Asia/Ho_Chi_Minh", 7*3600))

	t.Run("exhausted", func(t *testing.T) {
		router, token := newQuotaStartRouter(t, &planning.DailyAllowanceRejectedError{
			Scope:             planning.AgentUsageScopeIndividual,
			DailyLimit:        5,
			AccountingDate:    "2026-12-20",
			ResetAt:           resetAt,
			RetryAfterSeconds: 42,
		})
		req := httptest.NewRequest(http.MethodPost, "/planning-sessions/11111111-1111-4111-8111-111111111111/agent-runs",
			strings.NewReader(`{"inputRevision":1}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", strings.Repeat("a", 16))
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusTooManyRequests {
			t.Fatalf("status = %d, want 429; body=%s", rec.Code, rec.Body.String())
		}
		if got := rec.Header().Get("Retry-After"); got != "42" {
			t.Fatalf("Retry-After = %q, want 42", got)
		}
		if got := rec.Header().Get("Cache-Control"); got != "no-store" {
			t.Fatalf("Cache-Control = %q, want no-store", got)
		}
		var body map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if body["type"] != "urn:tripmind:problem:agent-daily-allowance-exhausted" {
			t.Fatalf("type = %v, want agent-daily-allowance-exhausted", body["type"])
		}
		if body["scope"] != "individual" || body["dailyLimit"] != float64(5) || body["accountingDate"] != "2026-12-20" || body["resetAt"] != "2026-12-21T00:00:00+07:00" {
			t.Fatalf("unexpected problem fields: %+v", body)
		}
	})

	t.Run("disabled", func(t *testing.T) {
		router, token := newQuotaStartRouter(t, &planning.DailyAllowanceRejectedError{
			Scope:          planning.AgentUsageScopeGroup,
			DailyLimit:     0,
			AccountingDate: "2026-12-20",
			ResetAt:        resetAt,
		})
		req := httptest.NewRequest(http.MethodPost, "/planning-sessions/11111111-1111-4111-8111-111111111111/agent-runs",
			strings.NewReader(`{"inputRevision":1}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", strings.Repeat("b", 16))
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusTooManyRequests {
			t.Fatalf("status = %d, want 429; body=%s", rec.Code, rec.Body.String())
		}
		if got := rec.Header().Get("Retry-After"); got != "" {
			t.Fatalf("Retry-After = %q, want empty", got)
		}
		var body map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if body["type"] != "urn:tripmind:problem:agent-daily-allowance-disabled" {
			t.Fatalf("type = %v, want agent-daily-allowance-disabled", body["type"])
		}
		if body["scope"] != "group" || body["dailyLimit"] != float64(0) {
			t.Fatalf("unexpected problem fields: %+v", body)
		}
	})
}
