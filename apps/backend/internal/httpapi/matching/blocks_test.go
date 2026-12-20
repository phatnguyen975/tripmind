package matchingapi_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	matchingapi "github.com/phatnguyen975/tripmind/backend/internal/httpapi/matching"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/matching"
)

type stubBlockService struct {
	blockFn   func(context.Context, matching.Actor, string) (matching.BlockResult, error)
	unblockFn func(context.Context, matching.Actor, string) error
	listFn    func(context.Context, matching.Actor, matching.ListBlocksQuery) (matching.BlockedMemberPage, error)
}

func (s stubBlockService) Block(ctx context.Context, actor matching.Actor, targetID string) (matching.BlockResult, error) {
	return s.blockFn(ctx, actor, targetID)
}

func (s stubBlockService) Unblock(ctx context.Context, actor matching.Actor, targetID string) error {
	return s.unblockFn(ctx, actor, targetID)
}

func (s stubBlockService) List(ctx context.Context, actor matching.Actor, query matching.ListBlocksQuery) (matching.BlockedMemberPage, error) {
	return s.listFn(ctx, actor, query)
}

func TestBlockEndpoints(t *testing.T) {
	memberID := "00000000-0000-0000-0000-0000000000a1"
	minhID := "00000000-0000-0000-0000-0000000000a2"
	now := time.Date(2026, 12, 19, 2, 15, 0, 0, time.UTC)

	router, tokens := newTestRouter(t, matchingapi.Services{
		Authorization: accounts.Authorization{
			Store: stubAuthorityStore{accounts: map[string]accounts.Authority{
				memberID: {AccountID: memberID, Role: "member", Status: "active", AuthVersion: 1},
			}},
		},
		Blocks: stubBlockService{
			blockFn: func(_ context.Context, _ matching.Actor, targetID string) (matching.BlockResult, error) {
				if targetID == memberID {
					return matching.BlockResult{}, matching.ErrSelfTarget
				}
				return matching.BlockResult{
					Member:  matching.BlockedMember{MemberID: targetID, DisplayName: "Minh", BlockedAt: now},
					Created: true,
				}, nil
			},
			unblockFn: func(context.Context, matching.Actor, string) error {
				return nil
			},
			listFn: func(context.Context, matching.Actor, matching.ListBlocksQuery) (matching.BlockedMemberPage, error) {
				return matching.BlockedMemberPage{
					Items: []matching.BlockedMember{{MemberID: minhID, DisplayName: "Minh", BlockedAt: now}},
				}, nil
			},
		},
	})
	token := issueTestToken(t, tokens, memberID)

	t.Run("PUT /matching/blocks/{memberId} returns 201 and no-store", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPut, "/matching/blocks/"+minhID, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("status = %d; want 201", rec.Code)
		}
		if got := rec.Header().Get("Cache-Control"); got != "no-store" {
			t.Fatalf("Cache-Control = %q; want no-store", got)
		}
	})

	t.Run("PUT /matching/blocks/self returns 422 invalid-input", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPut, "/matching/blocks/"+memberID, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("status = %d; want 422", rec.Code)
		}
	})

	t.Run("DELETE /matching/blocks/{memberId} returns 204 and no-store", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodDelete, "/matching/blocks/"+minhID, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusNoContent {
			t.Fatalf("status = %d; want 204", rec.Code)
		}
		if got := rec.Header().Get("Cache-Control"); got != "no-store" {
			t.Fatalf("Cache-Control = %q; want no-store", got)
		}
	})

	t.Run("GET /matching/blocks rejects unknown query param with 400 invalid-matching-query", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/matching/blocks?foo=bar", nil)
		req.Header.Set("Authorization", "Bearer "+token)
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
		if problem.Type != "urn:tripmind:problem:invalid-matching-query" {
			t.Fatalf("problem.Type = %q; want invalid-matching-query", problem.Type)
		}
	})

	t.Run("GET /matching/blocks refuses an unreadable query pair", func(t *testing.T) {
		for _, query := range []string{"cursor=%zz", "cursor=abc;", "limit=%", "limit=51;x=1", "foo=%zz"} {
			req := httptest.NewRequest(http.MethodGet, "/matching/blocks?"+query, nil)
			req.Header.Set("Authorization", "Bearer "+token)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "urn:tripmind:problem:invalid-matching-query") {
				t.Errorf("%s = %d %s; want 400 invalid-matching-query", query, rec.Code, rec.Body.String())
			}
		}
	})
}
