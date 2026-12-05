//go:build integration

package accountintegration

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi/accountsapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/tests/internal/integrationtest"
)

func TestMemberInterestsPersistence(t *testing.T) {
	ctx, db, migrations, dsn := integrationtest.Postgres(t)
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}
	const accountID = "00000000-0000-0000-0000-000000000020"
	if _, err := db.ExecContext(ctx, `INSERT INTO accounts
		(id, email, display_name, role, status, password_hash, activated_at)
		VALUES ($1, 'interests@example.test', 'Member', 'member', 'active', 'hash', now())`, accountID); err != nil {
		t.Fatal(err)
	}

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	store := postgres.AccountInterests{Pool: pool}

	got, err := store.FindMemberInterests(ctx, accountID)
	if err != nil {
		t.Fatalf("read empty interests: %v", err)
	}
	if !reflect.DeepEqual(got, []string{}) {
		t.Fatalf("empty interests = %#v, want empty list", got)
	}

	want := []string{"architecture", "street food"}
	got, err = store.ReplaceMemberInterests(ctx, accountID, want)
	if err != nil {
		t.Fatalf("replace interests: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("replacement result = %#v, want %#v", got, want)
	}
	got, err = store.FindMemberInterests(ctx, accountID)
	if err != nil {
		t.Fatalf("read persisted interests: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("persisted interests = %#v, want %#v", got, want)
	}

	if _, err := store.ReplaceMemberInterests(ctx, accountID, nil); err == nil {
		t.Fatal("replace with a null list succeeded, want database rejection")
	}
	got, err = store.FindMemberInterests(ctx, accountID)
	if err != nil {
		t.Fatalf("read interests after rejected replacement: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("failed replacement changed interests to %#v, want %#v", got, want)
	}

	got, err = store.ReplaceMemberInterests(ctx, accountID, []string{})
	if err != nil {
		t.Fatalf("clear interests: %v", err)
	}
	if !reflect.DeepEqual(got, []string{}) {
		t.Fatalf("cleared interests = %#v, want empty list", got)
	}
}

func TestMemberInterestsHTTPUsesAuthenticatedOwnerAndPersistsAtomically(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctx, db, migrations, dsn := integrationtest.Postgres(t)
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}
	const ownerID = "00000000-0000-0000-0000-000000000021"
	const otherID = "00000000-0000-0000-0000-000000000022"
	const businessID = "00000000-0000-0000-0000-000000000023"
	for _, account := range []struct{ id, email, role, status string }{
		{ownerID, "owner-interests@example.test", accounts.RoleMember, accounts.StatusActive},
		{otherID, "other-interests@example.test", accounts.RoleMember, accounts.StatusActive},
		{businessID, "business-interests@example.test", accounts.RoleBusiness, accounts.StatusActive},
	} {
		if _, err := db.ExecContext(ctx, `INSERT INTO accounts
			(id,email,display_name,role,status,password_hash,activated_at,interest_tags)
			VALUES ($1,$2,'Account',$3,$4,'hash',now(),'{}')`, account.id, account.email, account.role, account.status); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.ExecContext(ctx, `UPDATE accounts SET interest_tags = ARRAY['private']::text[] WHERE id IN ($1,$2)`, ownerID, otherID); err != nil {
		t.Fatal(err)
	}

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	sessions := postgres.AccountSessions{Pool: pool}
	tokens := accounts.NewAccessTokens(bytes.Repeat([]byte{0x64}, 32))
	interests := postgres.AccountInterests{Pool: pool}
	router := httpapi.NewRouter("")
	accountsapi.RegisterRoutes(router, "", accountsapi.Services{
		Authorization: accounts.Authorization{Tokens: tokens, Store: sessions},
		Interests:     accounts.MemberInterests{Store: interests},
	})
	ownerToken := issueInterestToken(t, tokens, ownerID)
	otherToken := issueInterestToken(t, tokens, otherID)
	businessToken := issueInterestToken(t, tokens, businessID)

	assertInterestHTTP(t, router, http.MethodGet, "", ownerToken, http.StatusOK, `"interestTags":["private"]`)
	assertInterestHTTP(t, router, http.MethodPut, `{"interestTags":["architecture","street food"]}`, ownerToken,
		http.StatusOK, `"interestTags":["architecture","street food"]`)
	assertInterestHTTP(t, router, http.MethodPut, `{"interestTags":["architecture","street food"]}`, ownerToken,
		http.StatusOK, `"interestTags":["architecture","street food"]`)
	assertInterestHTTP(t, router, http.MethodGet, "", ownerToken, http.StatusOK,
		`"interestTags":["architecture","street food"]`)

	start := make(chan struct{})
	results := make(chan *httptest.ResponseRecorder, 2)
	var wait sync.WaitGroup
	for _, body := range []string{
		`{"interestTags":["museum"]}`,
		`{"interestTags":["market"]}`,
	} {
		wait.Add(1)
		go func(body string) {
			defer wait.Done()
			<-start
			results <- memberInterestsIntegrationRequest(router, http.MethodPut, body, ownerToken)
		}(body)
	}
	close(start)
	wait.Wait()
	close(results)
	for response := range results {
		if response.Code != http.StatusOK {
			t.Fatalf("concurrent replacement status=%d body=%s", response.Code, response.Body.String())
		}
	}
	concurrent, err := interests.FindMemberInterests(ctx, ownerID)
	if err != nil {
		t.Fatalf("read concurrent replacement: %v", err)
	}
	switch {
	case reflect.DeepEqual(concurrent, []string{"museum"}):
	case reflect.DeepEqual(concurrent, []string{"market"}):
	default:
		t.Fatalf("concurrent replacement result=%#v, want one complete replacement", concurrent)
	}

	assertInterestHTTP(t, router, http.MethodPut, `{"interestTags":["architecture",7]}`, ownerToken,
		http.StatusUnprocessableEntity, "urn:tripmind:problem:invalid-input")
	assertInterestHTTP(t, router, http.MethodPut, `{"accountId":"`+otherID+`","interestTags":["private"]}`, ownerToken,
		http.StatusUnprocessableEntity, "urn:tripmind:problem:invalid-input")
	afterRejectedWrites, err := interests.FindMemberInterests(ctx, ownerID)
	if err != nil || !reflect.DeepEqual(afterRejectedWrites, concurrent) {
		t.Fatalf("rejected writes changed owner interests from %#v to %#v: %v", concurrent, afterRejectedWrites, err)
	}
	assertInterestHTTP(t, router, http.MethodGet, "", otherToken, http.StatusOK, `"interestTags":["private"]`)
	assertInterestHTTP(t, router, http.MethodPut, `{"interestTags":[]}`, ownerToken, http.StatusOK, `"interestTags":[]`)
	assertInterestHTTP(t, router, http.MethodGet, "", ownerToken, http.StatusOK, `"interestTags":[]`)
	assertInterestHTTP(t, router, http.MethodGet, "", businessToken, http.StatusForbidden,
		"urn:tripmind:problem:access-denied")
}

func memberInterestsIntegrationRequest(router http.Handler, method, body, token string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, "/accounts/me/interests", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+token)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	return response
}

func issueInterestToken(t *testing.T, tokens accounts.AccessTokens, accountID string) string {
	t.Helper()
	token, err := tokens.Issue(accountID, 1, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func assertInterestHTTP(t *testing.T, router http.Handler, method, body, token string, status int, want string) {
	t.Helper()
	request := httptest.NewRequest(method, "/accounts/me/interests", strings.NewReader(body))
	if method == http.MethodPut {
		request.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != status || !strings.Contains(response.Body.String(), want) || response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("%s status=%d want=%d cache=%q body=%s", method, response.Code, status, response.Header().Get("Cache-Control"), response.Body.String())
	}
	var payload map[string]json.RawMessage
	if response.Code == http.StatusOK {
		if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil || payload["interestTags"] == nil {
			t.Fatalf("success response missing interestTags: body=%s err=%v", response.Body.String(), err)
		}
	}
}
