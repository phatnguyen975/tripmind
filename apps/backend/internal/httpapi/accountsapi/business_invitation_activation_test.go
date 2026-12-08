package accountsapi

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
)

type previewServiceStub struct {
	fn func(ctx context.Context, rawToken string) (accounts.BusinessInvitationPreview, error)
}

func (s previewServiceStub) Preview(ctx context.Context, rawToken string) (accounts.BusinessInvitationPreview, error) {
	return s.fn(ctx, rawToken)
}

type activatorServiceStub struct {
	fn func(ctx context.Context, input accounts.ActivateBusinessAccountInput) (accounts.Session, error)
}

func (s activatorServiceStub) Activate(ctx context.Context, input accounts.ActivateBusinessAccountInput) (accounts.Session, error) {
	return s.fn(ctx, input)
}

func TestBusinessInvitationPreviewHTTP(t *testing.T) {
	t.Parallel()

	expires := time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC)
	cases := []struct {
		name       string
		body       string
		err        error
		wantStatus int
	}{
		{name: "200 ok", body: `{"token":"live-token"}`, wantStatus: http.StatusOK},
		{name: "422 expired", body: `{"token":"expired-token"}`, err: accounts.ErrBusinessInvitationExpired, wantStatus: http.StatusUnprocessableEntity},
		{name: "422 unusable", body: `{"token":"bad-token"}`, err: accounts.ErrBusinessInvitationUnusable, wantStatus: http.StatusUnprocessableEntity},
		{name: "400 invalid json", body: `{`, wantStatus: http.StatusBadRequest},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			router := httpapi.NewRouter("https://app.example.test")
			registerBusinessInvitationActivation(router, "https://app.example.test", previewServiceStub{
				fn: func(_ context.Context, _ string) (accounts.BusinessInvitationPreview, error) {
					if tc.err != nil {
						return accounts.BusinessInvitationPreview{}, tc.err
					}
					return accounts.BusinessInvitationPreview{
						DisplayName: "Saigon Craft Coffee",
						Email:       "hello@saigoncraft.example",
						ExpiresAt:   expires,
					}, nil
				},
			}, nil)

			req := httptest.NewRequest(http.MethodPost, businessInvitationPreviewPath, bytes.NewBufferString(tc.body))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			if rec.Code != tc.wantStatus {
				t.Fatalf("got status %d, want %d: %s", rec.Code, tc.wantStatus, rec.Body.String())
			}
			if rec.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("expected Cache-Control: no-store, got %q", rec.Header().Get("Cache-Control"))
			}
		})
	}
}

func TestBusinessAccountActivationHTTP(t *testing.T) {
	t.Parallel()

	router := httpapi.NewRouter("https://app.example.test")
	registerBusinessInvitationActivation(router, "https://app.example.test", nil, activatorServiceStub{
		fn: func(_ context.Context, _ accounts.ActivateBusinessAccountInput) (accounts.Session, error) {
			return accounts.Session{
				AccessToken: "access-token",
				Account: accounts.SessionAccount{
					ID:          "7f3c8e91-4b2a-4d1c-9e52-8a6b3d4c5e10",
					Role:        accounts.RoleBusiness,
					DisplayName: "Saigon Craft Coffee",
					Email:       "hello@saigoncraft.example",
				},
				RefreshToken:     "refresh-token",
				RefreshExpiresAt: time.Now().Add(24 * time.Hour),
			}, nil
		},
	})

	// 403 untrusted origin
	reqNoOrigin := httptest.NewRequest(http.MethodPost, businessInvitationActivationPath, nil)
	recNoOrigin := httptest.NewRecorder()
	router.ServeHTTP(recNoOrigin, reqNoOrigin)
	if recNoOrigin.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for missing origin, got %d", recNoOrigin.Code)
	}

	// 200 multipart activation
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("token", "live-token")
	_ = mw.WriteField("password", "Craft#2026!")
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost, businessInvitationActivationPath, &buf)
	req.Header.Set("Origin", "https://app.example.test")
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("expected Cache-Control: no-store")
	}
	if rec.Header().Get("Set-Cookie") == "" {
		t.Fatalf("expected Set-Cookie header")
	}
	var payload map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if payload["accessToken"] != "access-token" {
		t.Fatalf("unexpected accessToken: %v", payload["accessToken"])
	}
}
