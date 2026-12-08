//go:build integration

package planningintegration

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/dataimport"
)

const (
	draftItem = "paths/planning/draft.yaml"
	saturday  = "2026-12-12"
)

// put sends PUT /planning-sessions/{id}/draft as the account.
func (s *startServer) put(t *testing.T, account, id, body string, headers ...string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(http.MethodPut, "/planning-sessions/"+id+"/draft", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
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

// edit is the body of a draft edit of the date with the stops' JSON.
func edit(revision int, date string, stops ...string) string {
	return `{"draftRevision":` + itoa(revision) + `,"itinerary":[{"date":"` + date + `","stops":[` + strings.Join(stops, ",") + `]}]}`
}

func itoa(n int) string { raw, _ := json.Marshal(n); return string(raw) }

func stopJSON(id, place string, start, end int, selections string) string {
	text := `{"placeId":"` + place + `","startMinute":` + itoa(start) + `,"endMinute":` + itoa(end)
	if id != "" {
		text += `,"stopId":"` + id + `"`
	}
	if selections != "" {
		text += `,"selections":` + selections
	}
	return text + `}`
}

// startSession starts Linh's individual session of 2026-12-12 and 2026-12-13
// through the HTTP route, so it holds its start event, and returns its ID.
func (s *startServer) startSession(t *testing.T) string {
	t.Helper()
	response := s.post(t, linhID, "application/json", startBody(twoDays, budget))
	if response.Code != http.StatusCreated {
		t.Fatalf("start = %d %s", response.Code, response.Body.String())
	}
	return decode(t, response)["sessionId"].(string)
}

// storedDraft returns the stored draft document and its revision.
func (s *startServer) storedDraft(id string) (string, int) {
	s.t.Helper()
	var draft string
	var revision int
	if err := s.conn.QueryRow(s.ctx, `SELECT draft::text, draft_revision FROM planning_sessions WHERE id = $1`, id).Scan(&draft, &revision); err != nil {
		s.t.Fatal(err)
	}
	return draft, revision
}

func stopsOf(t *testing.T, body map[string]any) []map[string]any {
	t.Helper()
	var stops []map[string]any
	for _, day := range body["draft"].(map[string]any)["itinerary"].([]any) {
		for _, stop := range day.(map[string]any)["stops"].([]any) {
			stops = append(stops, stop.(map[string]any))
		}
	}
	return stops
}

// FEAT-004-T04.8-AC-01: a stop added without an identity gets one from the
// server, an edit is stored before the response and survives a reload, and
// moving the stop keeps its identity.
func TestPutDraftStoresTheEditAndKeepsAMovedStopsIdentity(t *testing.T) {
	s := newStartServer(t)
	id := s.startSession(t)

	response := s.put(t, linhID, id, edit(1, saturday, stopJSON("", "p001", 540, 630, "")))
	s.documentedAs(t, draftItem, "put", "200", response)
	body := decode(t, response)
	stops := stopsOf(t, body)
	if body["draft"].(map[string]any)["draftRevision"] != float64(2) || body["inputRevision"] != float64(1) || len(stops) != 1 {
		t.Fatalf("session = %#v", body)
	}
	stopID, _ := stops[0]["stopId"].(string)
	if stopID == "" || stops[0]["place"].(map[string]any)["placeId"] != "p001" || stops[0]["startMinute"] != float64(540) {
		t.Fatalf("stop = %#v", stops[0])
	}
	if body["updatedAt"] != "2026-12-07T03:00:00Z" || body["evaluationStatus"] != "available" {
		t.Errorf("updatedAt %v, status %v", body["updatedAt"], body["evaluationStatus"])
	}

	response = s.put(t, linhID, id, edit(2, saturday, stopJSON(stopID, "p001", 570, 660, "")))
	s.documentedAs(t, draftItem, "put", "200", response)
	body = decode(t, response)
	if stops = stopsOf(t, body); body["draft"].(map[string]any)["draftRevision"] != float64(3) || len(stops) != 1 || stops[0]["stopId"] != stopID {
		t.Fatalf("after the move: %#v", body)
	}

	reload := s.send(t, http.MethodGet, "/planning-sessions/"+id, linhID)
	s.documentedAs(t, sessionItem, "get", "200", reload)
	if stops = stopsOf(t, decode(t, reload)); len(stops) != 1 || stops[0]["stopId"] != stopID || stops[0]["startMinute"] != float64(570) || stops[0]["endMinute"] != float64(660) {
		t.Errorf("reloaded stops = %#v, want the stop at 570 to 660", stops)
	}
	if draft, revision := s.storedDraft(id); revision != 3 || !strings.Contains(draft, stopID) {
		t.Errorf("stored draft %s at revision %d", draft, revision)
	}
}

// FEAT-004-T04.8-AC-02: a stale revision is a 409 with the current revision of
// the inputs and the unchanged draft.
func TestPutDraftRefusesAStaleRevision(t *testing.T) {
	s := newStartServer(t)
	s.insert(sessionRow{id: readOne, updated: "2026-12-06 03:00:00+00", inputRevision: 3, draftRevision: 5, draft: stoppedDraft})
	before, _ := s.storedDraft(readOne)

	response := s.put(t, linhID, readOne, edit(4, saturday, stopJSON("", "p015", 700, 760, "")))

	s.documentedAs(t, draftItem, "put", "409", response)
	body := decode(t, response)
	if problemType(t, response) != "planning-revision-stale" || body["currentInputRevision"] != float64(3) {
		t.Fatalf("problem = %#v", body)
	}
	current := body["currentDraft"].(map[string]any)
	days := current["itinerary"].([]any)
	if current["draftRevision"] != float64(5) || len(days) != 1 || days[0].(map[string]any)["stops"].([]any)[0].(map[string]any)["stopId"] != stopP001 {
		t.Errorf("currentDraft = %#v, want revision 5 with the stored stop", current)
	}
	if after, revision := s.storedDraft(readOne); after != before || revision != 5 {
		t.Errorf("stored draft changed: %s at revision %d", after, revision)
	}
}

// FEAT-004-T04.8-AC-02: of two concurrent edits on one revision one is stored
// and one is stale, and the stored draft is the winner's.
func TestConcurrentDraftEditsLeaveOneWinner(t *testing.T) {
	s := newStartServer(t)
	id := s.startSession(t)
	bodies := map[string]string{
		"p001": edit(1, saturday, stopJSON("", "p001", 540, 630, "")),
		"p015": edit(1, saturday, stopJSON("", "p015", 660, 720, "")),
	}
	responses := map[string]*httptest.ResponseRecorder{}
	var wg sync.WaitGroup
	var mu sync.Mutex
	start := make(chan struct{})
	for place, body := range bodies {
		wg.Go(func() {
			<-start
			response := s.put(t, linhID, id, body)
			mu.Lock()
			responses[place] = response
			mu.Unlock()
		})
	}
	close(start)
	wg.Wait()

	var winner string
	statuses := map[int]int{}
	for place, response := range responses {
		statuses[response.Code]++
		if response.Code == http.StatusOK {
			winner = place
		}
	}
	if statuses[http.StatusOK] != 1 || statuses[http.StatusConflict] != 1 {
		t.Fatalf("statuses = %v, want one 200 and one 409", statuses)
	}
	draft, revision := s.storedDraft(id)
	if revision != 2 || !strings.Contains(draft, `"`+winner+`"`) {
		t.Errorf("stored draft %s at revision %d, want the winner's %s at revision 2", draft, revision, winner)
	}
	if events := s.countWhere("planning_events", "session_id = '"+id+"' AND kind = 'draft_edited'"); events != 1 {
		t.Errorf("draft_edited events = %d, want exactly one", events)
	}
}

func (s *startServer) countWhere(table, where string) int {
	s.t.Helper()
	var n int
	if err := s.conn.QueryRow(s.ctx, "SELECT count(*) FROM "+table+" WHERE "+where).Scan(&n); err != nil {
		s.t.Fatal(err)
	}
	return n
}

// FEAT-004-T04.8-AC-03: a stop sent with a different place gets a new identity
// and no selections, and a stop left out is removed.
func TestPutDraftRenewsTheIdentityOfAStopWhosePlaceChanges(t *testing.T) {
	s := newStartServer(t)
	draft := `{"v":1,"itinerary":[{"date":"2026-12-12","stops":[` +
		`{"stopId":"` + stopP001 + `","placeId":"p001","startMinute":540,"endMinute":630,"selections":[]},` +
		`{"stopId":"` + stopP002 + `","placeId":"p002","startMinute":700,"endMinute":760,"selections":[{"participantId":"` + linhID + `","optionIds":["p002-m2"]}]}]}]}`
	s.insert(sessionRow{id: readOne, updated: "2026-12-06 03:00:00+00", inputRevision: 1, draftRevision: 2, draft: draft})

	response := s.put(t, linhID, readOne, edit(2, saturday,
		stopJSON(stopP002, "p002", 700, 760, `[{"participantId":"`+linhID+`","optionIds":["p002-m2"]}]`), stopJSON(stopP001, "p015", 800, 830, "")))
	s.documentedAs(t, draftItem, "put", "200", response)
	stops := stopsOf(t, decode(t, response))
	if len(stops) != 2 || stops[0]["stopId"] != stopP002 || len(stops[0]["selections"].([]any)) != 1 {
		t.Fatalf("stops = %#v, want the moved p002 stop with its selection first", stops)
	}
	if stops[1]["stopId"] == stopP001 || stops[1]["place"].(map[string]any)["placeId"] != "p015" || len(stops[1]["selections"].([]any)) != 0 {
		t.Errorf("replaced stop = %#v, want a new identity at p015 with no selections", stops[1])
	}

	response = s.put(t, linhID, readOne, edit(3, saturday, stopJSON(stops[1]["stopId"].(string), "p015", 800, 830, "")))
	s.documentedAs(t, draftItem, "put", "200", response)
	if stops = stopsOf(t, decode(t, response)); len(stops) != 1 || stops[0]["place"].(map[string]any)["placeId"] != "p015" {
		t.Errorf("stops = %#v, want only the p015 stop: p002 was left out", stops)
	}
}

// FEAT-004-T04.8-AC-04: a draft that breaks planning rules is stored and the
// evaluation reports them. The messages follow Accept-Language, and the codes
// and fields are the same in every language.
func TestPutDraftStoresRuleBreakingDraftsAndTranslatesTheMessages(t *testing.T) {
	s := newStartServer(t)
	id := s.startSession(t)
	closed := edit(1, saturday, stopJSON("", "p002", 660, 720, ""))

	type reported struct{ code, message string }
	byHeader := map[string][]reported{}
	var codes [][]string
	revision := 1
	for _, header := range []string{"", "Accept-Language: vi", "Accept-Language: fr", "Accept-Language: en;q=0", "Accept-Language: ;;;q=x", "Accept-Language: en", "Accept-Language: en-US"} {
		body := strings.Replace(closed, `"draftRevision":1`, `"draftRevision":`+itoa(revision), 1)
		var response *httptest.ResponseRecorder
		if header == "" {
			response = s.put(t, linhID, id, body)
		} else {
			response = s.put(t, linhID, id, body, header)
		}
		s.documentedAs(t, draftItem, "put", "200", response)
		revision++
		var codesHere []string
		for _, violation := range decode(t, response)["evaluation"].(map[string]any)["violations"].([]any) {
			item := violation.(map[string]any)
			byHeader[header] = append(byHeader[header], reported{item["code"].(string), item["message"].(string)})
			codesHere = append(codesHere, item["code"].(string))
		}
		codes = append(codes, codesHere)
	}
	if !slices.Contains(codes[0], "openingPeriod") {
		t.Fatalf("violations = %v, want openingPeriod: p002 is closed from 11:30 to 13:00", codes[0])
	}
	for _, header := range []string{"Accept-Language: vi", "Accept-Language: fr", "Accept-Language: en;q=0", "Accept-Language: ;;;q=x"} {
		if !slices.Equal(byHeader[header], byHeader[""]) {
			t.Errorf("%q: messages %v, want the Vietnamese ones of no header %v", header, byHeader[header], byHeader[""])
		}
	}
	if !slices.Equal(byHeader["Accept-Language: en"], byHeader["Accept-Language: en-US"]) || slices.Equal(byHeader["Accept-Language: en"], byHeader[""]) {
		t.Errorf("English messages %v and %v, want them equal and different from the Vietnamese %v", byHeader["Accept-Language: en"], byHeader["Accept-Language: en-US"], byHeader[""])
	}
	for _, list := range codes[1:] {
		if !slices.Equal(list, codes[0]) {
			t.Errorf("codes %v differ from %v between languages", list, codes[0])
		}
	}

	for _, c := range []struct {
		name string
		body func(revision int) string
	}{
		{"out of order", func(r int) string {
			return edit(r, saturday, stopJSON("", "p001", 700, 760, ""), stopJSON("", "p015", 540, 570, ""))
		}},
		{"overlapping", func(r int) string {
			return edit(r, saturday, stopJSON("", "p001", 540, 700, ""), stopJSON("", "p015", 660, 720, ""))
		}},
		{"another place's option", func(r int) string {
			return edit(r, saturday, stopJSON("", "p001", 540, 630, `[{"participantId":"`+linhID+`","optionIds":["p002-m2"]}]`))
		}},
	} {
		response := s.put(t, linhID, id, c.body(revision))
		s.documentedAs(t, draftItem, "put", "200", response)
		if violations := decode(t, response)["evaluation"].(map[string]any)["violations"].([]any); len(violations) == 0 {
			t.Errorf("%s: no violation reported", c.name)
		}
		revision++
	}
}

// FEAT-004-T04.8-AC-05: each structural error is a 422 with the pointer of the
// offending item, and the draft and its revision stay as they were.
func TestPutDraftRejectsAStructurallyInvalidDraftAndChangesNothing(t *testing.T) {
	s := newStartServer(t)
	s.insert(sessionRow{id: readOne, updated: "2026-12-06 03:00:00+00", draftRevision: 4, draft: stoppedDraft})
	before, _ := s.storedDraft(readOne)
	var thirteen []string
	for i := 0; i < 13; i++ {
		thirteen = append(thirteen, stopJSON("", "p001", 480+i*10, 485+i*10, ""))
	}
	kept := stopJSON(stopP001, "p001", 540, 630, "")
	cases := map[string]struct{ body, pointer string }{
		"a 13th stop":              {edit(4, saturday, thirteen...), "/itinerary/0/stops"},
		"a date outside the trip":  {edit(4, "2026-12-14", stopJSON("", "p001", 540, 630, "")), "/itinerary/0/date"},
		"a moved stop outside":     {edit(4, "2026-12-14", kept), "/itinerary/0/date"},
		"an end before the start":  {edit(4, saturday, stopJSON("", "p001", 600, 600, "")), "/itinerary/0/stops/0/endMinute"},
		"a place outside":          {edit(4, saturday, stopJSON("", "p999", 540, 630, "")), "/itinerary/0/stops/0/placeId"},
		"an option outside":        {edit(4, saturday, stopJSON("", "p015", 540, 570, `[{"participantId":"`+linhID+`","optionIds":["p015-m9"]}]`)), "/itinerary/0/stops/0/selections/0/optionIds/0"},
		"a stranger's selection":   {edit(4, saturday, stopJSON("", "p015", 540, 570, `[{"participantId":"`+minhID+`","optionIds":["p015-m2"]}]`)), "/itinerary/0/stops/0/selections/0/participantId"},
		"an option twice":          {edit(4, saturday, stopJSON("", "p015", 540, 570, `[{"participantId":"`+linhID+`","optionIds":["p015-m2","p015-m2"]}]`)), "/itinerary/0/stops/0/selections/0/optionIds/1"},
		"a repeated date":          {`{"draftRevision":4,"itinerary":[{"date":"` + saturday + `","stops":[` + kept + `]},{"date":"` + saturday + `","stops":[]}]}`, "/itinerary/1/date"},
		"a repeated stop identity": {`{"draftRevision":4,"itinerary":[{"date":"` + saturday + `","stops":[` + kept + `]},{"date":"2026-12-13","stops":[` + kept + `]}]}`, "/itinerary/1/stops/0/stopId"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			response := s.put(t, linhID, readOne, c.body)

			s.documentedAs(t, draftItem, "put", "422", response)
			if got := pointers(t, response); !slices.Contains(got, c.pointer) {
				t.Errorf("pointers = %v, want %s", got, c.pointer)
			}
			if after, revision := s.storedDraft(readOne); after != before || revision != 4 {
				t.Errorf("stored draft changed: %s at revision %d", after, revision)
			}
		})
	}
	if events := s.count("planning_events"); events != 0 {
		t.Errorf("events = %d, want none", events)
	}
}

// FEAT-004-T04.8-AC-05: an option that left the release and a stop on a date
// that left the trip stay in the draft and do not block an edit to another stop.
func TestPutDraftKeepsWhatLeftTheReleaseOrTheTrip(t *testing.T) {
	s := newStartServer(t)
	draft := `{"v":1,"itinerary":[` +
		`{"date":"2026-12-12","stops":[{"stopId":"` + stopP002 + `","placeId":"p002","startMinute":600,"endMinute":660,"selections":[{"participantId":"` + linhID + `","optionIds":["p002-m2"]}]}]},` +
		`{"date":"2026-12-20","stops":[{"stopId":"` + stopP001 + `","placeId":"p001","startMinute":540,"endMinute":630,"selections":[]}]}]}`
	s.insert(sessionRow{id: readOne, updated: "2026-12-06 03:00:00+00", inputRevision: 1, draftRevision: 1, draft: draft})
	s.publishRelease(release{version: "hcm-r2", edit: func(r *dataimport.Checked) {
		r.Options = slices.DeleteFunc(r.Options, func(o dataimport.Option) bool { return o.ID == "p002-m2" })
	}})

	response := s.put(t, linhID, readOne, `{"draftRevision":1,"itinerary":[`+
		`{"date":"2026-12-12","stops":[`+stopJSON(stopP002, "p002", 610, 670, `[{"participantId":"`+linhID+`","optionIds":["p002-m2"]}]`)+`]},`+
		`{"date":"2026-12-20","stops":[`+stopJSON(stopP001, "p001", 540, 630, "")+`]}]}`)

	s.documentedAs(t, draftItem, "put", "200", response)
	stops := stopsOf(t, decode(t, response))
	option := stops[0]["selections"].([]any)[0].(map[string]any)["options"].([]any)[0].(map[string]any)
	if len(stops) != 2 || option["available"] != false || stops[0]["startMinute"] != float64(610) {
		t.Errorf("stops = %#v, want both kept and the retired option unavailable", stops)
	}
}

// FEAT-004-T04.8-AC-06: with no active release an edit that introduces a place
// is a 503 that changes nothing, an edit that only moves stops is stored with
// the evaluation unavailable, a closed session is a 409 even with a stale
// revision, and another member's edit is a 404.
func TestPutDraftWithoutAnActiveReleaseAndForOtherSessions(t *testing.T) {
	s := newStartServer(t)
	s.seedSaigonWeekend()
	s.insert(sessionRow{id: readOne, updated: "2026-12-06 03:00:00+00", draftRevision: 4, draft: stoppedDraft})
	s.insert(sessionRow{id: readTwo, state: "cancelled", updated: "2026-12-06 03:00:00+00", draftRevision: 4})
	s.exec(`UPDATE checked_releases SET is_active = false`)
	before, _ := s.storedDraft(readOne)

	response := s.put(t, linhID, readOne, edit(4, saturday, stopJSON(stopP001, "p001", 540, 630, ""), stopJSON("", "p015", 700, 760, "")))
	s.documentedAs(t, draftItem, "put", "503", response)
	if after, revision := s.storedDraft(readOne); after != before || revision != 4 || problemType(t, response) != "places-unavailable" {
		t.Errorf("after the 503: draft %s at revision %d, problem %q", after, revision, problemType(t, response))
	}

	response = s.put(t, linhID, readOne, edit(4, saturday, stopJSON(stopP001, "p001", 560, 650, "")))
	s.documentedAs(t, draftItem, "put", "200", response)
	body := decode(t, response)
	if body["evaluationStatus"] != "unavailable" || body["evaluation"] != nil || body["draft"].(map[string]any)["draftRevision"] != float64(5) {
		t.Errorf("moved without a release = %#v", body)
	}
	if s.countWhere("planning_events", "kind = 'violations_observed'") != 0 {
		t.Error("a violations event was recorded without an evaluation")
	}

	response = s.put(t, linhID, readTwo, edit(1, saturday, stopJSON("", "p001", 540, 630, "")))
	s.documentedAs(t, draftItem, "put", "409", response)
	if body := decode(t, response); problemType(t, response) != "planning-session-closed" || body["state"] != "cancelled" {
		t.Errorf("closed session = %#v", body)
	}

	for name, account := range map[string]string{"Minh": minhID, "Bao": baoID} {
		before, revision := s.storedDraft(readOne)
		response = s.put(t, account, readOne, edit(revision, saturday, stopJSON("", "p001", 540, 630, "")))
		s.documentedAs(t, draftItem, "put", "404", response)
		if after, _ := s.storedDraft(readOne); after != before {
			t.Errorf("%s changed the draft", name)
		}
	}
}

// FEAT-004-T04.8-AC-07: every accepted edit records draft_edited in its
// transaction and a violation is recorded once for its revision pair, in
// increasing order with the server's time. No event or log line carries a
// name, an email address or a cap.
func TestPutDraftRecordsItsEventsWithoutPersonalData(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(previous) })

	s := newStartServer(t)
	s.seedSaigonWeekend()
	id := s.startSession(t)
	first := s.put(t, linhID, id, edit(1, saturday, stopJSON("", "p001", 540, 600, "")))
	s.documentedAs(t, draftItem, "put", "200", first)
	firstID := stopsOf(t, decode(t, first))[0]["stopId"].(string)
	second := s.put(t, linhID, id, edit(2, saturday, stopJSON(firstID, "p001", 540, 600, ""), stopJSON("", "p002", 630, 690, "")))
	s.documentedAs(t, draftItem, "put", "200", second)
	secondID := stopsOf(t, decode(t, second))[1]["stopId"].(string)

	third := s.put(t, linhID, id, edit(3, saturday, stopJSON(firstID, "p001", 540, 600, ""), stopJSON(secondID, "p002", 600, 660, "")))
	s.documentedAs(t, draftItem, "put", "200", third)
	var violations []string
	for _, violation := range decode(t, third)["evaluation"].(map[string]any)["violations"].([]any) {
		violations = append(violations, violation.(map[string]any)["code"].(string))
	}
	if !slices.Equal(violations, []string{"travelGap"}) {
		t.Fatalf("third edit violations = %v, want exactly travelGap", violations)
	}
	fourth := s.put(t, linhID, id, edit(4, saturday, stopJSON(firstID, "p001", 540, 600, ""), stopJSON(secondID, "p002", 630, 690, "")))
	s.documentedAs(t, draftItem, "put", "200", fourth)
	if remaining := decode(t, fourth)["evaluation"].(map[string]any)["violations"].([]any); len(remaining) != 0 {
		t.Fatalf("fourth edit violations = %v, want none", remaining)
	}
	s.documentedAs(t, evaluationItem, "get", "200", s.send(t, http.MethodGet, "/planning-sessions/"+id+"/evaluation", linhID))

	rows, err := s.conn.Query(s.ctx, `SELECT sequence_no, kind, input_revision, draft_revision, occurred_at, detail::text FROM planning_events WHERE session_id = $1 ORDER BY sequence_no`, id)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	type event struct {
		sequence     int64
		kind         string
		input, draft int64
		occurred     time.Time
		detail       string
	}
	var got []event
	for rows.Next() {
		var e event
		if err := rows.Scan(&e.sequence, &e.kind, &e.input, &e.draft, &e.occurred, &e.detail); err != nil {
			t.Fatal(err)
		}
		got = append(got, e)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	wantKinds := []string{"planning_started", "draft_edited", "draft_edited", "draft_edited", "violations_observed", "draft_edited"}
	wantDrafts := []int64{1, 2, 3, 4, 4, 5}
	if len(got) != len(wantKinds) {
		t.Fatalf("events = %+v, want %v", got, wantKinds)
	}
	startedAt := time.Date(2026, time.December, 7, 3, 0, 0, 0, time.UTC)
	for i, e := range got {
		if e.sequence != int64(i+1) || e.kind != wantKinds[i] || e.draft != wantDrafts[i] || e.input != 1 || !e.occurred.Equal(startedAt) {
			t.Errorf("event %d = %+v, want sequence %d, %s at draft revision %d", i, e, i+1, wantKinds[i], wantDrafts[i])
		}
		wantDetail := "{}"
		if e.kind == "violations_observed" {
			wantDetail = `{"codes": ["travelGap"]}`
		}
		if e.detail != wantDetail {
			t.Errorf("event %d detail = %s, want %s", i, e.detail, wantDetail)
		}
		for _, personal := range []string{"Linh", "Minh", "@example.test", "500000", linhID} {
			if strings.Contains(e.detail, personal) {
				t.Errorf("event %d detail %s holds %q", i, e.detail, personal)
			}
		}
	}
	for _, personal := range []string{"Linh", "Minh", "linh@example.test", "500000"} {
		if strings.Contains(logs.String(), personal) {
			t.Errorf("a log line holds %q:\n%s", personal, logs.String())
		}
	}
}
