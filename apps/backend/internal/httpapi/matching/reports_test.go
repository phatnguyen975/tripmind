package matchingapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	matchingapi "github.com/phatnguyen975/tripmind/backend/internal/httpapi/matching"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/matching"
)

type stubReportService struct {
	ensureFn func(context.Context, matching.Actor) error
	submitFn func(context.Context, matching.Actor, matching.SubmitReportInput) (matching.SubmitReportResult, error)
}

func (s stubReportService) EnsureConsent(ctx context.Context, actor matching.Actor) error {
	if s.ensureFn == nil {
		return nil
	}
	return s.ensureFn(ctx, actor)
}

func (s stubReportService) Submit(ctx context.Context, actor matching.Actor, input matching.SubmitReportInput) (matching.SubmitReportResult, error) {
	return s.submitFn(ctx, actor, input)
}

func TestSubmitReportEndpoint(t *testing.T) {
	memberID := "00000000-0000-0000-0000-0000000000a1"
	minhID := "00000000-0000-0000-0000-0000000000a2"
	key := "report-idempotency-key-1"
	now := time.Date(2026, 12, 19, 2, 20, 0, 0, time.UTC)

	router, tokens := newTestRouter(t, matchingapi.Services{
		Authorization: accounts.Authorization{
			Store: stubAuthorityStore{accounts: map[string]accounts.Authority{
				memberID: {AccountID: memberID, Role: "member", Status: "active", AuthVersion: 1},
			}},
		},
		Reports: stubReportService{
			submitFn: func(_ context.Context, _ matching.Actor, input matching.SubmitReportInput) (matching.SubmitReportResult, error) {
				return matching.SubmitReportResult{
					Report: matching.MemberReport{
						ReportID:         "00000000-0000-0000-0000-000000000r01",
						ReportedMemberID: input.ReportedMemberID,
						Reason:           input.Reason,
						ReportedAt:       now,
					},
					Created: true,
				}, nil
			},
		},
	})
	token := issueTestToken(t, tokens, memberID)

	t.Run("requires valid Idempotency-Key", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/matching/reports", bytes.NewBufferString(`{"reportedMemberId":"`+minhID+`","reason":"Fake"}`))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", "short")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d; want 400", rec.Code)
		}
		var problem struct {
			Type string `json:"type"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil {
			t.Fatal(err)
		}
		if problem.Type != "urn:tripmind:problem:invalid-idempotency-key" {
			t.Fatalf("problem.Type = %q; want invalid-idempotency-key", problem.Type)
		}
	})

	t.Run("valid submission returns 201 and no-store", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/matching/reports", bytes.NewBufferString(`{"reportedMemberId":"`+minhID+`","reason":"Fake profile"}`))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", key)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("status = %d; want 201", rec.Code)
		}
		if got := rec.Header().Get("Cache-Control"); got != "no-store" {
			t.Fatalf("Cache-Control = %q; want no-store", got)
		}
	})
}
