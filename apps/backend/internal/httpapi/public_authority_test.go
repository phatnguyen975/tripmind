package httpapi

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
)

// failingAuthorityStore reports a lookup failure that is not a rejection.
type failingAuthorityStore struct{}

func (failingAuthorityStore) FindCurrentAuthority(context.Context, string) (accounts.Authority, error) {
	return accounts.Authority{}, errors.New("connection refused")
}

// publicRig serves GET /public through PublicAuthority and records who the
// handler saw.
type publicRig struct {
	router  *gin.Engine
	tokens  accounts.AccessTokens
	session *accounts.Authority
	ran     bool
}

func newPublicRig(store accounts.AuthorityStore) *publicRig {
	gin.SetMode(gin.TestMode)
	rig := &publicRig{tokens: accounts.NewAccessTokens(bytes.Repeat([]byte{0x42}, 32))}
	rig.router = NewRouter("")
	rig.router.GET("/public", PublicAuthority(accounts.Authorization{Tokens: rig.tokens, Store: store},
		func(c *gin.Context, authority accounts.Authority) { rig.session = &authority }),
		func(c *gin.Context) {
			rig.ran = true
			c.Status(http.StatusNoContent)
		})
	return rig
}

func (r *publicRig) get(authorization string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodGet, "/public", nil)
	if authorization != "" {
		request.Header.Set("Authorization", authorization)
	}
	response := httptest.NewRecorder()
	r.router.ServeHTTP(response, request)
	return response
}

func (r *publicRig) bearer(t *testing.T, version int64, age time.Duration) string {
	t.Helper()
	raw, err := r.tokens.Issue("account", version, time.Now().Add(-age))
	if err != nil {
		t.Fatal(err)
	}
	return "Bearer " + raw
}

// An active account of any role is the session; the request is served.
func TestPublicAuthorityYieldsTheSessionOfAnActiveAccount(t *testing.T) {
	for _, role := range []string{"member", "business", "admin"} {
		t.Run(role, func(t *testing.T) {
			rig := newPublicRig(&authorityFixture{current: accounts.Authority{AccountID: "account", Role: role, Status: "active", AuthVersion: 1}})
			response := rig.get(rig.bearer(t, 1, 0))
			if response.Code != http.StatusNoContent || !rig.ran {
				t.Fatalf("status = %d, handler ran = %v; want 204 from the handler", response.Code, rig.ran)
			}
			if rig.session == nil || rig.session.AccountID != "account" || rig.session.Role != role || rig.session.Status != "active" {
				t.Fatalf("session = %+v, want the %s account", rig.session, role)
			}
			if got := response.Header().Get("Cache-Control"); got != "no-store" {
				t.Fatalf("Cache-Control = %q, want no-store", got)
			}
		})
	}
}

// Everything short of a valid token of an active account is served as signed
// out: no session, no rejection, no authentication challenge.
func TestPublicAuthorityServesEveryOtherTokenAsSignedOut(t *testing.T) {
	active := accounts.Authority{AccountID: "account", Role: "member", Status: "active", AuthVersion: 1}
	for name, test := range map[string]struct {
		state         accounts.Authority
		authorization func(*publicRig, *testing.T) string
	}{
		"no header":     {active, func(*publicRig, *testing.T) string { return "" }},
		"garbage token": {active, func(*publicRig, *testing.T) string { return "Bearer not-a-token" }},
		"wrong scheme":  {active, func(r *publicRig, t *testing.T) string { return "Basic " + r.bearer(t, 1, 0)[len("Bearer "):] }},
		"bare token":    {active, func(r *publicRig, t *testing.T) string { return r.bearer(t, 1, 0)[len("Bearer "):] }},
		"expired token": {active, func(r *publicRig, t *testing.T) string { return r.bearer(t, 1, 11*time.Minute) }},
		"superseded":    {accounts.Authority{AccountID: "account", Role: "member", Status: "active", AuthVersion: 2}, func(r *publicRig, t *testing.T) string { return r.bearer(t, 1, 0) }},
		"pending account": {accounts.Authority{AccountID: "account", Role: "member", Status: "pending_activation", AuthVersion: 1}, func(r *publicRig, t *testing.T) string {
			return r.bearer(t, 1, 0)
		}},
		"suspended account": {accounts.Authority{AccountID: "account", Role: "member", Status: "suspended", AuthVersion: 1}, func(r *publicRig, t *testing.T) string {
			return r.bearer(t, 1, 0)
		}},
	} {
		t.Run(name, func(t *testing.T) {
			rig := newPublicRig(&authorityFixture{current: test.state})
			response := rig.get(test.authorization(rig, t))
			if response.Code != http.StatusNoContent || !rig.ran {
				t.Fatalf("status = %d, handler ran = %v; want the handler to serve the request", response.Code, rig.ran)
			}
			if rig.session != nil {
				t.Fatalf("session = %+v, want none", rig.session)
			}
			if got := response.Header().Get("WWW-Authenticate"); got != "" {
				t.Fatalf("WWW-Authenticate = %q, want no challenge", got)
			}
			if got := response.Header().Get("Cache-Control"); got != "no-store" {
				t.Fatalf("Cache-Control = %q, want no-store", got)
			}
		})
	}
}

// A lookup failure is not a signed-out reader: it is an internal error that
// never reaches the handler.
func TestPublicAuthorityFailsWhenTheAccountLookupFails(t *testing.T) {
	rig := newPublicRig(failingAuthorityStore{})
	response := rig.get(rig.bearer(t, 1, 0))
	if response.Code != http.StatusInternalServerError || rig.ran {
		t.Fatalf("status = %d, handler ran = %v; want 500 without the handler", response.Code, rig.ran)
	}
	if got := response.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
	if rig.session != nil {
		t.Fatalf("session = %+v, want none", rig.session)
	}
}
