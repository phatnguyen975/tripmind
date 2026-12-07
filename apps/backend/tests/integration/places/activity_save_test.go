//go:build integration

package placesintegration

import (
	"bytes"
	"context"
	"encoding/base64"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/phatnguyen975/tripmind/backend/internal/bootstrap"
	"github.com/phatnguyen975/tripmind/backend/tests/internal/integrationtest"
)

const savedAtFirst = "2026-12-08T03:00:00Z"

func (s *activityServer) save(account, placeID string) *httptest.ResponseRecorder {
	s.t.Helper()
	return s.send(http.MethodPut, "/saved-places/"+placeID, account)
}

func (s *activityServer) savedRows(account string) int {
	s.t.Helper()
	return s.count(`SELECT count(*) FROM saved_places WHERE account_id = $1`, account)
}

// TestSaveAddsAnActiveReleasePlace covers T01.2-AC-01.
func TestSaveAddsAnActiveReleasePlace(t *testing.T) {
	s := newActivityServer(t)

	response := s.save(activityMember, "p002")
	s.documentedFor(savedPlacePath, "put", http.StatusCreated, response)
	body := decodeSaved(t, response)
	if body.ID != "p002" || body.SavedAt != savedAtFirst || !body.Available {
		t.Fatalf("saved entry = %+v; want p002 saved at the controlled clock and available", body)
	}
	if body.NameVi == "" || body.Type.Code == "" || body.District == "" {
		t.Fatalf("saved entry lacks place facts: %+v", body)
	}
	if got := s.savedRows(activityMember); got != 1 {
		t.Fatalf("saved rows for the session account = %d; want 1", got)
	}
	if got := s.count(`SELECT count(*) FROM saved_places`); got != 1 {
		t.Fatalf("saved rows in total = %d; want 1", got)
	}
}

// TestSaveRepeatKeepsTheOriginalEntry covers T01.2-AC-02.
func TestSaveRepeatKeepsTheOriginalEntry(t *testing.T) {
	s := newActivityServer(t)
	s.documentedFor(savedPlacePath, "put", http.StatusCreated, s.save(activityMember, "p002"))

	s.clock.Set(time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC))
	response := s.save(activityMember, "p002")
	s.documentedFor(savedPlacePath, "put", http.StatusOK, response)
	if body := decodeSaved(t, response); body.SavedAt != savedAtFirst {
		t.Fatalf("repeat savedAt = %s; want the original %s", body.SavedAt, savedAtFirst)
	}
	var stored string
	if err := s.conn.QueryRow(s.ctx, `SELECT to_char(saved_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"') FROM saved_places WHERE account_id = $1`, activityMember).Scan(&stored); err != nil || stored != savedAtFirst {
		t.Fatalf("stored saved_at = %q, err %v; want it unchanged", stored, err)
	}

	t.Run("concurrent saves leave one row and one savedAt", func(t *testing.T) {
		s.clock.Set(time.Date(2026, 12, 10, 1, 2, 3, 456000000, time.UTC))
		const writers = 8
		codes, stamps := make([]int, writers), make([]string, writers)
		var wg sync.WaitGroup
		for i := range writers {
			wg.Add(1)
			go func() {
				defer wg.Done()
				response := s.save(activityMember, "p079")
				codes[i] = response.Code
				stamps[i] = decodeSaved(t, response).SavedAt
			}()
		}
		wg.Wait()
		created := 0
		for i := range writers {
			if codes[i] == http.StatusCreated {
				created++
			} else if codes[i] != http.StatusOK {
				t.Fatalf("response %d status = %d", i, codes[i])
			}
			if stamps[i] != stamps[0] {
				t.Fatalf("savedAt differs between responses: %v", stamps)
			}
		}
		if created != 1 {
			t.Fatalf("%d responses were 201; want exactly one", created)
		}
		if got := s.count(`SELECT count(*) FROM saved_places WHERE account_id = $1 AND place_id = 'p079'`, activityMember); got != 1 {
			t.Fatalf("rows for p079 = %d; want 1", got)
		}
	})
}

// TestSaveRejectsPlacesOutsideTheActiveRelease covers T01.2-AC-03.
func TestSaveRejectsPlacesOutsideTheActiveRelease(t *testing.T) {
	s := newActivityServer(t)
	// p151 exists only in an inactive fixture release.
	s.publishRelease(withSamplePlace(t, loadRepositoryRelease(t)))
	s.activate("hcm-r1")

	long := "p" + strings.Repeat("9", 70)
	for _, id := range []string{"p999", samplePlaceID, "%20", "%00", "%FF", long} {
		response := s.save(activityMember, id)
		s.documentedFor(savedPlacePath, "put", http.StatusNotFound, response)
		if got := problemType(t, response); got != "place-not-found" {
			t.Errorf("save %q problem = %s; want place-not-found", id, got)
		}
	}
	if got := s.count(`SELECT count(*) FROM saved_places`); got != 0 {
		t.Fatalf("rows after rejected saves = %d; want 0", got)
	}

	s.exec(`UPDATE checked_releases SET is_active = false`)
	for _, id := range []string{"p002", "p999", "%00", long} {
		response := s.save(activityMember, id)
		s.documentedFor(savedPlacePath, "put", http.StatusServiceUnavailable, response)
		if got := problemType(t, response); got != "places-unavailable" {
			t.Errorf("save %q without a release problem = %s; want places-unavailable", id, got)
		}
	}
	if got := s.count(`SELECT count(*) FROM saved_places`); got != 0 {
		t.Fatalf("rows after saves without a release = %d; want 0", got)
	}
}

// TestSaveRequiresAnEligibleMember covers T01.2-AC-04.
func TestSaveRequiresAnEligibleMember(t *testing.T) {
	s := newActivityServer(t)

	t.Run("signed out and invalid tokens receive 401", func(t *testing.T) {
		expired, err := s.tokens.Issue(activityMember, 1, time.Now().Add(-time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		for name, header := range map[string]string{
			"signed out": "", "invalid": "Bearer not-a-token", "expired": "Bearer " + expired, "wrong scheme": "Basic abc",
		} {
			request := newRequest(http.MethodPut, "/saved-places/p002", header)
			response := s.sendRequest(request)
			s.documentedFor(savedPlacePath, "put", http.StatusUnauthorized, response)
			if problemType(t, response) != "invalid-access-token" || response.Header().Get("WWW-Authenticate") != "Bearer" {
				t.Errorf("%s: %s, WWW-Authenticate %q", name, response.Body.String(), response.Header().Get("WWW-Authenticate"))
			}
		}
	})

	t.Run("ineligible accounts receive 403, with or without a release", func(t *testing.T) {
		for _, release := range []bool{true, false} {
			if !release {
				s.exec(`UPDATE checked_releases SET is_active = false`)
			}
			for name, account := range map[string]string{
				"pending": activityPending, "suspended": activitySuspended, "business": activityBusiness, "administrator": activityAdmin,
			} {
				response := s.save(account, "p002")
				s.documentedFor(savedPlacePath, "put", http.StatusForbidden, response)
				if got := problemType(t, response); got != "access-denied" {
					t.Errorf("%s (release %t): %s", name, release, got)
				}
			}
		}
		s.exec(`UPDATE checked_releases SET is_active = true WHERE version = 'hcm-r1'`)
	})

	t.Run("a member suspended after sign-in is refused with the same token", func(t *testing.T) {
		header := s.bearer(activityOther)
		s.exec(`UPDATE accounts SET status = 'suspended' WHERE id = $1`, activityOther)
		response := s.sendRequest(newRequest(http.MethodPut, "/saved-places/p002", header))
		s.documentedFor(savedPlacePath, "put", http.StatusForbidden, response)
		s.exec(`UPDATE accounts SET status = 'active' WHERE id = $1`, activityOther)
	})

	t.Run("an account identifier grants no authority", func(t *testing.T) {
		response := s.send(http.MethodPut, "/saved-places/p002?accountId="+activityOther, activityMember)
		s.documentedFor(savedPlacePath, "put", http.StatusCreated, response)
		if s.savedRows(activityOther) != 0 || s.savedRows(activityMember) != 1 {
			t.Fatalf("rows: other %d, member %d; want the entry owned by the session account only", s.savedRows(activityOther), s.savedRows(activityMember))
		}
	})

	if got := s.count(`SELECT count(*) FROM saved_places WHERE account_id <> $1`, activityMember); got != 0 {
		t.Fatalf("rows written for another account = %d; want 0", got)
	}
}

// TestSaveRacingASuspensionIsDenied covers T01.7-AC-01: a suspension that is
// not yet committed when the request is authenticated, and commits before the
// write, leaves nothing behind.
func TestSaveRacingASuspensionIsDenied(t *testing.T) {
	s := newActivityServer(t)
	suspender, err := pgx.Connect(s.ctx, s.database.DSN)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = suspender.Close(s.ctx) }()
	suspension, err := suspender.Begin(s.ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = suspension.Rollback(s.ctx) }() // no effect after the commit
	var suspenderPID int32
	if err := suspension.QueryRow(s.ctx, `SELECT pg_backend_pid()`).Scan(&suspenderPID); err != nil {
		t.Fatal(err)
	}
	if _, err := suspension.Exec(s.ctx, `UPDATE accounts SET status = 'suspended' WHERE id = $1`, activityMember); err != nil {
		t.Fatal(err)
	}

	request := newRequest(http.MethodPut, "/saved-places/p002", s.bearer(activityMember))
	answered := make(chan *httptest.ResponseRecorder, 1)
	go func() { answered <- s.sendRequest(request) }()

	// Commit only once the save waits on the suspension's lock, or has already
	// answered without waiting for it.
	var response *httptest.ResponseRecorder
	deadline := time.After(10 * time.Second)
	for waiting := false; !waiting && response == nil; {
		select {
		case response = <-answered:
		case <-deadline:
			t.Fatal("the save neither waited on the suspension nor answered")
		case <-time.After(10 * time.Millisecond):
			waiting = s.count(`SELECT count(*) FROM pg_stat_activity WHERE $1 = ANY(pg_blocking_pids(pid))`, suspenderPID) > 0
		}
	}
	if err := suspension.Commit(s.ctx); err != nil {
		t.Fatal(err)
	}
	if response == nil {
		response = <-answered
	}

	s.documentedFor(savedPlacePath, "put", http.StatusForbidden, response)
	if got := problemType(t, response); got != "access-denied" {
		t.Errorf("problem = %s; want access-denied", got)
	}
	if got := s.savedRows(activityMember); got != 0 {
		t.Errorf("saved rows for the suspended member = %d; want 0", got)
	}
}

// TestSavesRacingRemovalsNeverFail covers T01.8-AC-01: saves and removals of
// one place by one member that overlap all succeed, including a repeated save
// whose entry is removed while it is being answered.
func TestSavesRacingRemovalsNeverFail(t *testing.T) {
	s := newActivityServer(t)
	authorization := s.bearer(activityMember)
	request := func(method string) int {
		return s.sendRequest(newRequest(method, "/saved-places/p002", authorization)).Code
	}

	const savers, savesEach, removers = 8, 300, 4
	var mu sync.Mutex
	saveCodes, removeCodes := map[int]int{}, map[int]int{}
	record := func(codes map[int]int, code int) {
		mu.Lock()
		defer mu.Unlock()
		codes[code]++
	}
	stop := make(chan struct{})
	var saving, removing sync.WaitGroup
	for range removers {
		removing.Add(1)
		go func() {
			defer removing.Done()
			for {
				select {
				case <-stop:
					return
				default:
					record(removeCodes, request(http.MethodDelete))
				}
			}
		}()
	}
	for range savers {
		saving.Add(1)
		go func() {
			defer saving.Done()
			for range savesEach {
				record(saveCodes, request(http.MethodPut))
			}
		}()
	}
	saving.Wait()
	close(stop)
	removing.Wait()

	if got := saveCodes[http.StatusOK] + saveCodes[http.StatusCreated]; got != savers*savesEach {
		t.Errorf("save statuses = %v; want %d responses of 200 or 201 only", saveCodes, savers*savesEach)
	}
	if saveCodes[http.StatusOK] == 0 {
		t.Errorf("save statuses = %v; no save was a repeat, so nothing raced a removal", saveCodes)
	}
	if len(removeCodes) != 1 || removeCodes[http.StatusNoContent] == 0 {
		t.Errorf("removal statuses = %v; want 204 only", removeCodes)
	}
	if got := s.savedRows(activityMember); got > 1 {
		t.Errorf("rows for the member = %d; want at most 1", got)
	}
}

// TestSaveShowsTheFirstApprovedImage covers the primaryImage of T01.2-AC-01.
func TestSaveShowsTheFirstApprovedImage(t *testing.T) {
	s := newActivityServer(t)
	var withImage, withoutImage, objectKey string
	if err := s.conn.QueryRow(s.ctx, `SELECT place_id, object_key FROM place_images WHERE position = 1 ORDER BY place_id LIMIT 1`).Scan(&withImage, &objectKey); err != nil {
		t.Fatal(err)
	}
	if err := s.conn.QueryRow(s.ctx, `SELECT place_id FROM checked_places cp WHERE NOT EXISTS (SELECT 1 FROM place_images i WHERE i.place_id = cp.place_id) ORDER BY place_id LIMIT 1`).Scan(&withoutImage); err != nil {
		t.Fatal(err)
	}

	response := s.save(activityMember, withImage)
	s.documentedFor(savedPlacePath, "put", http.StatusCreated, response)
	if body := decodeSaved(t, response); body.PrimaryImage == nil || body.PrimaryImage.URL != mediaURLs(t).ImageURL(objectKey) {
		t.Fatalf("%s primaryImage = %+v; want the first image at %s", withImage, body.PrimaryImage, mediaURLs(t).ImageURL(objectKey))
	}
	response = s.save(activityMember, withoutImage)
	s.documentedFor(savedPlacePath, "put", http.StatusCreated, response)
	if body := decodeSaved(t, response); body.PrimaryImage != nil {
		t.Fatalf("%s primaryImage = %+v; want null", withoutImage, body.PrimaryImage)
	}
}

// TestPlaceActivityRoutesFollowAccountConfiguration covers the registration
// half of T01.2-AC-05 through the production composition root.
func TestPlaceActivityRoutesFollowAccountConfiguration(t *testing.T) {
	ctx, _, migrations, dsn := integrationtest.Postgres(t)
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}
	key := func(b byte) string { return base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{b}, 32)) }
	account := map[string]string{
		"ACCESS_TOKEN_SIGNING_KEY": key('a'), "REGISTRATION_REF_SIGNING_KEY": key('b'), "ACTIVATION_CODE_DIGEST_KEY": key('c'),
		"GOOGLE_CLIENT_ID": "contract-client.apps.googleusercontent.com", "EMAIL_PROVIDER": "mailpit",
		"EMAIL_FROM": "TripMind <no-reply@example.test>", "MAILPIT_SMTP_ADDR": "127.0.0.1:1025",
		"WEB_ORIGIN": "https://tripmind.example.test",
	}
	statusOf := func(values map[string]string) int {
		t.Helper()
		values["DATABASE_URL"] = dsn
		handler, closeHandler, err := bootstrap.NewHandler(context.Background(), func(name string) string { return values[name] }, values["WEB_ORIGIN"])
		if err != nil {
			t.Fatal(err)
		}
		defer closeHandler()
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodPut, "/saved-places/p002", nil))
		return response.Code
	}

	if got := statusOf(map[string]string{}); got != http.StatusNotFound {
		t.Fatalf("with only DATABASE_URL, PUT /saved-places returned %d; want it absent (404)", got)
	}
	if got := statusOf(map[string]string{"R2_PUBLIC_BASE_URL": mediaBaseURL}); got != http.StatusNotFound {
		t.Fatalf("with only the media setting, PUT /saved-places returned %d; want it absent (404)", got)
	}
	// Account settings enable the route, with or without the media setting.
	if got := statusOf(maps.Clone(account)); got != http.StatusUnauthorized {
		t.Fatalf("with account settings, signed-out PUT /saved-places returned %d; want 401 from the registered route", got)
	}
	withMedia := maps.Clone(account)
	withMedia["R2_PUBLIC_BASE_URL"] = mediaBaseURL
	if got := statusOf(withMedia); got != http.StatusUnauthorized {
		t.Fatalf("with account and media settings, signed-out PUT /saved-places returned %d; want 401", got)
	}
}
