//go:build integration

package planningintegration

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/weather"
	"github.com/phatnguyen975/tripmind/backend/internal/bootstrap"
	"github.com/phatnguyen975/tripmind/backend/internal/dataimport"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

const (
	schedulesItem = "paths/planning/schedules.yaml"
	saveKey       = "save-key-linh-0001"
	// optionP001D1 is the spec's fixture add-on at p001, priced 25,000 VND.
	optionP001D1 = "p001-d1"
)

// saveRelease is hcm-r1 with the spec's fixture add-on p001-d1 and the add-on
// effect of p015-m2, so Linh's draft of the spec costs 90,000 VND: the default
// visit charge of p001 (60,000), p001-d1 (25,000), p015 free and p015-m2 (5,000).
func saveRelease() *release {
	spec := release1()
	spec.effects = map[string]string{"p002-m2": "covers_visit", optionP001D1: "add_on", "p015-m2": "add_on"}
	spec.edit = func(r *dataimport.Checked) {
		price := int64(25_000)
		r.Options = append(r.Options, dataimport.Option{ID: optionP001D1, PlaceID: "p001", Name: "Hướng dẫn viên", Kind: "service", Price: &price})
	}
	return &spec
}

// forecastOn is a forecast of the cell of the saturday, retrieved at the time
// given, with a low chance of rain at every hour of the day.
func forecastOn(retrieved time.Time) planning.CellForecast {
	rain := map[planning.LocalHour]int{}
	for hour := 6; hour <= 20; hour++ {
		rain[planning.LocalHour{Date: date(2026, time.December, 12), Hour: hour}] = 10
	}
	return planning.CellForecast{
		Provider: "open-meteo", RequestedLatitude: 10.8, RequestedLongitude: 106.7,
		GridLatitude: 10.78, GridLongitude: 106.7, RetrievedAt: retrieved, RainPercent: rain,
	}
}

var controlledNow = time.Date(2026, time.December, 7, 10, 0, 0, 0, ict)

// newSaveServer is the default server with the Save fixtures: the release with
// p001-d1 and a controlled forecast with little rain on the saturday.
func newSaveServer(t *testing.T) *startServer {
	t.Helper()
	return newConfiguredServer(t, serverConfig{
		published: true, now: at(2026, time.December, 7, 10, 0), release: saveRelease(),
		source: &forecasts{forecast: forecastOn(controlledNow)},
	})
}

// save sends POST /schedules as the account.
func (s *startServer) save(t *testing.T, account, key, body string, headers ...string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(http.MethodPost, "/schedules", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	if key != "" {
		request.Header.Set("Idempotency-Key", key)
	}
	if account != "" {
		raw, err := s.tokens.Issue(account, 1, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Authorization", "Bearer "+raw)
	}
	for _, header := range headers {
		name, value, _ := strings.Cut(header, ": ")
		request.Header.Set(name, value)
	}
	response := httptest.NewRecorder()
	s.router.ServeHTTP(response, request)
	return response
}

// reviewed is what Linh saw before pressing Save: the revisions and the
// estimate digest of the evaluation of the session.
type reviewed struct {
	session            string
	input, draft       int
	digest             string
	saveable           bool
	warnings           []map[string]any
	totalVnd           float64
	estimateOfFirstVnd float64
	// estimates are the participants' estimates by account.
	estimates map[string]float64
}

// review reads the evaluation of the session as Linh would.
func (s *startServer) review(t *testing.T, session string) reviewed {
	t.Helper()
	return s.reviewAs(t, linhID, session)
}

// reviewAs reads the evaluation of the creator's session as that creator.
func (s *startServer) reviewAs(t *testing.T, creator, session string) reviewed {
	t.Helper()
	response := s.send(t, http.MethodGet, "/planning-sessions/"+session+"/evaluation", creator)
	if response.Code != http.StatusOK {
		t.Fatalf("evaluation = %d %s", response.Code, response.Body.String())
	}
	body := decode(t, response)
	out := reviewed{
		session: session, input: int(body["inputRevision"].(float64)), draft: int(body["draftRevision"].(float64)),
		digest: body["estimateDigest"].(string), saveable: body["saveable"].(bool), totalVnd: body["totalVnd"].(float64),
	}
	for _, warning := range body["warnings"].([]any) {
		out.warnings = append(out.warnings, warning.(map[string]any))
	}
	out.estimates = map[string]float64{}
	for i, participant := range body["participants"].([]any) {
		row := participant.(map[string]any)
		if i == 0 {
			out.estimateOfFirstVnd = row["estimateVnd"].(float64)
		}
		out.estimates[row["participantId"].(string)] = row["estimateVnd"].(float64)
	}
	return out
}

func (r reviewed) body() string {
	return fmt.Sprintf(`{"sessionId":%q,"inputRevision":%d,"draftRevision":%d,"estimateDigest":%q}`, r.session, r.input, r.draft, r.digest)
}

func selecting(participant, option string) string {
	return `[{"participantId":"` + participant + `","optionIds":["` + option + `"]}]`
}

// linhsSpecDraft starts Linh's individual session of 2026-12-12 and 2026-12-13
// and gives it the draft of the spec: p001 with p001-d1, then p015 with p015-m2.
// It returns the session and the stop identities.
func (s *startServer) linhsSpecDraft(t *testing.T) (session, p001Stop, p015Stop string) {
	t.Helper()
	session = s.startSession(t)
	response := s.put(t, linhID, session, edit(1, saturday,
		stopJSON("", "p001", 540, 600, selecting(linhID, optionP001D1)),
		stopJSON("", "p015", 610, 660, selecting(linhID, "p015-m2"))))
	if response.Code != http.StatusOK {
		t.Fatalf("draft = %d %s", response.Code, response.Body.String())
	}
	stops := stopsOf(t, decode(t, response))
	return session, stops[0]["stopId"].(string), stops[1]["stopId"].(string)
}

func (s *startServer) countRows(query string, args ...any) int {
	s.t.Helper()
	var n int
	if err := s.conn.QueryRow(s.ctx, query, args...).Scan(&n); err != nil {
		s.t.Fatal(err)
	}
	return n
}

// FEAT-004-T05.2-AC-01: Linh saves the draft of the spec. The response is the
// accepted schedule, the session is saved and its draft can no longer change.
func TestSaveAnIndividualScheduleAndCloseTheSession(t *testing.T) {
	s := newSaveServer(t)
	session, _, _ := s.linhsSpecDraft(t)
	review := s.review(t, session)
	if !review.saveable || review.estimateOfFirstVnd != 90_000 {
		t.Fatalf("the draft is not the spec's: saveable %t, estimate %v", review.saveable, review.estimateOfFirstVnd)
	}

	response := s.save(t, linhID, saveKey, review.body())

	s.documentedAs(t, schedulesItem, "post", "201", response)
	body := decode(t, response)
	id, _ := body["scheduleId"].(string)
	if got := response.Header().Get("Location"); id == "" || got != "/schedules/"+id {
		t.Errorf("Location = %q, want /schedules/%s", got, id)
	}
	if body["scope"] != "individual" || body["mode"] != "manual" || body["group"] != nil || body["budgetStatus"] != nil {
		t.Errorf("scope, mode, group, budgetStatus = %v, %v, %v, %v", body["scope"], body["mode"], body["group"], body["budgetStatus"])
	}
	participants := body["participants"].([]any)
	if len(participants) != 1 || participants[0].(map[string]any)["participantId"] != linhID ||
		participants[0].(map[string]any)["displayName"] != "Linh" || participants[0].(map[string]any)["estimateVnd"] != float64(90_000) {
		t.Errorf("participants = %v, want Linh at 90000", participants)
	}
	if body["totalVnd"] != float64(90_000) || body["budgetAtAcceptanceVnd"] != float64(1_000_000) {
		t.Errorf("total %v, budget at acceptance %v, want 90000 and 1000000", body["totalVnd"], body["budgetAtAcceptanceVnd"])
	}

	reloaded := decode(t, s.send(t, http.MethodGet, "/planning-sessions/"+session, linhID))
	if reloaded["state"] != "saved" || reloaded["scheduleId"] != id {
		t.Errorf("session = state %v, scheduleId %v, want saved with %s", reloaded["state"], reloaded["scheduleId"], id)
	}
	closed := s.put(t, linhID, session, edit(review.draft, saturday, stopJSON("", "p001", 540, 600, "")))
	if closed.Code != http.StatusConflict || problemType(t, closed) != "planning-session-closed" || decode(t, closed)["state"] != "saved" {
		t.Errorf("edit of the saved draft = %d %s, want 409 planning-session-closed with state saved", closed.Code, closed.Body.String())
	}
}

// FEAT-004-T05.2-AC-02: the Save stores the schedule, its first revision, its
// participant, stops, options, calendar use and replay mapping, and one event.
func TestSaveStoresEveryRowOfTheAcceptedSchedule(t *testing.T) {
	s := newSaveServer(t)
	session, p001Stop, p015Stop := s.linhsSpecDraft(t)
	review := s.review(t, session)

	response := s.save(t, linhID, saveKey, review.body())
	if response.Code != http.StatusCreated {
		t.Fatalf("save = %d %s", response.Code, response.Body.String())
	}
	body := decode(t, response)
	id := body["scheduleId"].(string)
	savedAt, err := time.Parse(time.RFC3339Nano, body["savedAt"].(string))
	if err != nil {
		t.Fatal(err)
	}

	var groupID *string
	var revisionNo int
	var createdAt time.Time
	if err := s.conn.QueryRow(s.ctx, `SELECT group_id::text, current_revision_no, created_at FROM schedules WHERE id = $1`, id).Scan(&groupID, &revisionNo, &createdAt); err != nil {
		t.Fatalf("schedule row: %v", err)
	}
	if groupID != nil || revisionNo != 1 || !createdAt.Equal(savedAt) {
		t.Errorf("schedule = group %v, revision %d, created %s; want no group, 1 and the response's savedAt %s", groupID, revisionNo, createdAt, savedAt)
	}
	if n := s.countRows(`SELECT count(*) FROM schedules`); n != 1 {
		t.Errorf("schedules = %d, want 1", n)
	}

	var acceptedBy, origin, releaseVersion string
	var windows, warnings, weatherEvidence []byte
	var budget int64
	if err := s.conn.QueryRow(s.ctx, `SELECT r.accepted_by::text, c.version, r.origin_place_id, r.day_windows, r.budget_vnd, r.warnings, r.weather_evidence
		FROM schedule_revisions r JOIN checked_releases c ON c.id = r.checked_release_id WHERE r.schedule_id = $1 AND r.revision_no = 1`, id).
		Scan(&acceptedBy, &releaseVersion, &origin, &windows, &budget, &warnings, &weatherEvidence); err != nil {
		t.Fatalf("revision row: %v", err)
	}
	if acceptedBy != linhID || releaseVersion != "hcm-r1" || origin != "p017" || budget != 1_000_000 {
		t.Errorf("revision = accepted by %s, release %s, origin %s, budget %d", acceptedBy, releaseVersion, origin, budget)
	}
	wantWindows := `[{"date":"2026-12-12","opensAtMinute":480,"closesAtMinute":1260},{"date":"2026-12-13","opensAtMinute":480,"closesAtMinute":1260}]`
	assertJSON(t, "day_windows", windows, wantWindows)
	var stored []map[string]any
	if err := json.Unmarshal(warnings, &stored); err != nil {
		t.Fatal(err)
	}
	if len(stored) != len(review.warnings) {
		t.Errorf("stored warnings = %v, want the %d the evaluation reported: %v", stored, len(review.warnings), review.warnings)
	}
	assertWeatherEvidence(t, weatherEvidence, "p015", controlledNow.UTC())

	var participantRows int
	var estimate int64
	var capVnd *int64
	if err := s.conn.QueryRow(s.ctx, `SELECT count(*) OVER (), estimated_spend_vnd, personal_cap_vnd FROM schedule_participants WHERE schedule_id = $1 AND revision_no = 1 AND account_id = $2`,
		id, linhID).Scan(&participantRows, &estimate, &capVnd); err != nil {
		t.Fatalf("participant row: %v", err)
	}
	if participantRows != 1 || estimate != 90_000 || capVnd != nil {
		t.Errorf("participants = %d row, estimate %d, cap %v; want one row for Linh at 90000 with no cap", participantRows, estimate, capVnd)
	}

	rows, err := s.conn.Query(s.ctx, `SELECT stop_id::text, position, place_id FROM schedule_stops WHERE schedule_id = $1 AND revision_no = 1 ORDER BY position`, id)
	if err != nil {
		t.Fatal(err)
	}
	var stops []string
	for rows.Next() {
		var stop, place string
		var position int
		if err := rows.Scan(&stop, &position, &place); err != nil {
			t.Fatal(err)
		}
		stops = append(stops, fmt.Sprintf("%d:%s:%s", position, stop, place))
	}
	rows.Close()
	if want := []string{"1:" + p001Stop + ":p001", "2:" + p015Stop + ":p015"}; !reflect.DeepEqual(stops, want) {
		t.Errorf("stops = %v, want %v", stops, want)
	}
	if n := s.countRows(`SELECT count(*) FROM schedule_stop_options WHERE schedule_id = $1 AND account_id = $2 AND ((stop_id = $3 AND option_id = 'p001-d1') OR (stop_id = $4 AND option_id = 'p015-m2'))`,
		id, linhID, p001Stop, p015Stop); n != 2 {
		t.Errorf("option rows = %d, want the two selected options", n)
	}
	if n := s.countRows(`SELECT count(*) FROM schedule_stop_options WHERE schedule_id = $1`, id); n != 2 {
		t.Errorf("all option rows = %d, want 2", n)
	}
	if n := s.countRows(`SELECT count(*) FROM planning_calendar_uses WHERE schedule_id = $1 AND revision_no = 1 AND calendar_year = 2026`, id); n != 1 {
		t.Errorf("calendar uses for 2026 = %d, want 1", n)
	}
	if n := s.countRows(`SELECT count(*) FROM planning_calendar_uses WHERE schedule_id = $1`, id); n != 1 {
		t.Errorf("calendar uses = %d, want only 2026", n)
	}

	var digest []byte
	if err := s.conn.QueryRow(s.ctx, `SELECT request_digest FROM schedule_save_requests WHERE actor_id = $1 AND save_key = $2 AND schedule_id = $3 AND revision_no = 1`,
		linhID, saveKey, id).Scan(&digest); err != nil {
		t.Fatalf("replay row: %v", err)
	}
	want := planning.SaveSubmission{SessionID: session, InputRevision: int64(review.input), DraftRevision: int64(review.draft), EstimateDigest: review.digest}.RequestDigest()
	if !reflect.DeepEqual(digest, want[:]) {
		t.Errorf("request digest = %x, want %x", digest, want)
	}

	var inputRevision, draftRevision int
	var detail string
	if err := s.conn.QueryRow(s.ctx, `SELECT input_revision, draft_revision, detail::text FROM planning_events WHERE session_id = $1 AND kind = 'save_accepted'`, session).
		Scan(&inputRevision, &draftRevision, &detail); err != nil {
		t.Fatalf("save_accepted event: %v", err)
	}
	if inputRevision != review.input || draftRevision != review.draft {
		t.Errorf("event revisions = %d and %d, want %d and %d", inputRevision, draftRevision, review.input, review.draft)
	}
	for _, private := range []string{"Linh", "@", "cap", "linh"} {
		if strings.Contains(detail, private) {
			t.Errorf("event detail %s holds %q", detail, private)
		}
	}
	if n := s.countRows(`SELECT count(*) FROM planning_events WHERE session_id = $1 AND kind = 'save_accepted'`, session); n != 1 {
		t.Errorf("save_accepted events = %d, want 1", n)
	}
}

func assertJSON(t *testing.T, what string, got []byte, want string) {
	t.Helper()
	var a, b any
	if err := json.Unmarshal(got, &a); err != nil {
		t.Fatalf("%s: %v", what, err)
	}
	if err := json.Unmarshal([]byte(want), &b); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(a, b) {
		t.Errorf("%s = %s, want %s", what, got, want)
	}
}

// assertWeatherEvidence checks the forecast evidence the controlled source gave
// for one place: provider, requested and grid coordinates, retrieval time and
// the probability of the hour of the stop.
func assertWeatherEvidence(t *testing.T, raw []byte, place string, retrieved time.Time) {
	t.Helper()
	var evidence struct {
		Places []struct {
			PlaceID   string `json:"placeId"`
			Available bool   `json:"available"`
			Provider  string `json:"provider"`
			Requested struct{ Latitude, Longitude float64 }
			Grid      struct{ Latitude, Longitude float64 }
			Retrieved time.Time `json:"retrievedAt"`
			Hours     []struct {
				Date        string `json:"date"`
				Hour        int    `json:"hour"`
				RainPercent *int   `json:"rainPercent"`
			} `json:"hours"`
		} `json:"places"`
	}
	if err := json.Unmarshal(raw, &evidence); err != nil {
		t.Fatalf("weather evidence %s: %v", raw, err)
	}
	if len(evidence.Places) != 1 || evidence.Places[0].PlaceID != place {
		t.Fatalf("weather evidence = %s, want the forecast of %s alone", raw, place)
	}
	got := evidence.Places[0]
	if !got.Available || got.Provider != "open-meteo" || got.Requested.Latitude != 10.8 || got.Requested.Longitude != 106.7 ||
		got.Grid.Latitude != 10.78 || got.Grid.Longitude != 106.7 || !got.Retrieved.Equal(retrieved) {
		t.Errorf("weather evidence = %+v, want open-meteo, requested 10.8/106.7, grid 10.78/106.7 retrieved %s", got, retrieved)
	}
	found := false
	for _, hour := range got.Hours {
		if hour.Date == "2026-12-12" && hour.Hour == 10 && hour.RainPercent != nil && *hour.RainPercent == 10 {
			found = true
		}
	}
	if !found {
		t.Errorf("weather hours = %+v, want 2026-12-12 hour 10 at 10%%", got.Hours)
	}
}

// FEAT-004-T05.2-AC-04 (probe P8 through the backend): a stop that starts at
// minute 1440 of the trip date is stored on the next civil day and comes back
// under the trip date with the same minute.
func TestSaveKeepsAStopPastMidnightUnderItsTripDate(t *testing.T) {
	s := newSaveServer(t)
	started := s.post(t, linhID, "application/json",
		startBody(`[{"date":"2026-12-31","opensAtMinute":1080,"closesAtMinute":1560}]`, budget))
	if started.Code != http.StatusCreated {
		t.Fatalf("start = %d %s", started.Code, started.Body.String())
	}
	session := decode(t, started)["sessionId"].(string)
	if put := s.put(t, linhID, session, edit(1, "2026-12-31", stopJSON("", "p017", 1440, 1500, ""))); put.Code != http.StatusOK {
		t.Fatalf("draft = %d %s", put.Code, put.Body.String())
	}
	review := s.review(t, session)
	if !review.saveable {
		t.Fatalf("the draft is not saveable: %v", review.warnings)
	}

	response := s.save(t, linhID, saveKey, review.body())

	s.documentedAs(t, schedulesItem, "post", "201", response)
	body := decode(t, response)
	days := body["itinerary"].([]any)
	stop := days[0].(map[string]any)["stops"].([]any)[0].(map[string]any)
	if days[0].(map[string]any)["date"] != "2026-12-31" || stop["startMinute"] != float64(1440) || stop["endMinute"] != float64(1500) {
		t.Errorf("itinerary = %v, want the stop at 1440 to 1500 under 2026-12-31", body["itinerary"])
	}
	var startsAt time.Time
	if err := s.conn.QueryRow(s.ctx, `SELECT starts_at FROM schedule_stops WHERE schedule_id = $1`, body["scheduleId"]).Scan(&startsAt); err != nil {
		t.Fatal(err)
	}
	if want := time.Date(2026, time.December, 31, 17, 0, 0, 0, time.UTC); !startsAt.Equal(want) {
		t.Errorf("starts_at = %s, want %s", startsAt.UTC(), want)
	}
	rows, err := s.conn.Query(s.ctx, `SELECT calendar_year FROM planning_calendar_uses WHERE schedule_id = $1 ORDER BY calendar_year`, body["scheduleId"])
	if err != nil {
		t.Fatal(err)
	}
	var years []int
	for rows.Next() {
		var year int
		if err := rows.Scan(&year); err != nil {
			t.Fatal(err)
		}
		years = append(years, year)
	}
	rows.Close()
	if want := []int{2026, 2027}; !reflect.DeepEqual(years, want) {
		t.Errorf("calendar years = %v, want %v", years, want)
	}
}

// FEAT-004-T05.2-AC-05: a forecast that cannot be retrieved does not stop the
// Save. The warning is stored and returned in the language of the request.
func TestSaveAcceptsAScheduleWhoseForecastIsUnavailable(t *testing.T) {
	s := newConfiguredServer(t, serverConfig{
		published: true, now: at(2026, time.December, 7, 10, 0), release: saveRelease(),
		source: &forecasts{err: errors.New("the forecast provider is down")},
	})
	type warning struct{ code, message, date, stop string }
	saved := func(key string, headers ...string) (warning, string) {
		t.Helper()
		session, _, p015Stop := s.linhsSpecDraft(t)
		response := s.save(t, linhID, key, s.review(t, session).body(), headers...)
		s.documentedAs(t, schedulesItem, "post", "201", response)
		for _, entry := range decode(t, response)["warnings"].([]any) {
			w := entry.(map[string]any)
			if w["code"] == "forecastUnavailable" {
				if w["stopId"] != p015Stop {
					t.Errorf("warning stop = %v, want the p015 stop %s", w["stopId"], p015Stop)
				}
				return warning{"forecastUnavailable", w["message"].(string), w["date"].(string), w["stopId"].(string)}, p015Stop
			}
		}
		t.Fatalf("no forecastUnavailable warning in %s", response.Body.String())
		return warning{}, ""
	}

	vietnamese, _ := saved("save-key-linh-0002")
	english, _ := saved("save-key-linh-0003", "Accept-Language: en")

	if vietnamese.date != "2026-12-12" || english.date != "2026-12-12" {
		t.Errorf("warning dates = %s and %s, want 2026-12-12", vietnamese.date, english.date)
	}
	if !strings.HasPrefix(vietnamese.message, "Chưa có dự báo mưa") {
		t.Errorf("message without Accept-Language = %q, want Vietnamese", vietnamese.message)
	}
	if !strings.HasPrefix(english.message, "No rain forecast is available") {
		t.Errorf("message with Accept-Language en = %q, want English", english.message)
	}
	if n := s.countRows(`SELECT count(*) FROM schedule_revisions WHERE warnings @> '[{"code":"forecastUnavailable"}]'::jsonb`); n != 2 {
		t.Errorf("stored forecastUnavailable warnings on %d revisions, want 2", n)
	}
}

// movableClock is a clock a test moves between requests.
type movableClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *movableClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *movableClock) Set(now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = now
}

// openMeteo is a provider stub that counts the requests it answers.
type openMeteo struct {
	*httptest.Server
	requests atomic.Int32
}

func newOpenMeteo(t *testing.T) *openMeteo {
	t.Helper()
	stub := &openMeteo{}
	stub.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		stub.requests.Add(1)
		var stamps, values []string
		for hour := 7; hour <= 21; hour++ {
			stamps = append(stamps, fmt.Sprintf("%q", fmt.Sprintf("2026-12-12T%02d:00", hour)))
			values = append(values, "10")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"latitude":10.78,"longitude":106.7,"timezone":"Asia/Ho_Chi_Minh","hourly":{"time":[%s],"precipitation_probability":[%s]}}`,
			strings.Join(stamps, ","), strings.Join(values, ","))
	}))
	t.Cleanup(stub.Close)
	return stub
}

// FEAT-004-T05.2-AC-06: a forecast cached 30 minutes before the Save is used
// as it is, and one cached 61 minutes before is refreshed before the
// transaction, so the evidence carries the Save's own clock time.
func TestSaveRefreshesAForecastOlderThanSixtyMinutesBeforeTheTransaction(t *testing.T) {
	saveAt := controlledNow
	for _, tc := range []struct {
		name         string
		cachedBefore time.Duration
		wantRequests int32
		wantEvidence time.Time
	}{
		{"cached 30 minutes before", 30 * time.Minute, 1, saveAt.Add(-30 * time.Minute)},
		{"cached 61 minutes before", 61 * time.Minute, 2, saveAt},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stub := newOpenMeteo(t)
			clock := &movableClock{now: saveAt.Add(-tc.cachedBefore)}
			client := weather.NewClient(weather.Config{BaseURL: stub.URL, Now: clock.Now})
			var requestsWhenLocked atomic.Int32
			s := newConfiguredServer(t, serverConfig{
				published: true, now: clock.Now, release: saveRelease(), source: bootstrap.PlanningForecasts(client),
				hook: func(_ context.Context, point postgres.SavePoint) error {
					if point == postgres.SavePointAfterLocks {
						requestsWhenLocked.Store(stub.requests.Load())
					}
					return nil
				},
			})
			session, _, _ := s.linhsSpecDraft(t)
			review := s.review(t, session) // reads the forecast and caches it
			if got := stub.requests.Load(); got != 1 {
				t.Fatalf("the evaluation made %d forecast requests, want 1", got)
			}
			clock.Set(saveAt)

			response := s.save(t, linhID, saveKey, review.body())

			if response.Code != http.StatusCreated {
				t.Fatalf("save = %d %s", response.Code, response.Body.String())
			}
			if got := stub.requests.Load(); got != tc.wantRequests {
				t.Errorf("forecast requests after the Save = %d, want %d", got, tc.wantRequests)
			}
			if got := requestsWhenLocked.Load(); got != tc.wantRequests {
				t.Errorf("forecast requests when the Save held its locks = %d, want %d: the refresh belongs before the transaction", got, tc.wantRequests)
			}
			var evidence []byte
			if err := s.conn.QueryRow(s.ctx, `SELECT weather_evidence FROM schedule_revisions`).Scan(&evidence); err != nil {
				t.Fatal(err)
			}
			assertWeatherEvidenceRetrieved(t, evidence, tc.wantEvidence)
		})
	}
}

func assertWeatherEvidenceRetrieved(t *testing.T, raw []byte, want time.Time) {
	t.Helper()
	var evidence struct {
		Places []struct {
			Retrieved time.Time `json:"retrievedAt"`
		} `json:"places"`
	}
	if err := json.Unmarshal(raw, &evidence); err != nil || len(evidence.Places) != 1 {
		t.Fatalf("weather evidence %s: %v", raw, err)
	}
	if got := evidence.Places[0].Retrieved; !got.Equal(want) {
		t.Errorf("evidence retrieved at %s, want %s", got, want)
	}
}

// FEAT-004-T05.2-AC-07 (probe P7 through the backend): when the replay mapping
// cannot be written, nothing of the Save remains, and the same key saves once
// the fault is gone.
func TestSaveLeavesNothingWhenTheReplayMappingFails(t *testing.T) {
	var fail atomic.Bool
	fail.Store(true)
	s := newConfiguredServer(t, serverConfig{
		published: true, now: at(2026, time.December, 7, 10, 0), release: saveRelease(),
		source: &forecasts{forecast: forecastOn(controlledNow)},
		hook: func(_ context.Context, point postgres.SavePoint) error {
			if point == postgres.SavePointBeforeReplayMapping && fail.Load() {
				return errors.New("injected: the replay mapping cannot be written")
			}
			return nil
		},
	})
	session, _, _ := s.linhsSpecDraft(t)
	review := s.review(t, session)
	revisionsBefore, _ := s.storedDraft(session)

	failed := s.save(t, linhID, saveKey, review.body())

	if failed.Code != http.StatusInternalServerError {
		t.Fatalf("save with the fault = %d %s, want 500", failed.Code, failed.Body.String())
	}
	for _, table := range []string{"schedules", "schedule_revisions", "schedule_participants", "schedule_stops", "schedule_stop_options", "planning_calendar_uses", "schedule_save_requests"} {
		if n := s.countRows(`SELECT count(*) FROM ` + table); n != 0 {
			t.Errorf("%s holds %d rows after the failed Save, want none", table, n)
		}
	}
	var state string
	var inputRevision, draftRevision int
	if err := s.conn.QueryRow(s.ctx, `SELECT state, input_revision, draft_revision FROM planning_sessions WHERE id = $1`, session).Scan(&state, &inputRevision, &draftRevision); err != nil {
		t.Fatal(err)
	}
	if state != "open" || inputRevision != review.input || draftRevision != review.draft {
		t.Errorf("session = %s at %d and %d, want open at %d and %d", state, inputRevision, draftRevision, review.input, review.draft)
	}
	if after, _ := s.storedDraft(session); after != revisionsBefore {
		t.Errorf("the draft changed: %s", after)
	}
	if n := s.countRows(`SELECT count(*) FROM planning_events WHERE kind = 'save_accepted'`); n != 0 {
		t.Errorf("save_accepted events = %d, want none", n)
	}

	fail.Store(false)
	retried := s.save(t, linhID, saveKey, review.body())
	s.documentedAs(t, schedulesItem, "post", "201", retried)
}

// assertNothingSaved checks that a refused Save left the session open at the
// revisions that were reviewed and stored no schedule, replay mapping or event.
func (s *startServer) assertNothingSaved(t *testing.T, review reviewed) {
	t.Helper()
	for _, table := range []string{"schedules", "schedule_revisions", "schedule_participants", "schedule_stops", "schedule_stop_options", "planning_calendar_uses", "schedule_save_requests"} {
		if n := s.countRows(`SELECT count(*) FROM ` + table); n != 0 {
			t.Errorf("%s holds %d rows after the refused Save, want none", table, n)
		}
	}
	var state string
	var inputRevision, draftRevision int
	if err := s.conn.QueryRow(s.ctx, `SELECT state, input_revision, draft_revision FROM planning_sessions WHERE id = $1`, review.session).Scan(&state, &inputRevision, &draftRevision); err != nil {
		t.Fatal(err)
	}
	if state != "open" || inputRevision != review.input || draftRevision != review.draft {
		t.Errorf("session = %s at %d and %d, want open at %d and %d", state, inputRevision, draftRevision, review.input, review.draft)
	}
	if n := s.countRows(`SELECT count(*) FROM planning_events WHERE kind = 'save_accepted'`); n != 0 {
		t.Errorf("save_accepted events = %d, want none", n)
	}
}

// FEAT-004-T05.2: the transaction checks the revisions against the session it
// locked, so a submission reviewed on an older draft saves nothing.
func TestSaveRefusesARevisionThatIsNoLongerCurrent(t *testing.T) {
	s := newSaveServer(t)
	session, _, _ := s.linhsSpecDraft(t)
	review := s.review(t, session)
	stale := review
	stale.draft--

	response := s.save(t, linhID, saveKey, stale.body())

	if response.Code < 400 {
		t.Fatalf("save of a stale draft revision = %d %s, want a refusal", response.Code, response.Body.String())
	}
	s.assertNothingSaved(t, review)
}

// FEAT-004-T05.2: a draft that breaks a rule is not saved, whatever digest the
// creator reviewed.
func TestSaveRefusesADraftThatBreaksARule(t *testing.T) {
	s := newSaveServer(t)
	session := s.startSession(t)
	// p015 is closed from 11:00 to 14:00 on a saturday.
	if put := s.put(t, linhID, session, edit(1, saturday, stopJSON("", "p015", 700, 760, ""))); put.Code != http.StatusOK {
		t.Fatalf("draft = %d %s", put.Code, put.Body.String())
	}
	review := s.review(t, session)
	if review.saveable {
		t.Fatalf("the draft is saveable; it was meant to break a rule")
	}

	response := s.save(t, linhID, saveKey, review.body())

	if response.Code < 400 {
		t.Fatalf("save of a draft with violations = %d %s, want a refusal", response.Code, response.Body.String())
	}
	s.assertNothingSaved(t, review)
}

// FEAT-004-T05.2: an estimate digest that is not the one the backend
// calculates now is refused, so the creator only saves what they reviewed.
func TestSaveRefusesAnEstimateDigestThatDiffers(t *testing.T) {
	s := newSaveServer(t)
	session, _, _ := s.linhsSpecDraft(t)
	review := s.review(t, session)
	other := review
	other.digest = "e1.not-the-reviewed-estimate"

	response := s.save(t, linhID, saveKey, other.body())

	if response.Code < 400 {
		t.Fatalf("save with another estimate digest = %d %s, want a refusal", response.Code, response.Body.String())
	}
	s.assertNothingSaved(t, review)
}
