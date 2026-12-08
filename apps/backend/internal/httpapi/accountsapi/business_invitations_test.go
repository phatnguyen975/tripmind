package accountsapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
)

type businessAuthStoreStub struct {
	authority accounts.Authority
}

func (s businessAuthStoreStub) FindCurrentAuthority(_ context.Context, _ string) (accounts.Authority, error) {
	return s.authority, nil
}

type stubProvisioner struct {
	fn func(ctx context.Context, adminID uuid.UUID, rawDisplayName string, rawEmail string) (accounts.BusinessInvitationSummary, error)
}

func (s stubProvisioner) Provision(ctx context.Context, adminID uuid.UUID, rawDisplayName string, rawEmail string) (accounts.BusinessInvitationSummary, error) {
	return s.fn(ctx, adminID, rawDisplayName, rawEmail)
}

type stubLister struct {
	fn func(ctx context.Context, input accounts.ListBusinessInvitationsInput) (accounts.ListBusinessInvitationsResult, error)
}

func (s stubLister) List(ctx context.Context, input accounts.ListBusinessInvitationsInput) (accounts.ListBusinessInvitationsResult, error) {
	return s.fn(ctx, input)
}

type stubReissuer struct {
	fn func(ctx context.Context, adminID uuid.UUID, accountID uuid.UUID) (accounts.BusinessInvitationSummary, error)
}

func (s stubReissuer) Reissue(ctx context.Context, adminID uuid.UUID, accountID uuid.UUID) (accounts.BusinessInvitationSummary, error) {
	return s.fn(ctx, adminID, accountID)
}

type stubRevoker struct {
	fn func(ctx context.Context, accountID uuid.UUID) (accounts.BusinessInvitationSummary, error)
}

func (s stubRevoker) Revoke(ctx context.Context, accountID uuid.UUID) (accounts.BusinessInvitationSummary, error) {
	return s.fn(ctx, accountID)
}

func TestBusinessInvitationsHTTP(t *testing.T) {
	adminID := uuid.New()
	now := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)

	newRouter := func(authority accounts.Authority, prov BusinessInvitationProvisionerService, lister BusinessInvitationListerService) (http.Handler, accounts.AccessTokens) {
		gin.SetMode(gin.TestMode)
		tokens := accounts.NewAccessTokens([]byte("01234567890123456789012345678901"))
		auth := accounts.Authorization{
			Tokens: tokens,
			Store: businessAuthStoreStub{
				authority: authority,
			},
		}
		r := httpapi.NewRouter("https://tripmind.example")
		RegisterRoutes(r, "https://tripmind.example", Services{
			Authorization:       auth,
			BusinessProvisioner: prov,
			BusinessInvitations: lister,
			BusinessReissuer:    stubReissuer{},
			BusinessRevoker:     stubRevoker{},
		})
		return r, tokens
	}

	t.Run("denies signed-out and non-admin callers", func(t *testing.T) {
		r, _ := newRouter(accounts.Authority{AccountID: adminID.String(), Role: accounts.RoleAdmin, Status: accounts.StatusActive, AuthVersion: 1}, stubProvisioner{}, stubLister{})
		req := httptest.NewRequest(http.MethodGet, "/admin/business-invitations", nil)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %d", rec.Code)
		}

		rMember, tokens := newRouter(accounts.Authority{AccountID: adminID.String(), Role: accounts.RoleMember, Status: accounts.StatusActive, AuthVersion: 1}, stubProvisioner{}, stubLister{})
		tok := memberInterestsToken(t, tokens, adminID.String(), 1)
		reqMember := httptest.NewRequest(http.MethodPost, "/admin/business-invitations", bytes.NewBufferString(`{"displayName":"A","email":"a@b.com"}`))
		reqMember.Header.Set("Authorization", "Bearer "+tok)
		reqMember.Header.Set("Content-Type", "application/json")
		recMember := httptest.NewRecorder()
		rMember.ServeHTTP(recMember, reqMember)
		if recMember.Code != http.StatusForbidden {
			t.Fatalf("expected 403, got %d", recMember.Code)
		}
	})

	t.Run("creates business invitation with no-store header", func(t *testing.T) {
		prov := stubProvisioner{
			fn: func(_ context.Context, gotAdmin uuid.UUID, name string, email string) (accounts.BusinessInvitationSummary, error) {
				if gotAdmin != adminID {
					t.Fatalf("unexpected adminID: %s", gotAdmin)
				}
				return accounts.BusinessInvitationSummary{
					AccountID:     uuid.New(),
					DisplayName:   name,
					Email:         email,
					AccountStatus: accounts.StatusPendingActivation,
					CreatedAt:     now,
					LatestInvitation: accounts.BusinessInvitationDetail{
						ID:              uuid.New(),
						Status:          accounts.InvitationStatusOpen,
						IssuedAt:        now,
						ExpiresAt:       now.Add(72 * time.Hour),
						DeliveryState:   accounts.DeliveryStateSent,
						IssuedByAdminID: adminID,
					},
				}, nil
			},
		}
		r, tokens := newRouter(accounts.Authority{AccountID: adminID.String(), Role: accounts.RoleAdmin, Status: accounts.StatusActive, AuthVersion: 1}, prov, stubLister{})
		tok := memberInterestsToken(t, tokens, adminID.String(), 1)
		req := httptest.NewRequest(http.MethodPost, "/admin/business-invitations", bytes.NewBufferString(`{"displayName":"Saigon Craft Coffee","email":"hello@saigoncraft.example"}`))
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
		}
		if rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("expected Cache-Control: no-store, got %q", rec.Header().Get("Cache-Control"))
		}
	})

	t.Run("rejects unknown query parameter with 400", func(t *testing.T) {
		r, tokens := newRouter(accounts.Authority{AccountID: adminID.String(), Role: accounts.RoleAdmin, Status: accounts.StatusActive, AuthVersion: 1}, stubProvisioner{}, stubLister{})
		tok := memberInterestsToken(t, tokens, adminID.String(), 1)
		req := httptest.NewRequest(http.MethodGet, "/admin/business-invitations?unknown=1", nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d", rec.Code)
		}
		var body map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		if body["type"] != "urn:tripmind:problem:invalid-business-invitation-query" {
			t.Fatalf("unexpected problem type: %v", body["type"])
		}
	})
}

func TestBusinessInvitationsReissueAndRevokeHTTP(t *testing.T) {
	adminID := uuid.New()
	accountID := uuid.New()
	now := time.Date(2026, 12, 8, 9, 5, 0, 0, time.UTC)

	newReissueRevokeRouter := func(authority accounts.Authority, reissuer BusinessInvitationReissuerService, revoker BusinessInvitationRevokerService) (*gin.Engine, accounts.AccessTokens) {
		gin.SetMode(gin.TestMode)
		r := gin.New()
		tokens := accounts.NewAccessTokens(make([]byte, 32))
		auth := accounts.Authorization{Tokens: tokens, Store: businessAuthStoreStub{authority: authority}}
		registerBusinessInvitations(r, auth, stubProvisioner{}, stubLister{}, reissuer, revoker)
		return r, tokens
	}

	t.Run("reissue returns 200 with Cache-Control no-store", func(t *testing.T) {
		reissuer := stubReissuer{
			fn: func(_ context.Context, gotAdmin, gotAccount uuid.UUID) (accounts.BusinessInvitationSummary, error) {
				if gotAdmin != adminID || gotAccount != accountID {
					t.Fatalf("unexpected IDs: admin=%s account=%s", gotAdmin, gotAccount)
				}
				return accounts.BusinessInvitationSummary{
					AccountID:     accountID,
					DisplayName:   "Saigon Craft Coffee",
					Email:         "hello@saigoncraft.example",
					AccountStatus: accounts.StatusPendingActivation,
					CreatedAt:     now.Add(-5 * time.Minute),
					LatestInvitation: accounts.BusinessInvitationDetail{
						ID:              uuid.New(),
						Status:          accounts.InvitationStatusOpen,
						IssuedAt:        now,
						ExpiresAt:       now.Add(72 * time.Hour),
						DeliveryState:   accounts.DeliveryStateSent,
						IssuedByAdminID: adminID,
					},
				}, nil
			},
		}
		r, tokens := newReissueRevokeRouter(accounts.Authority{AccountID: adminID.String(), Role: accounts.RoleAdmin, Status: accounts.StatusActive, AuthVersion: 1}, reissuer, stubRevoker{})
		tok := memberInterestsToken(t, tokens, adminID.String(), 1)
		req := httptest.NewRequest(http.MethodPost, "/admin/business-invitations/"+accountID.String()+"/reissue", nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("expected 200 with no-store, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("reissue maps 429 with Retry-After and retryAvailableAt", func(t *testing.T) {
		retryAt := now.Add(45 * time.Second)
		reissuer := stubReissuer{
			fn: func(_ context.Context, _, _ uuid.UUID) (accounts.BusinessInvitationSummary, error) {
				return accounts.BusinessInvitationSummary{}, &accounts.BusinessInvitationRateLimitError{
					RetryAfterSeconds: 45,
					RetryAvailableAt:  retryAt,
				}
			},
		}
		r, tokens := newReissueRevokeRouter(accounts.Authority{AccountID: adminID.String(), Role: accounts.RoleAdmin, Status: accounts.StatusActive, AuthVersion: 1}, reissuer, stubRevoker{})
		tok := memberInterestsToken(t, tokens, adminID.String(), 1)
		req := httptest.NewRequest(http.MethodPost, "/admin/business-invitations/"+accountID.String()+"/reissue", nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusTooManyRequests {
			t.Fatalf("expected 429, got %d", rec.Code)
		}
		if rec.Header().Get("Retry-After") != "45" || rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("unexpected headers: Retry-After=%q Cache-Control=%q", rec.Header().Get("Retry-After"), rec.Header().Get("Cache-Control"))
		}
		var body map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		if body["type"] != "urn:tripmind:problem:reissue-rate-limited" || body["retryAvailableAt"] != retryAt.Format(time.RFC3339) {
			t.Fatalf("unexpected 429 body: %+v", body)
		}
	})

	t.Run("revoke maps 200, 404, and 409", func(t *testing.T) {
		revoker := stubRevoker{
			fn: func(_ context.Context, _ uuid.UUID) (accounts.BusinessInvitationSummary, error) {
				return accounts.BusinessInvitationSummary{}, accounts.ErrBusinessInvitationNotOpen
			},
		}
		r, tokens := newReissueRevokeRouter(accounts.Authority{AccountID: adminID.String(), Role: accounts.RoleAdmin, Status: accounts.StatusActive, AuthVersion: 1}, stubReissuer{}, revoker)
		tok := memberInterestsToken(t, tokens, adminID.String(), 1)

		req := httptest.NewRequest(http.MethodPost, "/admin/business-invitations/"+accountID.String()+"/revocation", nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusConflict {
			t.Fatalf("expected 409, got %d", rec.Code)
		}

		reqBadUUID := httptest.NewRequest(http.MethodPost, "/admin/business-invitations/not-a-uuid/revocation", nil)
		reqBadUUID.Header.Set("Authorization", "Bearer "+tok)
		recBadUUID := httptest.NewRecorder()
		r.ServeHTTP(recBadUUID, reqBadUUID)
		if recBadUUID.Code != http.StatusNotFound {
			t.Fatalf("expected 404 for invalid uuid, got %d", recBadUUID.Code)
		}
	})
}
