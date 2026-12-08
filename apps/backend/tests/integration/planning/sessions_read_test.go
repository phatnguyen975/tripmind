//go:build integration

package planningintegration

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/dataimport"
)

const (
	readOne      = "11111111-1111-4111-8111-111111111111"
	readTwo      = "22222222-2222-4222-8222-222222222222"
	readTwoB     = "22222222-2222-4222-8222-222222222223"
	sessionCxl   = "33333333-3333-4333-8333-333333333333"
	sessionMinh  = "44444444-4444-4444-8444-444444444444"
	sessionGroup = "55555555-5555-4555-8555-555555555555"
	unknownID    = "66666666-6666-4666-8666-666666666666"
	stopP001     = "6b8d0f2a-4c6e-4a8b-9d1f-3e5a7c9b1d24"
	stopP002     = "7c9e1a3b-5d7f-4b9c-8e2a-4f6b8d0c2e35"

	listItem       = "paths/planning/planning-sessions.yaml"
	sessionItem    = "paths/planning/planning-session.yaml"
	evaluationItem = "paths/planning/evaluation.yaml"
	cancelItem     = "paths/planning/cancellation.yaml"
)

// individualRequest is the stored inputs of Linh's trip of 2026-12-12 and
// 2026-12-13 from p017 with a budget of 1,000,000 VND.
const individualRequest = `{"v":1,"days":[{"date":"2026-12-12","opensAtMinute":480,"closesAtMinute":1260},{"date":"2026-12-13","opensAtMinute":480,"closesAtMinute":1260}],` +
	`"startingPlaceId":"p017","individualBudgetVnd":1000000,"participantIds":["` + linhID + `"]}`

// groupRequest is the stored inputs of a trip of Saigon Weekend's members.
const groupRequest = `{"v":1,"days":[{"date":"2026-12-12","opensAtMinute":480,"closesAtMinute":1260}],"startingPlaceId":"p017",` +
	`"individualBudgetVnd":null,"participantIds":["` + linhID + `","` + minhID + `"]}`

const emptyDraft = `{"v":1,"itinerary":[]}`

// stoppedDraft is a draft with one stop at p001.
const stoppedDraft = `{"v":1,"itinerary":[{"date":"2026-12-12","stops":[` +
	`{"stopId":"` + stopP001 + `","placeId":"p001","startMinute":540,"endMinute":630,"selections":[]}]}]}`

// sessionRow is a session to store directly.
type sessionRow struct {
	id, creator, state, updated  string
	group                        any
	inputRevision, draftRevision int
	request, draft               string
}

func (s *startServer) insert(row sessionRow) {
	s.t.Helper()
	if row.state == "" {
		row.state = "open"
	}
	if row.inputRevision == 0 {
		row.inputRevision = 1
	}
	if row.draftRevision == 0 {
		row.draftRevision = 1
	}
	if row.request == "" {
		row.request = individualRequest
	}
	if row.draft == "" {
		row.draft = emptyDraft
	}
	if row.creator == "" {
		row.creator = linhID
	}
	s.exec(`INSERT INTO planning_sessions (id, creator_id, group_id, mode, state, input_revision, draft_revision, request, draft, created_at, updated_at)
		VALUES ($1, $2, $3, 'manual', $4, $5, $6, $7::jsonb, $8::jsonb, '2026-12-05 00:00:00+00', $9::timestamptz)`,
		row.id, row.creator, row.group, row.state, row.inputRevision, row.draftRevision, row.request, row.draft, row.updated)
}

// send sends a request as the account, or signed out when it is empty.
func (s *startServer) send(t *testing.T, method, target, account string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(method, target, nil)
	if account != "" {
		raw, err := s.tokens.Issue(account, 1, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Authorization", "Bearer "+raw)
	}
	request.Header.Set("Accept-Language", "en")
	response := httptest.NewRecorder()
	s.router.ServeHTTP(response, request)
	return response
}

// documentedAs checks a response against the pinned contract of the operation:
// status, media type, Cache-Control and schema.
func (s *startServer) documentedAs(t *testing.T, item, method, status string, response *httptest.ResponseRecorder) {
	t.Helper()
	want := s.contracts.ResponseOf(t, item, method, status)
	if strconv.Itoa(response.Code) != status {
		t.Fatalf("status = %d, want %s; body %s", response.Code, status, response.Body.String())
	}
	if got := response.Header().Get("Content-Type"); !strings.HasPrefix(got, want.MediaType) {
		t.Fatalf("media type = %q, want %q", got, want.MediaType)
	}
	if got := response.Header().Get("Cache-Control"); got != "no-store" || got != want.CacheControl {
		t.Fatalf("Cache-Control = %q, want no-store (documented %q)", got, want.CacheControl)
	}
	if err := s.contracts.Validate(t, want, response.Body.Bytes()); err != nil {
		t.Fatalf("response does not match the contract: %v\n%s", err, response.Body.String())
	}
}

func decode(t *testing.T, response *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("body %q: %v", response.Body.String(), err)
	}
	return body
}

func (s *startServer) updatedAt(id string) time.Time {
	s.t.Helper()
	var at time.Time
	if err := s.conn.QueryRow(s.ctx, `SELECT updated_at FROM planning_sessions WHERE id = $1`, id).Scan(&at); err != nil {
		s.t.Fatal(err)
	}
	return at
}

func (s *startServer) stateOf(id string) string {
	s.t.Helper()
	var state string
	if err := s.conn.QueryRow(s.ctx, `SELECT state FROM planning_sessions WHERE id = $1`, id).Scan(&state); err != nil {
		s.t.Fatal(err)
	}
	return state
}

func idsOf(t *testing.T, body map[string]any) []string {
	t.Helper()
	items, _ := body["items"].([]any)
	var ids []string
	for _, item := range items {
		ids = append(ids, item.(map[string]any)["sessionId"].(string))
	}
	return ids
}

// FEAT-004-T04.7-AC-01: the creator's open sessions come most recently
// updated first, then by identifier, one page at a time, with no repeat and no
// gap, whatever the microseconds of the update times.
func TestListPagesTheCreatorsOpenSessions(t *testing.T) {
	s := newStartServer(t)
	s.insert(sessionRow{id: readOne, updated: "2026-12-06 03:00:00.123456+00"})
	s.insert(sessionRow{id: readTwo, updated: "2026-12-07 03:00:00.000001+00"})
	s.insert(sessionRow{id: readTwoB, updated: "2026-12-07 03:00:00.000001+00", group: groupID, request: groupRequest})
	s.insert(sessionRow{id: sessionCxl, state: "cancelled", updated: "2026-12-08 03:00:00+00"})
	s.insert(sessionRow{id: sessionMinh, creator: minhID, updated: "2026-12-09 03:00:00+00"})

	var seen []string
	target := "/planning-sessions?limit=1"
	for page := 0; page < 5; page++ {
		response := s.send(t, http.MethodGet, target, linhID)
		s.documentedAs(t, listItem, "get", "200", response)
		body := decode(t, response)
		seen = append(seen, idsOf(t, body)...)
		cursor, more := body["nextCursor"].(string)
		if !more {
			break
		}
		target = "/planning-sessions?limit=1&cursor=" + url.QueryEscape(cursor)
	}
	if want := []string{readTwo, readTwoB, readOne}; !slices.Equal(seen, want) {
		t.Fatalf("pages = %v, want %v: newest first, equal times by identifier, no cancelled and no other creator's session", seen, want)
	}

	response := s.send(t, http.MethodGet, "/planning-sessions", linhID)
	s.documentedAs(t, listItem, "get", "200", response)
	body := decode(t, response)
	items, _ := body["items"].([]any)
	if len(items) != 3 || body["nextCursor"] != nil {
		t.Fatalf("one page = %v with cursor %v, want all three and no cursor", idsOf(t, body), body["nextCursor"])
	}
	group := items[1].(map[string]any)
	if group["scope"] != "group" || group["startDate"] != "2026-12-12" || group["endDate"] != "2026-12-12" ||
		group["group"].(map[string]any)["name"] != "Saigon Weekend" || group["group"].(map[string]any)["groupId"] != groupID {
		t.Errorf("group entry = %#v, want the group's name and the trip dates", group)
	}
	individual := items[0].(map[string]any)
	if individual["scope"] != "individual" || individual["group"] != nil || individual["startDate"] != "2026-12-12" || individual["endDate"] != "2026-12-13" ||
		individual["updatedAt"] != "2026-12-07T03:00:00.000001Z" || individual["mode"] != "manual" {
		t.Errorf("individual entry = %#v", individual)
	}
}

// FEAT-004-T04.7-AC-01: an out-of-range limit, a repeated parameter and a
// malformed cursor are each a 400, and an empty list is a page.
func TestListRejectsAnInvalidQueryAndAllowsAnEmptyList(t *testing.T) {
	s := newStartServer(t)
	for _, query := range []string{"limit=0", "limit=51", "limit=1&limit=2", "cursor=***", "cursor=bm90IGpzb24"} {
		response := s.send(t, http.MethodGet, "/planning-sessions?"+query, linhID)
		if response.Code != http.StatusBadRequest || problemType(t, response) != "invalid-planning-query" {
			t.Errorf("%s: status %d type %q; body %s", query, response.Code, problemType(t, response), response.Body.String())
			continue
		}
		s.documentedAs(t, listItem, "get", "400", response)
	}

	response := s.send(t, http.MethodGet, "/planning-sessions", linhID)
	s.documentedAs(t, listItem, "get", "200", response)
	if body := decode(t, response); len(body["items"].([]any)) != 0 || body["nextCursor"] != nil {
		t.Errorf("body = %#v, want an empty list", body)
	}
}

// FEAT-004-T04.7-AC-02: resuming a session returns its inputs, draft and a
// current evaluation, and the evaluation names the revisions. Neither request
// writes an event or touches the update time.
func TestResumeAndEvaluateWriteNothing(t *testing.T) {
	s := newStartServer(t)
	s.insert(sessionRow{id: readOne, updated: "2026-12-06 03:00:00+00", inputRevision: 2, draftRevision: 5, draft: stoppedDraft})
	before := s.updatedAt(readOne)

	response := s.send(t, http.MethodGet, "/planning-sessions/"+readOne, linhID)
	s.documentedAs(t, sessionItem, "get", "200", response)
	body := decode(t, response)
	if body["evaluationStatus"] != "available" || body["evaluation"] == nil || body["inputRevision"] != float64(2) || body["state"] != "open" {
		t.Fatalf("session = %#v", body)
	}
	draft := body["draft"].(map[string]any)
	stops := draft["itinerary"].([]any)[0].(map[string]any)["stops"].([]any)
	stop := stops[0].(map[string]any)
	if draft["draftRevision"] != float64(5) || stop["stopId"] != stopP001 || stop["place"].(map[string]any)["placeId"] != "p001" ||
		stop["place"].(map[string]any)["available"] != true || stop["startMinute"] != float64(540) {
		t.Errorf("draft = %#v", draft)
	}
	inputs := body["inputs"].(map[string]any)
	if inputs["individualBudgetVnd"] != float64(1_000_000) || inputs["participants"].([]any)[0].(map[string]any)["displayName"] != "Linh" {
		t.Errorf("inputs = %#v", inputs)
	}

	response = s.send(t, http.MethodGet, "/planning-sessions/"+readOne+"/evaluation", linhID)
	s.documentedAs(t, evaluationItem, "get", "200", response)
	evaluation := decode(t, response)
	if evaluation["inputRevision"] != float64(2) || evaluation["draftRevision"] != float64(5) {
		t.Errorf("evaluation = %#v, want the session's revisions", evaluation)
	}

	if events := s.count("planning_events"); events != 0 {
		t.Errorf("events = %d, want none", events)
	}
	if after := s.updatedAt(readOne); !after.Equal(before) {
		t.Errorf("updated_at = %v, want %v unchanged", after, before)
	}
}

// FEAT-004-T04.7-AC-02: the evaluation of a group session reads the group's
// budget as it is now.
func TestEvaluationReadsTheGroupsCurrentBudget(t *testing.T) {
	s := newStartServer(t)
	s.insert(sessionRow{id: sessionGroup, creator: minhID, group: groupID, request: groupRequest, updated: "2026-12-06 03:00:00+00"})

	response := s.send(t, http.MethodGet, "/planning-sessions/"+sessionGroup+"/evaluation", minhID)
	s.documentedAs(t, evaluationItem, "get", "200", response)
	if budget := decode(t, response)["budget"].(map[string]any); budget["kind"] != "group" || budget["amountVnd"] != float64(3_000_000) {
		t.Fatalf("budget = %#v, want the group's 3,000,000", budget)
	}

	s.exec(`UPDATE travel_groups SET budget_vnd = 2500000 WHERE id = $1`, groupID)
	response = s.send(t, http.MethodGet, "/planning-sessions/"+sessionGroup+"/evaluation", minhID)
	s.documentedAs(t, evaluationItem, "get", "200", response)
	if budget := decode(t, response)["budget"].(map[string]any); budget["kind"] != "group" || budget["amountVnd"] != float64(2_500_000) {
		t.Fatalf("budget = %#v, want the group's current 2,500,000", budget)
	}

	response = s.send(t, http.MethodGet, "/planning-sessions/"+sessionGroup, minhID)
	s.documentedAs(t, sessionItem, "get", "200", response)
	body := decode(t, response)
	choices := body["participantChoices"].(map[string]any)
	if body["inputs"].(map[string]any)["group"].(map[string]any)["name"] != "Saigon Weekend" || len(choices["eligibleMembers"].([]any)) != 2 || len(choices["unavailableMembers"].([]any)) != 0 {
		t.Errorf("group session = %#v", body)
	}
}

// FEAT-004-T04.7-AC-03: only the creator reaches a session. A member of the
// same group, an outsider, an unknown identifier and a malformed one get the
// same answer, and the session is unchanged. An administrator is denied.
func TestOnlyTheCreatorReachesASession(t *testing.T) {
	s := newStartServer(t)
	s.seedSaigonWeekend()
	s.insert(sessionRow{id: sessionGroup, group: groupID, request: groupRequest, updated: "2026-12-06 03:00:00+00"})
	before := s.updatedAt(sessionGroup)

	for _, route := range []struct{ method, path string }{
		{http.MethodGet, ""}, {http.MethodGet, "/evaluation"}, {http.MethodPost, "/cancellation"},
	} {
		want := s.send(t, route.method, "/planning-sessions/"+unknownID+route.path, linhID)
		if want.Code != http.StatusNotFound || problemType(t, want) != "planning-session-not-found" || want.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s %s: unknown session = %d %q", route.method, route.path, want.Code, want.Body.String())
		}
		item := map[string]string{"": sessionItem, "/evaluation": evaluationItem, "/cancellation": cancelItem}[route.path]
		s.documentedAs(t, item, strings.ToLower(route.method), "404", want)
		for name, response := range map[string]*httptest.ResponseRecorder{
			"Minh":      s.send(t, route.method, "/planning-sessions/"+sessionGroup+route.path, minhID),
			"Bao":       s.send(t, route.method, "/planning-sessions/"+sessionGroup+route.path, baoID),
			"malformed": s.send(t, route.method, "/planning-sessions/not-a-session"+route.path, linhID),
			"upper":     s.send(t, route.method, "/planning-sessions/"+strings.ToUpper(unknownID)+route.path, linhID),
		} {
			if response.Code != http.StatusNotFound || response.Body.String() != want.Body.String() || response.Header().Get("Cache-Control") != "no-store" {
				t.Errorf("%s %s as %s = %d %s, want the same answer as an unknown session", route.method, route.path, name, response.Code, response.Body.String())
			}
		}
		denied := s.send(t, route.method, "/planning-sessions/"+sessionGroup+route.path, adminID)
		if denied.Code != http.StatusForbidden || problemType(t, denied) != "access-denied" {
			t.Errorf("%s %s as administrator = %d %s, want 403 access-denied", route.method, route.path, denied.Code, denied.Body.String())
		}
	}
	if state := s.stateOf(sessionGroup); state != "open" || !s.updatedAt(sessionGroup).Equal(before) {
		t.Errorf("session state %q, updated %v; want open and unchanged", state, s.updatedAt(sessionGroup))
	}
}

// FEAT-004-T04.7-AC-04: cancelling closes the session once and leaves the list,
// the update time stays, and a closed session is read-only.
func TestCancelClosesTheSessionOnce(t *testing.T) {
	s := newStartServer(t)
	s.insert(sessionRow{id: readOne, updated: "2026-12-06 03:00:00+00"})
	s.insert(sessionRow{id: readTwo, updated: "2026-12-07 03:00:00+00"})
	before := s.updatedAt(readTwo)

	response := s.send(t, http.MethodPost, "/planning-sessions/"+readTwo+"/cancellation", linhID)
	s.documentedAs(t, cancelItem, "post", "200", response)
	if body := decode(t, response); body["state"] != "cancelled" || body["evaluationStatus"] != "closed" || body["evaluation"] != nil || body["scheduleId"] != nil {
		t.Fatalf("session = %#v", body)
	}
	if s.stateOf(readTwo) != "cancelled" || !s.updatedAt(readTwo).Equal(before) {
		t.Fatalf("state %q, updated %v; want cancelled with the update time unchanged", s.stateOf(readTwo), s.updatedAt(readTwo))
	}

	for name, response := range map[string]*httptest.ResponseRecorder{
		"second cancellation": s.send(t, http.MethodPost, "/planning-sessions/"+readTwo+"/cancellation", linhID),
		"evaluation":          s.send(t, http.MethodGet, "/planning-sessions/"+readTwo+"/evaluation", linhID),
	} {
		item, method := cancelItem, "post"
		if name == "evaluation" {
			item, method = evaluationItem, "get"
		}
		s.documentedAs(t, item, method, "409", response)
		if body := decode(t, response); body["state"] != "cancelled" || body["scheduleId"] != nil || problemType(t, response) != "planning-session-closed" {
			t.Errorf("%s = %#v", name, body)
		}
	}

	response = s.send(t, http.MethodGet, "/planning-sessions/"+readTwo, linhID)
	s.documentedAs(t, sessionItem, "get", "200", response)
	if body := decode(t, response); body["state"] != "cancelled" || body["evaluationStatus"] != "closed" || body["evaluation"] != nil {
		t.Errorf("cancelled session = %#v, want it readable and closed", body)
	}
	list := s.send(t, http.MethodGet, "/planning-sessions", linhID)
	if ids := idsOf(t, decode(t, list)); !slices.Equal(ids, []string{readOne}) {
		t.Errorf("list = %v, want only the open session", ids)
	}
}

// FEAT-004-T04.7-AC-04: cancelling frees an open-session slot.
func TestCancelFreesAnOpenSessionSlot(t *testing.T) {
	s := newStartServer(t)
	s.openSessions(20)
	if response := s.post(t, linhID, "application/json", startBody(twoDays, budget)); response.Code != http.StatusConflict {
		t.Fatalf("start with 20 open = %d, want 409", response.Code)
	}
	var id string
	if err := s.conn.QueryRow(s.ctx, `SELECT id::text FROM planning_sessions WHERE creator_id = $1 LIMIT 1`, linhID).Scan(&id); err != nil {
		t.Fatal(err)
	}

	if response := s.send(t, http.MethodPost, "/planning-sessions/"+id+"/cancellation", linhID); response.Code != http.StatusOK {
		t.Fatalf("cancel = %d %s", response.Code, response.Body.String())
	}

	if response := s.post(t, linhID, "application/json", startBody(twoDays, budget)); response.Code != http.StatusCreated {
		t.Fatalf("start after a cancellation = %d %s, want 201", response.Code, response.Body.String())
	}
}

// FEAT-004-T04.7-AC-05: with no active release the list, the read and the
// cancellation still work, naming places from the release that held them, and
// the evaluation is unavailable.
func TestSessionsWorkWithoutAnActiveRelease(t *testing.T) {
	s := newStartServer(t)
	s.insert(sessionRow{id: readOne, updated: "2026-12-06 03:00:00+00", draft: stoppedDraft})
	s.insert(sessionRow{id: readTwo, updated: "2026-12-07 03:00:00+00"})
	s.exec(`UPDATE checked_releases SET is_active = false`)

	response := s.send(t, http.MethodGet, "/planning-sessions", linhID)
	s.documentedAs(t, listItem, "get", "200", response)
	if ids := idsOf(t, decode(t, response)); !slices.Equal(ids, []string{readTwo, readOne}) {
		t.Errorf("list = %v", ids)
	}

	response = s.send(t, http.MethodGet, "/planning-sessions/"+readOne, linhID)
	s.documentedAs(t, sessionItem, "get", "200", response)
	body := decode(t, response)
	if body["evaluationStatus"] != "unavailable" || body["evaluation"] != nil || body["state"] != "open" {
		t.Fatalf("session = %#v, want unavailable and no evaluation", body)
	}
	place := body["inputs"].(map[string]any)["startingPlace"].(map[string]any)
	if place["placeId"] != "p017" || place["nameVi"] != basePlace(t, "p017").NameVI || place["available"] != false || place["indoorOutdoor"] != "outdoor" {
		t.Errorf("starting place = %#v, want its hcm-r1 facts, unavailable", place)
	}
	stop := body["draft"].(map[string]any)["itinerary"].([]any)[0].(map[string]any)["stops"].([]any)[0].(map[string]any)
	if stop["place"].(map[string]any)["nameVi"] != basePlace(t, "p001").NameVI || stop["place"].(map[string]any)["available"] != false {
		t.Errorf("stop place = %#v", stop["place"])
	}

	response = s.send(t, http.MethodGet, "/planning-sessions/"+readOne+"/evaluation", linhID)
	s.documentedAs(t, evaluationItem, "get", "503", response)
	if problemType(t, response) != "places-unavailable" {
		t.Errorf("evaluation problem = %q, want places-unavailable", problemType(t, response))
	}

	response = s.send(t, http.MethodPost, "/planning-sessions/"+readTwo+"/cancellation", linhID)
	s.documentedAs(t, cancelItem, "post", "200", response)
	if body := decode(t, response); body["state"] != "cancelled" || body["evaluationStatus"] != "closed" {
		t.Errorf("cancelled = %#v", body)
	}
}

// FEAT-004-T04.7-AC-06: an option the active release no longer contains is
// returned with its earlier name, no price and no relation, and the evaluation
// reports it.
func TestResumeDescribesAnOptionThatLeftTheActiveRelease(t *testing.T) {
	s := newStartServer(t)
	draft := `{"v":1,"itinerary":[{"date":"2026-12-12","stops":[{"stopId":"` + stopP002 + `","placeId":"p002","startMinute":600,"endMinute":660,` +
		`"selections":[{"participantId":"` + linhID + `","optionIds":["p002-m2"]}]}]}]}`
	s.insert(sessionRow{id: readOne, updated: "2026-12-06 03:00:00+00", draft: draft})
	optionOf := func(body map[string]any) map[string]any {
		stop := body["draft"].(map[string]any)["itinerary"].([]any)[0].(map[string]any)["stops"].([]any)[0].(map[string]any)
		return stop["selections"].([]any)[0].(map[string]any)["options"].([]any)[0].(map[string]any)
	}

	response := s.send(t, http.MethodGet, "/planning-sessions/"+readOne, linhID)
	s.documentedAs(t, sessionItem, "get", "200", response)
	r1 := baseOption(t, "p002-m2")
	if option := optionOf(decode(t, response)); option["available"] != true || option["priceVnd"] != float64(*r1.Price) || option["visitChargeRelation"] != "coversVisit" || option["name"] != r1.Name {
		t.Fatalf("R1 option = %#v, want its price and relation", option)
	}

	s.publishRelease(release{version: "hcm-r2", edit: func(r *dataimport.Checked) {
		r.Options = slices.DeleteFunc(r.Options, func(o dataimport.Option) bool { return o.ID == "p002-m2" })
	}})

	response = s.send(t, http.MethodGet, "/planning-sessions/"+readOne, linhID)
	s.documentedAs(t, sessionItem, "get", "200", response)
	body := decode(t, response)
	option := optionOf(body)
	if option["optionId"] != "p002-m2" || option["available"] != false || option["name"] != r1.Name || option["priceVnd"] != nil || option["visitChargeRelation"] != nil {
		t.Fatalf("R2 option = %#v, want its R1 name, unavailable, with no price and no relation", option)
	}
	var codes []string
	for _, violation := range body["evaluation"].(map[string]any)["violations"].([]any) {
		codes = append(codes, violation.(map[string]any)["code"].(string))
	}
	if !slices.Contains(codes, "optionNotInRelease") {
		t.Errorf("violations = %v, want optionNotInRelease", codes)
	}
}
