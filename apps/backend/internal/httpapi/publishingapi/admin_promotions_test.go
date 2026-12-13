package publishingapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/publishing"
)

type fakeAdminPromotionLister struct {
	fn func(ctx context.Context, actor publishing.Actor, q publishing.AdminPromotionListQuery) (publishing.AdminPromotionListPage, error)
}

func (f fakeAdminPromotionLister) List(ctx context.Context, actor publishing.Actor, q publishing.AdminPromotionListQuery) (publishing.AdminPromotionListPage, error) {
	return f.fn(ctx, actor, q)
}

type fakeAdminPromotionReader struct {
	fn func(ctx context.Context, actor publishing.Actor, postID string) (publishing.AdminPromotionDetail, error)
}

func (f fakeAdminPromotionReader) Get(ctx context.Context, actor publishing.Actor, postID string) (publishing.AdminPromotionDetail, error) {
	return f.fn(ctx, actor, postID)
}

func newAdminTestRouter(t *testing.T, session accounts.Authority, services Services) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	services.Authorization = accounts.Authorization{
		Tokens: accounts.NewAccessTokens([]byte("test-signing-key-for-unit-tests!")),
		Store:  stubSessionStore{session: session},
	}
	RegisterRoutes(r, services)
	return r
}

type stubSessionStore struct {
	session accounts.Authority
}

func (s stubSessionStore) FindCurrentAuthority(_ context.Context, _ string) (accounts.Authority, error) {
	return s.session, nil
}

func TestAdminPromotionsHTTP(t *testing.T) {
	now := time.Now().UTC()
	tokens := accounts.NewAccessTokens([]byte("test-signing-key-for-unit-tests!"))
	adminToken, err := tokens.Issue("00000000-0000-0000-0000-000000000001", 1, now)
	if err != nil {
		t.Fatalf("issue token: %v", err)
	}

	adminSession := accounts.Authority{AccountID: "00000000-0000-0000-0000-000000000001", Role: "admin", Status: "active", AuthVersion: 1}
	memberSession := accounts.Authority{AccountID: "00000000-0000-0000-0000-000000000002", Role: "member", Status: "active", AuthVersion: 1}

	t.Run("GET /admin/promotions enforces active admin and Cache-Control: no-store", func(t *testing.T) {
		router := newAdminTestRouter(t, memberSession, Services{
			ListAdminPromotions: fakeAdminPromotionLister{fn: func(context.Context, publishing.Actor, publishing.AdminPromotionListQuery) (publishing.AdminPromotionListPage, error) {
				return publishing.AdminPromotionListPage{}, nil
			}},
		})
		req := httptest.NewRequest(http.MethodGet, "/admin/promotions", nil)
		req.Header.Set("Authorization", "Bearer "+adminToken)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403 for member, got %d", rec.Code)
		}
		if rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("expected Cache-Control: no-store, got %q", rec.Header().Get("Cache-Control"))
		}
	})

	t.Run("GET /admin/promotions returns items and nextCursor", func(t *testing.T) {
		router := newAdminTestRouter(t, adminSession, Services{
			ListAdminPromotions: fakeAdminPromotionLister{fn: func(_ context.Context, _ publishing.Actor, q publishing.AdminPromotionListQuery) (publishing.AdminPromotionListPage, error) {
				return publishing.AdminPromotionListPage{
					Items: []publishing.AdminPromotionSummary{
						{
							PostID:      "3a9e8c12-4b5d-4f6a-9c7e-1d2e3f4a5b6c",
							Revision:    1,
							State:       publishing.StatePendingReview,
							Author:      publishing.PromotionAuthor{AccountID: "7f3c8e91-4b2a-4d1c-9e52-8a6b3d4c5e10", DisplayName: "Saigon Bites", Status: "active"},
							Content:     json.RawMessage(`{"type":"doc","content":[]}`),
							Images:      []publishing.PromotionImage{},
							CreatedAt:   now,
							SubmittedAt: now,
						},
					},
				}, nil
			}},
		})
		req := httptest.NewRequest(http.MethodGet, "/admin/promotions", nil)
		req.Header.Set("Authorization", "Bearer "+adminToken)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		if rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("expected Cache-Control: no-store")
		}
	})

	t.Run("GET /admin/promotions/:postId returns 404 when not found", func(t *testing.T) {
		router := newAdminTestRouter(t, adminSession, Services{
			GetAdminPromotion: fakeAdminPromotionReader{fn: func(context.Context, publishing.Actor, string) (publishing.AdminPromotionDetail, error) {
				return publishing.AdminPromotionDetail{}, publishing.ErrPostNotFound
			}},
		})
		req := httptest.NewRequest(http.MethodGet, "/admin/promotions/3a9e8c12-4b5d-4f6a-9c7e-1d2e3f4a5b6c", nil)
		req.Header.Set("Authorization", "Bearer "+adminToken)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("expected 404, got %d", rec.Code)
		}
	})
}

type fakeAdminPromotionApprover struct {
	fn func(ctx context.Context, actor publishing.Actor, req publishing.AdminDecisionRequest) (publishing.AdminPromotionDetail, error)
}

func (f fakeAdminPromotionApprover) Approve(ctx context.Context, actor publishing.Actor, req publishing.AdminDecisionRequest) (publishing.AdminPromotionDetail, error) {
	return f.fn(ctx, actor, req)
}

func jsonBody(t *testing.T, v any) *bytes.Reader {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return bytes.NewReader(b)
}

func TestAdminPromotionApproveHTTP(t *testing.T) {
	now := time.Now().UTC()
	tokens := accounts.NewAccessTokens([]byte("test-signing-key-for-unit-tests!"))
	adminToken, err := tokens.Issue("00000000-0000-0000-0000-000000000001", 1, now)
	if err != nil {
		t.Fatalf("issue token: %v", err)
	}
	adminSession := accounts.Authority{AccountID: "00000000-0000-0000-0000-000000000001", Role: "admin", Status: "active", AuthVersion: 1}

	t.Run("returns 409 promotion-owner-suspended", func(t *testing.T) {
		router := newAdminTestRouter(t, adminSession, Services{
			ApproveAdminPromotion: fakeAdminPromotionApprover{fn: func(context.Context, publishing.Actor, publishing.AdminDecisionRequest) (publishing.AdminPromotionDetail, error) {
				return publishing.AdminPromotionDetail{}, publishing.ErrPromotionOwnerSuspended
			}},
		})
		req := httptest.NewRequest(http.MethodPost, "/admin/promotions/3a9e8c12-4b5d-4f6a-9c7e-1d2e3f4a5b6c/approval", nil)
		req = httptest.NewRequest(http.MethodPost, "/admin/promotions/3a9e8c12-4b5d-4f6a-9c7e-1d2e3f4a5b6c/approval",
			jsonBody(t, map[string]any{"revision": 1}))
		req.Header.Set("Authorization", "Bearer "+adminToken)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusConflict {
			t.Fatalf("expected 409, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("returns 409 post-revision-stale with currentPromotion", func(t *testing.T) {
		router := newAdminTestRouter(t, adminSession, Services{
			ApproveAdminPromotion: fakeAdminPromotionApprover{fn: func(context.Context, publishing.Actor, publishing.AdminDecisionRequest) (publishing.AdminPromotionDetail, error) {
				return publishing.AdminPromotionDetail{}, &publishing.AdminPromotionStaleError{
					Current: publishing.AdminPromotionDetail{
						PostID:      "3a9e8c12-4b5d-4f6a-9c7e-1d2e3f4a5b6c",
						Revision:    2,
						State:       publishing.StatePendingReview,
						CreatedAt:   now,
						SubmittedAt: now,
					},
				}
			}},
		})
		req := httptest.NewRequest(http.MethodPost, "/admin/promotions/3a9e8c12-4b5d-4f6a-9c7e-1d2e3f4a5b6c/approval",
			jsonBody(t, map[string]any{"revision": 1}))
		req.Header.Set("Authorization", "Bearer "+adminToken)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusConflict {
			t.Fatalf("expected 409, got %d", rec.Code)
		}
		var body map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if body["currentPromotion"] == nil {
			t.Fatalf("expected currentPromotion in 409 body")
		}
	})
}

type fakeAdminPromotionRejecter struct {
	fn func(ctx context.Context, actor publishing.Actor, req publishing.AdminDecisionRequest) (publishing.AdminPromotionDetail, error)
}

func (f fakeAdminPromotionRejecter) Reject(ctx context.Context, actor publishing.Actor, req publishing.AdminDecisionRequest) (publishing.AdminPromotionDetail, error) {
	return f.fn(ctx, actor, req)
}

type fakeAdminPromotionRemover struct {
	fn func(ctx context.Context, actor publishing.Actor, req publishing.AdminDecisionRequest) (publishing.AdminPromotionDetail, error)
}

func (f fakeAdminPromotionRemover) Remove(ctx context.Context, actor publishing.Actor, req publishing.AdminDecisionRequest) (publishing.AdminPromotionDetail, error) {
	return f.fn(ctx, actor, req)
}

func TestAdminPromotionRejectRemoveHTTP(t *testing.T) {
	now := time.Now().UTC()
	tokens := accounts.NewAccessTokens([]byte("test-signing-key-for-unit-tests!"))
	adminToken, err := tokens.Issue("00000000-0000-0000-0000-000000000001", 1, now)
	if err != nil {
		t.Fatalf("issue token: %v", err)
	}
	adminSession := accounts.Authority{AccountID: "00000000-0000-0000-0000-000000000001", Role: "admin", Status: "active", AuthVersion: 1}

	t.Run("rejection returns 422 when reason is missing", func(t *testing.T) {
		router := newAdminTestRouter(t, adminSession, Services{
			RejectAdminPromotion: fakeAdminPromotionRejecter{fn: func(context.Context, publishing.Actor, publishing.AdminDecisionRequest) (publishing.AdminPromotionDetail, error) {
				return publishing.AdminPromotionDetail{}, nil
			}},
		})
		req := httptest.NewRequest(http.MethodPost, "/admin/promotions/3a9e8c12-4b5d-4f6a-9c7e-1d2e3f4a5b6c/rejection",
			jsonBody(t, map[string]any{"revision": 1}))
		req.Header.Set("Authorization", "Bearer "+adminToken)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("expected 422, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("removal returns 200 with Cache-Control: no-store", func(t *testing.T) {
		router := newAdminTestRouter(t, adminSession, Services{
			RemoveAdminPromotion: fakeAdminPromotionRemover{fn: func(context.Context, publishing.Actor, publishing.AdminDecisionRequest) (publishing.AdminPromotionDetail, error) {
				return publishing.AdminPromotionDetail{
					PostID:      "3a9e8c12-4b5d-4f6a-9c7e-1d2e3f4a5b6c",
					Revision:    1,
					State:       publishing.StateRemoved,
					CreatedAt:   now,
					SubmittedAt: now,
				}, nil
			}},
		})
		req := httptest.NewRequest(http.MethodPost, "/admin/promotions/3a9e8c12-4b5d-4f6a-9c7e-1d2e3f4a5b6c/removal",
			jsonBody(t, map[string]any{"revision": 1, "reason": "Offer expired"}))
		req.Header.Set("Authorization", "Bearer "+adminToken)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		if rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("expected Cache-Control: no-store")
		}
	})
}
