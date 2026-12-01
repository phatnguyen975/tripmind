package httpapi

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
)

type authorityFixture struct{ current accounts.Authority }

func (f *authorityFixture) FindCurrentAuthority(context.Context, string) (accounts.Authority, error) {
	return f.current, nil
}

func TestProtectedRouteUsesCurrentAuthority(t *testing.T) {
	tokens := accounts.NewAccessTokens(bytes.Repeat([]byte{0x42}, 32))
	fixture := &authorityFixture{}
	router := NewRouter("")
	router.GET("/resource/:owner", RequireAuthority(accounts.Authorization{Tokens: tokens, Store: fixture},
		func(c *gin.Context, authority accounts.Authority) bool {
			return authority.AccountID == c.Param("owner") && authority.Role == "member"
		}), func(c *gin.Context) { c.Status(http.StatusNoContent) })

	for _, tt := range []struct {
		name, role, state, owner string
		version                  int64
		age                      time.Duration
		want                     int
	}{
		{"active owner", "member", "active", "account", 1, 0, 204},
		{"other owner", "member", "active", "another", 1, 0, 403},
		{"current role differs", "business", "active", "account", 1, 0, 403},
		{"pending", "member", "pending_activation", "account", 1, 0, 403},
		{"suspended", "member", "suspended", "account", 1, 0, 403},
		{"new generation", "member", "active", "account", 2, 0, 401},
		{"expired", "member", "active", "account", 1, 11 * time.Minute, 401},
	} {
		t.Run(tt.name, func(t *testing.T) {
			fixture.current = accounts.Authority{AccountID: "account", Role: tt.role, Status: tt.state, AuthVersion: tt.version}
			raw, err := tokens.Issue("account", 1, time.Now().Add(-tt.age))
			if err != nil {
				t.Fatal(err)
			}
			request := httptest.NewRequest(http.MethodGet, "/resource/"+tt.owner, nil)
			request.Header.Set("Authorization", "Bearer "+raw)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != tt.want || response.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("unexpected status or caching policy: %d", response.Code)
			}
		})
	}
}
