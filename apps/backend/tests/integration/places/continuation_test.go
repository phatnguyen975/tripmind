//go:build integration

package placesintegration

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/dataimport"
)

const (
	samplePlaceID   = "p151"
	sampleDistrict  = "Quận Mẫu"
	sampleName      = "Vườn Mẫu Tám Chín"
	sampleEnglish   = "Sample Garden"
	secondRelease   = "hcm-r2"
	releaseVersion1 = "hcm-r1"
)

// withSamplePlace is hcm-r1 plus one place that exists only in the release
// this returns, in a district no other place has.
func withSamplePlace(t *testing.T, base dataimport.Checked) dataimport.Checked {
	t.Helper()
	release := cloneRelease(t, base)
	release.Version = secondRelease
	release.Prices.Version, release.Holidays.Version = secondRelease, secondRelease

	english := sampleEnglish
	place := release.Places[0]
	place.ID, place.NameVI, place.NameEN, place.District = samplePlaceID, sampleName, &english, sampleDistrict
	place.Images = []dataimport.Image{}
	release.Places = append(release.Places, place)

	// The travel matrix covers every place, so add a row and a column.
	five := func() *int32 { v := int32(5); return &v }
	zero := func() *int32 { v := int32(0); return &v }
	matrix := &release.Travel
	matrix.IDs = append(matrix.IDs, samplePlaceID)
	for i := range matrix.Minutes {
		matrix.Minutes[i] = append(matrix.Minutes[i], five())
		matrix.Metres[i] = append(matrix.Metres[i], five())
	}
	n := len(matrix.IDs)
	minutes, metres := make([]*int32, n), make([]*int32, n)
	for i := range n - 1 {
		minutes[i], metres[i] = five(), five()
	}
	minutes[n-1], metres[n-1] = zero(), zero()
	matrix.Minutes, matrix.Metres = append(matrix.Minutes, minutes), append(matrix.Metres, metres)
	return release
}

// activate makes one published release the active one in a single
// transaction, as the importer does.
func (s *placesStore) activate(version string) {
	s.t.Helper()
	tx, err := s.conn.Begin(s.ctx)
	if err != nil {
		s.t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(s.ctx) }()
	if _, err := tx.Exec(s.ctx, `UPDATE checked_releases SET is_active = false WHERE is_active`); err != nil {
		s.t.Fatal(err)
	}
	if tag, err := tx.Exec(s.ctx, `UPDATE checked_releases SET is_active = true WHERE version = $1`, version); err != nil || tag.RowsAffected() != 1 {
		s.t.Fatalf("activate %s: %v (%v rows)", version, err, tag.RowsAffected())
	}
	if err := tx.Commit(s.ctx); err != nil {
		s.t.Fatal(err)
	}
}

// cursorOf reads a first page and returns its continuation.
func (s *placesStore) cursorOf(query string) string {
	s.t.Helper()
	page := s.page(query)
	if page.NextCursor == nil {
		s.t.Fatalf("%q has no second page", query)
	}
	return *page.NextCursor
}

func (s *placesStore) expectProblem(query string, status int, kind string) string {
	s.t.Helper()
	response := s.getPlaces(query, "")
	var problem struct {
		Type              string
		InvalidParameters []struct{ Name, Code string }
	}
	if err := json.Unmarshal(response.Body.Bytes(), &problem); err != nil || response.Code != status || problem.Type != "urn:tripmind:problem:"+kind ||
		response.Header().Get("Cache-Control") != "no-store" || strings.Contains(response.Body.String(), `"items"`) {
		s.t.Fatalf("GET /places?%s: status=%d headers=%v body=%s; want %d %s", query, response.Code, response.Header(), response.Body.String(), status, kind)
	}
	var parameters []string
	for _, parameter := range problem.InvalidParameters {
		parameters = append(parameters, parameter.Name+":"+parameter.Code)
	}
	return strings.Join(parameters, ",")
}

// TestContinuationIsStaleAfterAnotherReleaseBecomesActive covers T02.6-A and
// T02.6-B.
func TestContinuationIsStaleAfterAnotherReleaseBecomesActive(t *testing.T) {
	store := newPlacesStore(t)
	base := store.seedHcmR1()
	cursor := store.cursorOf("limit=20")
	store.publishRelease(withSamplePlace(t, base)) // hcm-r2 is now active

	query := "limit=20&cursor=" + url.QueryEscape(cursor)
	store.expectProblem(query, http.StatusBadRequest, "stale-place-cursor")
	// A different query changes nothing: stale is checked before mismatch.
	store.expectProblem("limit=20&q=ben&type=bogus&cursor="+url.QueryEscape(cursor), http.StatusBadRequest, "stale-place-cursor")

	// A new search without a cursor reads the first page of hcm-r2.
	if first := store.page("limit=20"); first.Release.Version != secondRelease || len(first.Items) != 20 {
		t.Fatalf("first page after activation = %+v, want 20 places of %s", first, secondRelease)
	}

	// A well-formed continuation that names an unknown release is stale.
	decoded, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		t.Fatal(err)
	}
	var token map[string]any
	if err := json.Unmarshal(decoded, &token); err != nil {
		t.Fatal(err)
	}
	token["r"] = "99999999-9999-4999-8999-999999999999"
	forged, _ := json.Marshal(token)
	store.expectProblem("limit=20&cursor="+base64.RawURLEncoding.EncodeToString(forged), http.StatusBadRequest, "stale-place-cursor")

	// With no active release, the same continuation is unavailable, not stale.
	if _, err := store.conn.Exec(store.ctx, `UPDATE checked_releases SET is_active = false`); err != nil {
		t.Fatal(err)
	}
	store.expectProblem(query, http.StatusServiceUnavailable, "places-unavailable")
	store.expectProblem("limit=20&cursor="+base64.RawURLEncoding.EncodeToString(forged), http.StatusServiceUnavailable, "places-unavailable")
}

// TestContinuationBelongsToItsQuery covers T02.6-C.
func TestContinuationBelongsToItsQuery(t *testing.T) {
	store := newPlacesStore(t)
	store.seedHcmR1()

	issuedFor := "type=cafe&type=museum&type=restaurant&priceLevel=1&priceLevel=2&priceLevel=3"
	cursor := url.QueryEscape(store.cursorOf(issuedFor + "&limit=1"))

	// The same query with another page size, and alternatives in another
	// order, is accepted.
	if page := store.page(issuedFor + "&limit=3&cursor=" + cursor); len(page.Items) != 3 {
		t.Fatalf("a continuation with another page size returned %d items, want 3", len(page.Items))
	}
	reordered := "type=restaurant&type=cafe&type=museum&priceLevel=3&priceLevel=1&priceLevel=2"
	if page := store.page(reordered + "&limit=2&cursor=" + cursor); len(page.Items) != 2 {
		t.Fatalf("a continuation with reordered alternatives returned %d items, want 2", len(page.Items))
	}

	for name, query := range map[string]string{
		"keyword":    issuedFor + "&q=cafe",
		"type":       "type=cafe&type=museum&priceLevel=1&priceLevel=2&priceLevel=3",
		"district":   issuedFor + "&district=" + url.QueryEscape("Quận 1"),
		"price":      "type=cafe&type=museum&type=restaurant&priceLevel=1",
		"weekday":    issuedFor + "&weekday=mon",
		"time":       issuedFor + "&time=10:00",
		"language":   issuedFor + "&lang=en",
		"no filters": "limit=1",
	} {
		if got := store.expectProblem(query+"&cursor="+cursor, http.StatusBadRequest, "invalid-place-query"); got != "cursor:cursorMismatch" {
			t.Fatalf("%s: rejected = %q, want cursor:cursorMismatch", name, got)
		}
	}
}

// TestPlaceOfAnInactiveReleaseIsNeverReturned covers T02.6-D.
func TestPlaceOfAnInactiveReleaseIsNeverReturned(t *testing.T) {
	store := newPlacesStore(t)
	base := store.seedHcmR1()
	store.publishRelease(withSamplePlace(t, base))
	store.activate(releaseVersion1)

	for _, lang := range []string{"vi", "en"} {
		if ids := idsOf(store.traverse("lang="+lang, 50)); len(ids) != 150 || contains(ids, samplePlaceID) {
			t.Fatalf("browse lang=%s lists %d places including %s = %v, want the 150 places of hcm-r1", lang, len(ids), samplePlaceID, contains(ids, samplePlaceID))
		}
	}
	for _, keyword := range []string{sampleName, "Vườn Mẫu Tám Chín", "tam chin", sampleEnglish, sampleDistrict} {
		if got := store.keywordIDs(keyword, ""); contains(got, samplePlaceID) {
			t.Fatalf("a search for %q lists %s of the inactive release", keyword, samplePlaceID)
		}
	}
	if options := decodeFilterOptions(t, store.getFilterOptions("")); slices.Contains(options.Districts, sampleDistrict) {
		t.Fatalf("filter options list the district of the inactive release: %v", options.Districts)
	}
	store.expectProblem("district="+url.QueryEscape(sampleDistrict), http.StatusBadRequest, "invalid-place-query")

	// While it is active, the same place is listed: the checks above are
	// about the release, not about the place.
	store.activate(secondRelease)
	if got := store.keywordIDs(sampleName, ""); !contains(got, samplePlaceID) {
		t.Fatalf("%s is missing from its own release: %v", samplePlaceID, got)
	}
}

// TestActivatingAnotherReleaseNeverMixesReleasesInAResponse covers T02.6-E:
// releases switch while requests run, and every response names one release
// and carries only places of that release.
func TestActivatingAnotherReleaseNeverMixesReleasesInAResponse(t *testing.T) {
	store := newPlacesStore(t)
	base := store.seedHcmR1()
	store.publishRelease(withSamplePlace(t, base))

	const workers = 4
	stop := make(chan struct{})
	var group sync.WaitGroup
	failures := make(chan string, workers*8)
	var versions [2]int
	var counts sync.Mutex

	for worker := range workers {
		group.Add(1)
		go func() {
			defer group.Done()
			for i := 0; ; i++ {
				select {
				case <-stop:
					return
				default:
				}
				// The sample place is searched by name: it exists only in hcm-r2.
				var body struct {
					Release struct{ Version string }
					Items   []struct{ ID string }
				}
				response := store.getPlaces("q="+url.QueryEscape(sampleName), "")
				if response.Code != http.StatusOK {
					failures <- fmt.Sprintf("worker %d: status %d %s", worker, response.Code, response.Body.String())
					return
				}
				if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
					failures <- err.Error()
					return
				}
				found := len(body.Items) == 1 && body.Items[0].ID == samplePlaceID
				switch {
				case body.Release.Version == secondRelease && !found, body.Release.Version == releaseVersion1 && len(body.Items) != 0,
					body.Release.Version != secondRelease && body.Release.Version != releaseVersion1:
					failures <- fmt.Sprintf("a response names %q but lists %v", body.Release.Version, body.Items)
					return
				}
				// The filter options belong to one release too.
				options := store.getFilterOptions("")
				var listed struct {
					Release   struct{ Version string }
					Districts []string
				}
				if err := json.Unmarshal(options.Body.Bytes(), &listed); err != nil || options.Code != http.StatusOK {
					failures <- fmt.Sprintf("filter options: %d %s", options.Code, options.Body.String())
					return
				}
				if slices.Contains(listed.Districts, sampleDistrict) != (listed.Release.Version == secondRelease) {
					failures <- fmt.Sprintf("filter options name %q but list districts %v", listed.Release.Version, listed.Districts)
					return
				}
				counts.Lock()
				if body.Release.Version == secondRelease {
					versions[1]++
				} else {
					versions[0]++
				}
				counts.Unlock()
			}
		}()
	}

	deadline := time.Now().Add(3 * time.Second)
	for flips := 0; time.Now().Before(deadline); flips++ {
		store.activate([]string{releaseVersion1, secondRelease}[flips%2])
		time.Sleep(5 * time.Millisecond)
	}
	close(stop)
	group.Wait()
	close(failures)
	for failure := range failures {
		t.Fatal(failure)
	}
	if versions[0] == 0 || versions[1] == 0 {
		t.Fatalf("the run saw %d responses of hcm-r1 and %d of hcm-r2; it must observe both releases", versions[0], versions[1])
	}
}
