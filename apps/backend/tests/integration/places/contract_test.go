//go:build integration

package placesintegration

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/bootstrap"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi/placesapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/tests/internal/contractschema"
)

const (
	searchPath  = "paths/places/places.yaml"
	optionsPath = "paths/places/filter-options.yaml"
)

// documented checks a response against the pinned contract: the documented
// status and media type and Cache-Control header, and the documented schema.
func documented(t *testing.T, contracts *contractschema.Contracts, pathItem, status string, response *httptest.ResponseRecorder) {
	t.Helper()
	want := contracts.Response(t, pathItem, status)
	if strconv.Itoa(response.Code) != status {
		t.Fatalf("status = %d, want %s", response.Code, status)
	}
	if got := response.Header().Get("Content-Type"); !strings.HasPrefix(got, want.MediaType) {
		t.Fatalf("media type = %q, want %q", got, want.MediaType)
	}
	if got := response.Header().Get("Cache-Control"); got != want.CacheControl {
		t.Fatalf("Cache-Control = %q, want the documented %q", got, want.CacheControl)
	}
	if err := contracts.Validate(t, want, response.Body.Bytes()); err != nil {
		t.Fatalf("response does not match the contract: %v\n%s", err, response.Body.String())
	}
}

// TestEveryResponseOfHcmR1ConformsToThePinnedSchemas covers T02.7-A.
func TestEveryResponseOfHcmR1ConformsToThePinnedSchemas(t *testing.T) {
	contracts := contractschema.New(t)
	store := newPlacesStore(t)
	store.seedHcmR1()

	// Every page of a complete traversal, in both languages and at the
	// smallest, a middle and the largest page size.
	pages := 0
	for _, lang := range []string{"vi", "en"} {
		for _, limit := range []int{50, 7, 1} {
			cursor := ""
			for {
				query := "lang=" + lang + "&limit=" + strconv.Itoa(limit)
				if cursor != "" {
					query += "&cursor=" + url.QueryEscape(cursor)
				}
				response := store.getPlaces(query, "")
				documented(t, contracts, searchPath, "200", response)
				pages++
				var page searchPage
				if err := json.Unmarshal(response.Body.Bytes(), &page); err != nil {
					t.Fatal(err)
				}
				if page.NextCursor == nil {
					break
				}
				cursor = *page.NextCursor
			}
		}
	}
	for _, query := range []string{"q=ben+thanh", "q=%21%21%21", "type=nightlife&district=C%E1%BB%A7+Chi", "weekday=mon&time=10:00", "weekday=sun&time=23:59&type=museum"} {
		documented(t, contracts, searchPath, "200", store.getPlaces(query, ""))
	}
	documented(t, contracts, optionsPath, "200", store.getFilterOptions(""))
	t.Logf("%d pages of hcm-r1 conform to the contract", pages)

	// A deliberately malformed response fails the same check.
	valid := store.getPlaces("limit=50", "").Body.String()
	for name, mutate := range map[string]func(page map[string]any){
		"no cursor member":   func(p map[string]any) { delete(p, "nextCursor") },
		"extra member":       func(p map[string]any) { p["total"] = 150 },
		"place id pattern":   func(p map[string]any) { item(p, 0)["id"] = "P-001" },
		"price level range":  func(p map[string]any) { item(p, 0)["priceLevel"] = 5 },
		"extra item member":  func(p map[string]any) { item(p, 0)["email"] = "member@example.test" },
		"empty name":         func(p map[string]any) { item(p, 0)["nameVi"] = "" },
		"type code pattern":  func(p map[string]any) { item(p, 0)["type"].(map[string]any)["code"] = "Museum" },
		"too many items":     func(p map[string]any) { p["items"] = append(p["items"].([]any), make([]any, 2)...) },
		"missing image":      func(p map[string]any) { delete(item(p, 0), "primaryImage") },
		"image url":          func(p map[string]any) { firstImage(t, p)["url"] = "not a url" },
		"image extra member": func(p map[string]any) { firstImage(t, p)["width"] = 10 },
		"cursor too long":    func(p map[string]any) { p["nextCursor"] = strings.Repeat("a", 513) },
	} {
		var page map[string]any
		if err := json.Unmarshal([]byte(valid), &page); err != nil {
			t.Fatal(err)
		}
		mutate(page)
		body, _ := json.Marshal(page)
		if err := contracts.Validate(t, contracts.Response(t, searchPath, "200"), body); err == nil {
			t.Fatalf("a response with %s passed the contract check: %s", name, body[:min(len(body), 200)])
		}
	}
	options := store.getFilterOptions("").Body.String()
	for name, mutate := range map[string]func(o map[string]any){
		"type code pattern": func(o map[string]any) { o["types"].([]any)[0].(map[string]any)["code"] = "Museum" },
		"three levels":      func(o map[string]any) { o["priceLevels"] = []any{1, 2, 3} },
		"duplicate":         func(o map[string]any) { o["districts"] = []any{"Quận 1", "Quận 1"} },
		"extra member":      func(o map[string]any) { o["account"] = "x" },
		"too many types":    func(o map[string]any) { o["types"] = make([]any, 51) },
	} {
		var body map[string]any
		if err := json.Unmarshal([]byte(options), &body); err != nil {
			t.Fatal(err)
		}
		mutate(body)
		raw, _ := json.Marshal(body)
		if err := contracts.Validate(t, contracts.Response(t, optionsPath, "200"), raw); err == nil {
			t.Fatalf("filter options with %s passed the contract check", name)
		}
	}
}

func item(page map[string]any, index int) map[string]any {
	return page["items"].([]any)[index].(map[string]any)
}

// firstImage returns the primary image of the first item that has one.
func firstImage(t *testing.T, page map[string]any) map[string]any {
	t.Helper()
	for _, value := range page["items"].([]any) {
		if image, ok := value.(map[string]any)["primaryImage"].(map[string]any); ok {
			return image
		}
	}
	t.Fatal("no item of the page has an image")
	return nil
}

// TestEveryDocumentedProblemConformsToItsSchema covers T02.7-B.
func TestEveryDocumentedProblemConformsToItsSchema(t *testing.T) {
	contracts := contractschema.New(t)
	store := newPlacesStore(t)

	// 503 places-unavailable, for the search and for the filter options.
	documented(t, contracts, searchPath, "503", store.getPlaces("", ""))
	documented(t, contracts, optionsPath, "503", store.getFilterOptions(""))

	base := store.seedHcmR1()
	cursor := store.cursorOf("limit=20")

	// 400 invalid-place-query for each reason code a search can raise.
	for _, query := range []string{
		"colour=red", "limit=0", "limit=ten", "lang=fr", "cursor=" + url.QueryEscape("bogus"), "cursor=" + strings.Repeat("a", 513),
		"type=bogus", "district=nowhere", "priceLevel=9", "priceLevel=1&priceLevel=1", "weekday=funday", "time=24:30",
		"q=" + strings.Repeat("a", 101), "limit=1&limit=2", "zzz=1&limit=99&lang=de&type=x&time=z",
		"type=cafe&cursor=" + url.QueryEscape(cursor),
	} {
		response := store.getPlaces(query, "")
		documented(t, contracts, searchPath, "400", response)
		if !strings.Contains(response.Body.String(), "invalid-place-query") {
			t.Fatalf("%s: want invalid-place-query, got %s", query, response.Body.String())
		}
	}

	// 400 stale-place-cursor after another release becomes active.
	store.publishRelease(withSamplePlace(t, base))
	stale := store.getPlaces("limit=20&cursor="+url.QueryEscape(cursor), "")
	documented(t, contracts, searchPath, "400", stale)
	if !strings.Contains(stale.Body.String(), "stale-place-cursor") {
		t.Fatalf("want stale-place-cursor, got %s", stale.Body.String())
	}

	// The problem check also rejects a malformed problem.
	malformed := `{"type":"urn:tripmind:problem:invalid-place-query","title":"x","status":400,"detail":"x"}`
	if err := contracts.Validate(t, contracts.Response(t, searchPath, "400"), []byte(malformed)); err == nil {
		t.Fatal("an invalid-place-query problem without invalidParameters passed the contract check")
	}
}

// credentialCase is one way a request can present, or fail to present, a
// credential, and what the real bearer middleware makes of it.
type credentialCase struct {
	name          string
	authorization string
	probe         int // status of a route guarded by the real middleware
}

// credentialFixture is the set of credentials every discovery operation must
// ignore, with a router that carries the places routes next to a probe that
// the production bearer middleware guards.
type credentialFixture struct {
	cases   []credentialCase
	secrets []string // account data no discovery response may contain
	router  http.Handler
}

// newCredentialFixture builds the credentials. The tokens are real: a probe
// route guarded by the production bearer middleware, in the same router as
// the places routes and backed by the PostgreSQL account store, accepts the
// valid token and rejects the others.
func newCredentialFixture(t *testing.T, store *placesStore) credentialFixture {
	t.Helper()
	serverKey := []byte(strings.Repeat("a", 32))
	tokens := accounts.NewAccessTokens(serverKey)
	account := func(status, email, name string) string {
		var id string
		if err := store.conn.QueryRow(store.ctx, `
			INSERT INTO accounts (id, email, display_name, role, status, activated_at)
			VALUES (gen_random_uuid(), $1, $2, 'member', $3, now()) RETURNING id::text`, email, name, status).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	activeID := account("active", "active.member@example.test", "Active Member")
	suspendedID := account("suspended", "suspended.member@example.test", "Suspended Member")
	issue := func(id string, at time.Time) string {
		token, err := tokens.Issue(id, 1, at)
		if err != nil {
			t.Fatal(err)
		}
		return "Bearer " + token
	}
	cases := []credentialCase{
		{"none", "", http.StatusUnauthorized},
		{"valid", issue(activeID, time.Now()), http.StatusNoContent},
		{"expired", issue(activeID, time.Now().Add(-time.Hour)), http.StatusUnauthorized},
		{"suspended", issue(suspendedID, time.Now()), http.StatusForbidden},
		{"malformed", "Bearer not.a.token", http.StatusUnauthorized},
		{"scheme only", "Bearer", http.StatusUnauthorized},
		{"basic", "Basic dXNlcjpwYXNz", http.StatusUnauthorized},
	}
	// The fixtures are what they claim to be.
	for _, c := range cases {
		_, _, err := tokens.Verify(strings.TrimPrefix(c.authorization, "Bearer "), time.Now())
		if (c.name == "valid" || c.name == "suspended") != (err == nil) {
			t.Fatalf("token fixture %q verifies = %v", c.name, err == nil)
		}
	}

	// The same router carries the places routes and a guarded probe.
	router := httpapi.NewRouter("")
	auth := accounts.Authorization{Tokens: tokens, Store: postgres.AccountSessions{Pool: store.pool}}
	router.GET("/probe", httpapi.RequireAuthority(auth, func(*gin.Context, accounts.Authority) bool { return true }),
		func(c *gin.Context) { c.Status(http.StatusNoContent) })
	placesapi.RegisterRoutes(router, store.services)
	for _, c := range cases {
		request := httptest.NewRequest(http.MethodGet, "/probe", nil)
		if c.authorization != "" {
			request.Header.Set("Authorization", c.authorization)
		}
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		if response.Code != c.probe {
			t.Fatalf("the guarded probe answered %d to the %s credential, want %d: the credential fixtures are not what they claim", response.Code, c.name, c.probe)
		}
	}
	return credentialFixture{
		cases: cases, router: router,
		secrets: []string{activeID, suspendedID, "active.member@example.test", "suspended.member@example.test", "Active Member", "Suspended Member"},
	}
}

// productionHandler is the production composition root with accounts enabled.
func productionHandler(t *testing.T, store *placesStore) http.Handler {
	t.Helper()
	key := func(b byte) string { return base64.StdEncoding.EncodeToString([]byte(strings.Repeat(string(b), 32))) }
	settings := map[string]string{
		"DATABASE_URL": store.database.DSN, "R2_PUBLIC_BASE_URL": mediaBaseURL, "WEB_ORIGIN": "https://tripmind.example.test",
		"ACCESS_TOKEN_SIGNING_KEY": key('a'), "REGISTRATION_REF_SIGNING_KEY": key('b'), "ACTIVATION_CODE_DIGEST_KEY": key('c'),
		"GOOGLE_CLIENT_ID": "contract-client.apps.googleusercontent.com",
		"EMAIL_PROVIDER":   "mailpit", "EMAIL_FROM": "TripMind <noreply@example.test>", "MAILPIT_SMTP_ADDR": "127.0.0.1:1025",
	}
	production, closeHandler, err := bootstrap.NewHandler(store.ctx, func(name string) string { return settings[name] }, settings["WEB_ORIGIN"])
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(closeHandler)
	return production
}

// TestCredentialsNeverChangeDiscovery covers T02.7-C. The places routes
// return the same status and body for every credential, and the same holds
// for the production composition root with accounts enabled.
func TestCredentialsNeverChangeDiscovery(t *testing.T) {
	store := newPlacesStore(t)
	store.seedHcmR1()
	fixture := newCredentialFixture(t, store)
	targets := []string{"/places?limit=20", "/places?type=museum&weekday=mon&q=b%E1%BA%A3o", "/place-filter-options"}

	assertCredentialsIgnored(t, fixture.router, fixture.cases, fixture.secrets, targets)
	assertCredentialsIgnored(t, productionHandler(t, store), fixture.cases, fixture.secrets, targets)
}

// assertCredentialsIgnored requires each target to answer every credential
// case with the status, body and caching headers of the unauthenticated
// request, and to expose no account data.
func assertCredentialsIgnored(t *testing.T, handler http.Handler, cases []credentialCase, secrets, targets []string) {
	t.Helper()
	get := func(target, authorization string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(http.MethodGet, target, nil)
		if authorization != "" {
			request.Header.Set("Authorization", authorization)
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		return response
	}
	for _, target := range targets {
		reference := get(target, "")
		if reference.Code != http.StatusOK {
			t.Fatalf("%s: status = %d: %s", target, reference.Code, reference.Body.String())
		}
		for _, c := range cases {
			got := get(target, c.authorization)
			if got.Code != reference.Code || got.Body.String() != reference.Body.String() ||
				got.Header().Get("Cache-Control") != reference.Header().Get("Cache-Control") ||
				got.Header().Get("Set-Cookie") != "" || got.Header().Get("WWW-Authenticate") != "" {
				t.Fatalf("%s: the %s credential changed the response: status=%d headers=%v", target, c.name, got.Code, got.Header())
			}
		}
		for _, secret := range append(slices.Clone(secrets), "accessToken", `"account"`, `"email"`) {
			if strings.Contains(reference.Body.String(), secret) {
				t.Fatalf("%s: the response exposes account data %q", target, secret)
			}
		}
	}
}

// TestContractChecksReadOnlyLocalFiles covers T02.7-D: the checks load only
// files of docs/contracts and refuse any network location.
func TestContractChecksReadOnlyLocalFiles(t *testing.T) {
	contracts := contractschema.New(t)
	for _, location := range []string{"http://example.test/schema.yaml", "https://spec.openapis.org/oas/3.1/schema", "file:///etc/hosts"} {
		if _, err := contracts.Load(location); err == nil {
			t.Fatalf("loading %q was allowed", location)
		}
	}
}
