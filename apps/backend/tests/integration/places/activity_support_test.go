//go:build integration

package placesintegration

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/media"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/dataimport"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi/placesapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
	"github.com/phatnguyen975/tripmind/backend/tests/internal/contractschema"
)

// Synthetic accounts for the Place Activity suites. Ids are fixed so
// assertions can name them.
const (
	activityMember    = "00000000-0000-0000-0000-0000000000d1"
	activityOther     = "00000000-0000-0000-0000-0000000000d2"
	activityPending   = "00000000-0000-0000-0000-0000000000d3"
	activitySuspended = "00000000-0000-0000-0000-0000000000d4"
	activityBusiness  = "00000000-0000-0000-0000-0000000000d5"
	activityAdmin     = "00000000-0000-0000-0000-0000000000d6"
)

const (
	savedPlacePath  = "paths/places/saved-place.yaml"
	savedPlacesPath = "paths/places/saved-places.yaml"
	checkInsPath    = "paths/places/check-ins.yaml"
	visitedPath     = "paths/places/visited-places.yaml"
	myRatingPath    = "paths/places/my-rating.yaml"
	myActivityPath  = "paths/places/my-activity.yaml"
)

// activityClock is a controlled clock for the activity operations.
type activityClock struct {
	mu   sync.Mutex
	now  time.Time
	tick time.Duration // added after every reading; zero keeps the clock still
}

func (c *activityClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now
	c.now = c.now.Add(c.tick)
	return now
}

func (c *activityClock) Set(at time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = at
}

// activityServer puts the Place Activity routes, backed by the real adapter,
// in front of a migrated database with hcm-r1 published.
type activityServer struct {
	*placesStore
	tokens    accounts.AccessTokens
	clock     *activityClock
	contracts *contractschema.Contracts
	handler   http.Handler
}

func newActivityServer(t *testing.T) *activityServer {
	t.Helper()
	store := newPlacesStore(t)
	store.seedHcmR1()
	tokens := accounts.NewAccessTokens(bytes.Repeat([]byte{0x6b}, 32))
	clock := &activityClock{now: time.Date(2026, 12, 8, 3, 0, 0, 0, time.UTC)}
	activity := postgres.PlaceActivity{Pool: store.pool}
	router := httpapi.NewRouter("")
	placesapi.RegisterActivityRoutes(router, placesapi.ActivityServices{
		Authorization: accounts.Authorization{Tokens: tokens, Store: postgres.AccountSessions{Pool: store.pool}},
		Save:          places.PlaceSaver{Store: activity, Media: mediaURLs(t), Now: clock.Now},
		Remove:        places.PlaceRemover{Store: activity},
		List:          places.PlaceLister{Store: activity, Media: mediaURLs(t)},
		CheckIn:       places.CheckInRecorder{Store: activity, Now: clock.Now},
		Visited:       places.VisitedLister{Store: activity},
		Rate:          places.PlaceRater{Store: activity, Now: clock.Now},
		MyActivity:    places.PlaceActivityReader{Store: activity, Now: clock.Now},
	})
	s := &activityServer{placesStore: store, tokens: tokens, clock: clock, contracts: contractschema.New(t), handler: router}
	for id, spec := range map[string][3]string{
		activityMember:    {"member@example.test", "member", "active"},
		activityOther:     {"other@example.test", "member", "active"},
		activityPending:   {"pending@example.test", "member", "pending_activation"},
		activitySuspended: {"suspended@example.test", "member", "suspended"},
		activityBusiness:  {"business@example.test", "business", "active"},
		activityAdmin:     {"admin@example.test", "admin", "active"},
	} {
		if spec[2] == "pending_activation" {
			s.exec(`INSERT INTO accounts (id, email, display_name, role, status, registration_started_at) VALUES ($1, $2, 'Synthetic', $3, $4, now())`, id, spec[0], spec[1], spec[2])
			continue
		}
		s.exec(`INSERT INTO accounts (id, email, display_name, role, status, password_hash, activated_at) VALUES ($1, $2, 'Synthetic', $3, $4, 'hash', now())`, id, spec[0], spec[1], spec[2])
	}
	return s
}

func (s *activityServer) exec(query string, args ...any) {
	s.t.Helper()
	if _, err := s.conn.Exec(s.ctx, query, args...); err != nil {
		s.t.Fatalf("%s: %v", strings.Join(strings.Fields(query), " "), err)
	}
}

func (s *activityServer) count(query string, args ...any) int {
	s.t.Helper()
	var n int
	if err := s.conn.QueryRow(s.ctx, query, args...).Scan(&n); err != nil {
		s.t.Fatal(err)
	}
	return n
}

func (s *activityServer) bearer(account string) string {
	s.t.Helper()
	raw, err := s.tokens.Issue(account, 1, time.Now())
	if err != nil {
		s.t.Fatal(err)
	}
	return "Bearer " + raw
}

// send issues a request as the account, or signed out when it is empty.
func (s *activityServer) send(method, target, account string) *httptest.ResponseRecorder {
	s.t.Helper()
	request := httptest.NewRequest(method, target, nil)
	if account != "" {
		request.Header.Set("Authorization", s.bearer(account))
	}
	return s.sendRequest(request)
}

// newRequest builds a request with an Authorization header, or none when empty.
func newRequest(method, target, authorization string) *http.Request {
	request := httptest.NewRequest(method, target, nil)
	if authorization != "" {
		request.Header.Set("Authorization", authorization)
	}
	return request
}

func (s *activityServer) sendRequest(request *http.Request) *httptest.ResponseRecorder {
	response := httptest.NewRecorder()
	s.handler.ServeHTTP(response, request)
	return response
}

// documentedFor requires the response to be the documented one for the
// operation: status, media type, no-store caching and the schema.
func (s *activityServer) documentedFor(pathItem, method string, status int, response *httptest.ResponseRecorder) {
	s.t.Helper()
	code := strconv.Itoa(status)
	want := s.contracts.ResponseOf(s.t, pathItem, method, code)
	if response.Code != status {
		s.t.Fatalf("status = %d, want %d; body %s", response.Code, status, response.Body.String())
	}
	if got := response.Header().Get("Cache-Control"); got != "no-store" || got != want.CacheControl {
		s.t.Fatalf("Cache-Control = %q, want no-store (documented %q)", got, want.CacheControl)
	}
	if want.MediaType == "" {
		if response.Body.Len() != 0 {
			s.t.Fatalf("a body on %d: %s", status, response.Body.String())
		}
		return
	}
	if got := response.Header().Get("Content-Type"); !strings.HasPrefix(got, want.MediaType) {
		s.t.Fatalf("media type = %q, want %q", got, want.MediaType)
	}
	if err := s.contracts.Validate(s.t, want, response.Body.Bytes()); err != nil {
		s.t.Fatalf("response does not match the contract: %v\n%s", err, response.Body.String())
	}
}

// sendDuringSuspension sends the request while a suspension of the account is
// still uncommitted, so the request is authenticated as an active member.
func (s *activityServer) sendDuringSuspension(account string, request *http.Request) *httptest.ResponseRecorder {
	s.t.Helper()
	return s.sendWhileUncommitted(request, `UPDATE accounts SET status = 'suspended' WHERE id = $1`, account)
}

// sendWhileUncommitted runs the statement in a transaction of its own, sends
// the request and commits once the request waits on that transaction.
func (s *activityServer) sendWhileUncommitted(request *http.Request, statement string, args ...any) *httptest.ResponseRecorder {
	s.t.Helper()
	other, err := pgx.Connect(s.ctx, s.database.DSN)
	if err != nil {
		s.t.Fatal(err)
	}
	defer func() { _ = other.Close(s.ctx) }()
	pending, err := other.Begin(s.ctx)
	if err != nil {
		s.t.Fatal(err)
	}
	defer func() { _ = pending.Rollback(s.ctx) }() // no effect after the commit
	var pid int32
	if err := pending.QueryRow(s.ctx, `SELECT pg_backend_pid()`).Scan(&pid); err != nil {
		s.t.Fatal(err)
	}
	if _, err := pending.Exec(s.ctx, statement, args...); err != nil {
		s.t.Fatal(err)
	}

	answered := make(chan *httptest.ResponseRecorder, 1)
	go func() { answered <- s.sendRequest(request) }()

	// Commit only once the request waits on the transaction's lock, or has
	// already answered without waiting for it.
	var response *httptest.ResponseRecorder
	deadline := time.After(10 * time.Second)
	for waiting := false; !waiting && response == nil; {
		select {
		case response = <-answered:
		case <-deadline:
			s.t.Fatal("the request neither waited on the transaction nor answered")
		case <-time.After(10 * time.Millisecond):
			waiting = s.count(`SELECT count(*) FROM pg_stat_activity WHERE $1 = ANY(pg_blocking_pids(pid))`, pid) > 0
		}
	}
	if err := pending.Commit(s.ctx); err != nil {
		s.t.Fatal(err)
	}
	if response == nil {
		response = <-answered
	}
	return response
}

// problemType decodes the problem type of a response.
func problemType(t *testing.T, response *httptest.ResponseRecorder) string {
	t.Helper()
	var problem struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &problem); err != nil {
		t.Fatalf("problem body %q: %v", response.Body.String(), err)
	}
	return strings.TrimPrefix(problem.Type, "urn:tripmind:problem:")
}

// savedBody is the contract's saved-place item.
type savedBody struct {
	ID     string  `json:"id"`
	NameVi string  `json:"nameVi"`
	NameEn *string `json:"nameEn"`
	Type   struct {
		Code    string `json:"code"`
		LabelVi string `json:"labelVi"`
	} `json:"type"`
	District     string `json:"district"`
	PrimaryImage *struct {
		URL string `json:"url"`
	} `json:"primaryImage"`
	SavedAt   string `json:"savedAt"`
	Available bool   `json:"available"`
}

func decodeSaved(t *testing.T, response *httptest.ResponseRecorder) savedBody {
	t.Helper()
	var body savedBody
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("saved place body %q: %v", response.Body.String(), err)
	}
	return body
}

func mediaURLs(t *testing.T) media.PublicURLs {
	t.Helper()
	urls, err := media.NewPublicURLs(mediaBaseURL)
	if err != nil {
		t.Fatal(err)
	}
	return urls
}

// thirdRelease is the version of a release that omits one place of hcm-r1.
const thirdRelease = "hcm-r3"

// withoutPlace is hcm-r1 minus one place: the place, its options and its row
// and column of the travel matrix are gone, so the release stays complete.
func withoutPlace(t *testing.T, base dataimport.Checked, placeID string) dataimport.Checked {
	t.Helper()
	release := cloneRelease(t, base)
	release.Version = thirdRelease
	release.Prices.Version, release.Holidays.Version = thirdRelease, thirdRelease

	release.Places = slices.DeleteFunc(release.Places, func(p dataimport.Place) bool { return p.ID == placeID })
	release.Options = slices.DeleteFunc(release.Options, func(o dataimport.Option) bool { return o.PlaceID == placeID })
	matrix := &release.Travel
	drop := slices.Index(matrix.IDs, placeID)
	if drop < 0 {
		t.Fatalf("%s is not in the travel matrix", placeID)
	}
	matrix.IDs = slices.Delete(matrix.IDs, drop, drop+1)
	matrix.Minutes = slices.Delete(matrix.Minutes, drop, drop+1)
	matrix.Metres = slices.Delete(matrix.Metres, drop, drop+1)
	for i := range matrix.Minutes {
		matrix.Minutes[i] = slices.Delete(matrix.Minutes[i], drop, drop+1)
		matrix.Metres[i] = slices.Delete(matrix.Metres[i], drop, drop+1)
	}
	return release
}

// retire publishes a release that omits the place and makes it the active one,
// so the place is stored but outside the active release.
func (s *activityServer) retire(placeID string) {
	s.t.Helper()
	s.publishRelease(withoutPlace(s.t, loadRepositoryRelease(s.t), placeID))
	s.activate(thirdRelease)
}

// rewriteCursor changes the text inside an opaque list cursor.
func rewriteCursor(t *testing.T, cursor string, rewrite func(string) string) string {
	t.Helper()
	body, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		t.Fatal(err)
	}
	return base64.RawURLEncoding.EncodeToString([]byte(rewrite(string(body))))
}
