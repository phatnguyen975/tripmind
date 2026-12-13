package publishingapi

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/publishing"
)

type stubPromotionCreator struct {
	out publishing.CreatePromotionOutcome
	err error
}

func (s stubPromotionCreator) Create(_ context.Context, _ publishing.Actor, _ publishing.CreatePromotionRequest) (publishing.CreatePromotionOutcome, error) {
	return s.out, s.err
}

type stubPromotionLister struct {
	page publishing.PromotionListPage
	err  error
}

func (s stubPromotionLister) List(_ context.Context, _ publishing.Actor, _ publishing.PromotionListQuery) (publishing.PromotionListPage, error) {
	return s.page, s.err
}

type stubPromotionReader struct {
	detail publishing.BusinessPromotionDetail
	err    error
}

func (s stubPromotionReader) Get(_ context.Context, _ publishing.Actor, _ string) (publishing.BusinessPromotionDetail, error) {
	return s.detail, s.err
}

func TestPromotionHTTPHandlers(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tokens := accounts.NewAccessTokens([]byte("01234567890123456789012345678901"))
	bizToken, err := tokens.Issue("11111111-1111-1111-1111-111111111111", 1, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	memToken, err := tokens.Issue("22222222-2222-2222-2222-222222222222", 1, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}

	auth := accounts.Authorization{
		Tokens: tokens,
		Store:  stubAccountStore{role: "business", status: "active"},
	}

	t.Run("POST /promotions returns 201 with Location and Cache-Control: no-store", func(t *testing.T) {
		r := gin.New()
		RegisterRoutes(r, Services{
			Authorization: auth,
			CreatePromotion: stubPromotionCreator{
				out: publishing.CreatePromotionOutcome{
					Created: true,
					Promotion: publishing.BusinessPromotionDetail{
						PostID:            "3a9e8c12-4b5d-4f6a-9c7e-1d2e3f4a5b6c",
						Revision:          1,
						State:             publishing.StatePendingReview,
						Content:           json.RawMessage(`{"type":"doc","content":[]}`),
						Images:            []publishing.PromotionImage{},
						CreatedAt:         time.Now().UTC(),
						SubmittedAt:       time.Now().UTC(),
						ModerationHistory: []publishing.ModerationDecision{},
					},
				},
			},
		})

		var body bytes.Buffer
		w := multipart.NewWriter(&body)
		_ = w.WriteField("content", `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Promo"}]}]}`)
		_ = w.Close()

		req := httptest.NewRequest(http.MethodPost, "/promotions", &body)
		req.Header.Set("Authorization", "Bearer "+bizToken)
		req.Header.Set("Content-Type", w.FormDataContentType())
		req.Header.Set("Idempotency-Key", "promo-key-00000001")

		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("status = %d; want 201 (%s)", rec.Code, rec.Body.String())
		}
		if rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("Cache-Control = %q; want no-store", rec.Header().Get("Cache-Control"))
		}
		if rec.Header().Get("Location") != "/promotions/3a9e8c12-4b5d-4f6a-9c7e-1d2e3f4a5b6c" {
			t.Fatalf("Location = %q", rec.Header().Get("Location"))
		}
	})

	t.Run("denies member on /promotions", func(t *testing.T) {
		r := gin.New()
		RegisterRoutes(r, Services{
			Authorization: accounts.Authorization{
				Tokens: tokens,
				Store:  stubAccountStore{role: "member", status: "active"},
			},
			ListPromotions: stubPromotionLister{},
		})
		req := httptest.NewRequest(http.MethodGet, "/promotions", nil)
		req.Header.Set("Authorization", "Bearer "+memToken)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("status = %d; want 403", rec.Code)
		}
	})

	t.Run("GET /promotions/:postId returns 200 with Cache-Control: no-store", func(t *testing.T) {
		r := gin.New()
		RegisterRoutes(r, Services{
			Authorization: auth,
			GetPromotion: stubPromotionReader{
				detail: publishing.BusinessPromotionDetail{
					PostID:            "3a9e8c12-4b5d-4f6a-9c7e-1d2e3f4a5b6c",
					Revision:          1,
					State:             publishing.StatePendingReview,
					Content:           json.RawMessage(`{"type":"doc","content":[]}`),
					Images:            []publishing.PromotionImage{},
					CreatedAt:         time.Now().UTC(),
					SubmittedAt:       time.Now().UTC(),
					ModerationHistory: []publishing.ModerationDecision{},
				},
			},
		})
		req := httptest.NewRequest(http.MethodGet, "/promotions/3a9e8c12-4b5d-4f6a-9c7e-1d2e3f4a5b6c", nil)
		req.Header.Set("Authorization", "Bearer "+bizToken)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("status = %d, Cache-Control = %q", rec.Code, rec.Header().Get("Cache-Control"))
		}
	})
}

type stubAccountStore struct {
	role   string
	status string
}

func (s stubAccountStore) FindCurrentAuthority(_ context.Context, id string) (accounts.Authority, error) {
	return accounts.Authority{AccountID: id, Role: s.role, Status: s.status, AuthVersion: 1}, nil
}
