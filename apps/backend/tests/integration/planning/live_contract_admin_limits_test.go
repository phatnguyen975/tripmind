//go:build integration && livecontract

package planningintegration

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi/planningapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
	"github.com/phatnguyen975/tripmind/backend/tests/internal/contractschema"
)

func TestLiveContractsAdminAgentUsageLimits(t *testing.T) {
	srv := newConfiguredServer(t, serverConfig{published: true, agentMode: false})
	s := srv.store
	s.exec(`UPDATE accounts SET role = 'admin', display_name = 'TripMind Admin' WHERE id = $1`, minhID)
	router := gin.New()
	planningapi.RegisterRoutes(router, planningapi.Services{
		Authorization: accounts.Authorization{
			Tokens: srv.tokens,
			Store:  postgres.AccountSessions{Pool: s.pool},
		},
		AgentUsageLimits: planning.AgentUsageLimitsService{
			Store: postgres.PlanningAgentUsageLimits{Pool: s.pool},
			Now:   time.Now,
		},
	})

	contracts := contractschema.New(t)
	now := time.Now()
	adminTok, err := srv.tokens.Issue(minhID, 1, now)
	if err != nil {
		t.Fatal(err)
	}
	memberTok, err := srv.tokens.Issue(linhID, 1, now)
	if err != nil {
		t.Fatal(err)
	}

	doReq := func(method, path, token, ct, body string) *httptest.ResponseRecorder {
		var bodyReader *bytes.Reader
		if body != "" {
			bodyReader = bytes.NewReader([]byte(body))
		} else {
			bodyReader = bytes.NewReader(nil)
		}
		req := httptest.NewRequest(method, path, bodyReader)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		if ct != "" {
			req.Header.Set("Content-Type", ct)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	assertConforms := func(pathItem, method, path string, rec *httptest.ResponseRecorder, wantStatus int) {
		t.Helper()
		if rec.Code != wantStatus {
			t.Fatalf("%s %s status = %d, want %d: %s", method, path, rec.Code, wantStatus, rec.Body.String())
		}
		if rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s %s Cache-Control = %q, want no-store", method, path, rec.Header().Get("Cache-Control"))
		}
		want := contracts.ResponseOf(t, pathItem, strings.ToLower(method), strconv.Itoa(wantStatus))
		if err := contracts.Validate(t, want, rec.Body.Bytes()); err != nil {
			t.Fatalf("%s %s schema validation failed: %v (body=%s)", method, path, err, rec.Body.String())
		}
	}

	const (
		limitsItem  = "paths/planning/admin-agent-usage-limits.yaml"
		limitItem   = "paths/planning/admin-agent-usage-limit.yaml"
		changesItem = "paths/planning/admin-agent-usage-limit-changes.yaml"
	)

	// GET /admin/agent-usage-limits: 401, 403, 200
	assertConforms(limitsItem, http.MethodGet, "/admin/agent-usage-limits", doReq(http.MethodGet, "/admin/agent-usage-limits", "", "", ""), http.StatusUnauthorized)
	assertConforms(limitsItem, http.MethodGet, "/admin/agent-usage-limits", doReq(http.MethodGet, "/admin/agent-usage-limits", memberTok, "", ""), http.StatusForbidden)
	assertConforms(limitsItem, http.MethodGet, "/admin/agent-usage-limits", doReq(http.MethodGet, "/admin/agent-usage-limits", adminTok, "", ""), http.StatusOK)

	// PUT /admin/agent-usage-limits/{scope}: 200, unchanged 200, 409, 404, 415, 400, 422
	assertConforms(limitItem, http.MethodPut, "/admin/agent-usage-limits/individual", doReq(http.MethodPut, "/admin/agent-usage-limits/individual", adminTok, "application/json", `{"dailyLimit":8,"revision":1}`), http.StatusOK)
	assertConforms(limitItem, http.MethodPut, "/admin/agent-usage-limits/individual", doReq(http.MethodPut, "/admin/agent-usage-limits/individual", adminTok, "application/json", `{"dailyLimit":8,"revision":2}`), http.StatusOK)
	assertConforms(limitItem, http.MethodPut, "/admin/agent-usage-limits/individual", doReq(http.MethodPut, "/admin/agent-usage-limits/individual", adminTok, "application/json", `{"dailyLimit":9,"revision":1}`), http.StatusConflict)
	assertConforms(limitItem, http.MethodPut, "/admin/agent-usage-limits/weekly", doReq(http.MethodPut, "/admin/agent-usage-limits/weekly", adminTok, "application/json", `{"dailyLimit":5,"revision":1}`), http.StatusNotFound)
	assertConforms(limitItem, http.MethodPut, "/admin/agent-usage-limits/individual", doReq(http.MethodPut, "/admin/agent-usage-limits/individual", adminTok, "text/plain", `{"dailyLimit":5,"revision":2}`), http.StatusUnsupportedMediaType)
	assertConforms(limitItem, http.MethodPut, "/admin/agent-usage-limits/individual", doReq(http.MethodPut, "/admin/agent-usage-limits/individual", adminTok, "application/json", `{`), http.StatusBadRequest)
	assertConforms(limitItem, http.MethodPut, "/admin/agent-usage-limits/individual", doReq(http.MethodPut, "/admin/agent-usage-limits/individual", adminTok, "application/json", `{"dailyLimit":101,"revision":2}`), http.StatusUnprocessableEntity)

	// GET /admin/agent-usage-limit-changes: 401, 403, 400, 200
	assertConforms(changesItem, http.MethodGet, "/admin/agent-usage-limit-changes", doReq(http.MethodGet, "/admin/agent-usage-limit-changes", "", "", ""), http.StatusUnauthorized)
	assertConforms(changesItem, http.MethodGet, "/admin/agent-usage-limit-changes", doReq(http.MethodGet, "/admin/agent-usage-limit-changes", memberTok, "", ""), http.StatusForbidden)
	assertConforms(changesItem, http.MethodGet, "/admin/agent-usage-limit-changes?scope=weekly", doReq(http.MethodGet, "/admin/agent-usage-limit-changes?scope=weekly", adminTok, "", ""), http.StatusBadRequest)
	assertConforms(changesItem, http.MethodGet, "/admin/agent-usage-limit-changes?scope=individual&limit=10", doReq(http.MethodGet, "/admin/agent-usage-limit-changes?scope=individual&limit=10", adminTok, "", ""), http.StatusOK)
}
