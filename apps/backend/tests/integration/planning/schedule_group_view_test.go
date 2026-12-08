//go:build integration

package planningintegration

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/dataimport"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/groups"
)

const (
	groupViewKey = "save-key-group-view-0001"
	// optionP015D3 is a fixture add-on at p015 priced at 900,000 VND, so that a
	// traveler who chooses it spends exactly that.
	optionP015D3 = "p015-d3"
	baoViewID    = baoID
)

// groupViewRelease is groupSaveRelease with the 900,000 VND add-on of p015.
func groupViewRelease() *release {
	spec := groupSaveRelease()
	spec.effects[optionP015D3] = "add_on"
	earlier := spec.edit
	spec.edit = func(r *dataimport.Checked) {
		earlier(r)
		price := int64(900_000)
		r.Options = append(r.Options, dataimport.Option{ID: optionP015D3, PlaceID: "p015", Name: "Bữa tối nhóm", Kind: "service", Price: &price})
	}
	return spec
}

// newGroupViewServer is the group Save server with the 900,000 VND add-on and
// Bao, an active member who belongs to no group. The group budget is 3,000,000
// VND and nobody has a cap.
func newGroupViewServer(t *testing.T) *startServer {
	t.Helper()
	s := newConfiguredServer(t, serverConfig{
		published: true, now: at(2026, time.December, 7, 10, 0), release: groupViewRelease(),
		source: &forecasts{forecast: forecastOn(controlledNow)},
	})
	s.exec(`INSERT INTO accounts (id, email, display_name, role, status, password_hash, activated_at) VALUES
		($1, 'an@example.test', 'An', 'member', 'active', 'hash', now()),
		($2, 'bao@example.test', 'Bao', 'member', 'active', 'hash', now())`, anID, baoViewID)
	s.exec(`INSERT INTO group_memberships (group_id, account_id, joined_at) VALUES ($1, $2, '2026-12-01 12:00:00+00')`, groupID, anID)
	return s
}

func groupActor(account string) groups.Actor {
	return groups.Actor{AccountID: account, Role: "member", Status: "active"}
}

// setGroupBudget changes the group budget through the Travel Groups operation,
// as the organizer.
func (s *startServer) setGroupBudget(t *testing.T, organizer string, budgetVnd int64) {
	t.Helper()
	update := groups.GroupUpdate{Store: postgres.TravelGroups{Pool: s.pool}}
	if _, err := update.Update(context.Background(), groupActor(organizer), groupID, groups.GroupUpdates{BudgetVnd: &budgetVnd}); err != nil {
		t.Fatalf("set the group budget to %d: %v", budgetVnd, err)
	}
}

// setMyCap changes the member's own cap through the Travel Groups operation.
func (s *startServer) setMyCap(t *testing.T, member string, capVnd int64) {
	t.Helper()
	myCap := groups.GroupMyCap{Store: postgres.TravelGroups{Pool: s.pool}}
	if _, err := myCap.Replace(context.Background(), groupActor(member), groupID, &capVnd); err != nil {
		t.Fatalf("set the cap of %s to %d: %v", member, capVnd, err)
	}
}

// viewIn sends GET /schedules/{id} as the account in the language.
func (s *startServer) viewIn(t *testing.T, account, id, language string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(http.MethodGet, "/schedules/"+id, nil)
	raw, err := s.tokens.Issue(account, 1, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer "+raw)
	request.Header.Set("Accept-Language", language)
	response := httptest.NewRecorder()
	s.router.ServeHTTP(response, request)
	return response
}

// savedGroupSchedule has Minh save a group schedule of 2026-12-12 at p015 where
// every participant chooses the 900,000 VND add-on. It returns the schedule
// identifier and the Save's response.
func (s *startServer) savedGroupSchedule(t *testing.T, participants ...string) (string, map[string]any) {
	t.Helper()
	session := s.groupDraft(t, minhID, participants, "p015", optionP015D3)
	review := s.reviewAs(t, minhID, session)
	if !review.saveable {
		t.Fatalf("the group draft is not saveable")
	}
	response := s.save(t, minhID, groupViewKey, review.body(), "Accept-Language: en")
	if response.Code != http.StatusCreated {
		t.Fatalf("save = %d %s", response.Code, response.Body.String())
	}
	body := decode(t, response)
	return body["scheduleId"].(string), body
}

func statusOf(t *testing.T, body map[string]any) map[string]any {
	t.Helper()
	status, ok := body["budgetStatus"].(map[string]any)
	if !ok {
		t.Fatalf("budgetStatus = %v, want an object", body["budgetStatus"])
	}
	return status
}

func wantStatus(state string, budget float64, limits, over []any) map[string]any {
	return map[string]any{"state": state, "currentGroupBudgetVnd": budget, "exceededLimits": limits, "participantsOverCap": over}
}

// FEAT-004-T06.3-AC-01: An, a member who is not a participant, reads Minh's
// schedule of 2027-01-01, a public holiday for which p015 has no verified hours.
func TestViewAGroupScheduleAsAMemberWhoDidNotTakePart(t *testing.T) {
	s := newGroupViewServer(t)
	days := `[{"date":"2027-01-01","opensAtMinute":480,"closesAtMinute":1260}]`
	started := s.post(t, minhID, "application/json", `{`+groupSource+`,"groupId":"`+groupID+`","days":`+days+`,"startingPlaceId":"p017"}`)
	if started.Code != http.StatusCreated {
		t.Fatalf("start = %d %s", started.Code, started.Body.String())
	}
	session := decode(t, started)["sessionId"].(string)
	input, _ := s.revisions(session)
	if response := s.patch(t, minhID, session, change(input, participantsJSON(linhID, minhID))); response.Code != http.StatusOK {
		t.Fatalf("participants = %d %s", response.Code, response.Body.String())
	}
	_, draft := s.revisions(session)
	if response := s.put(t, minhID, session, edit(draft, "2027-01-01", stopJSON("", "p015", 540, 600, ""))); response.Code != http.StatusOK {
		t.Fatalf("draft = %d %s", response.Code, response.Body.String())
	}
	review := s.reviewAs(t, minhID, session)
	saved := s.save(t, minhID, groupViewKey, review.body(), "Accept-Language: en")
	if saved.Code != http.StatusCreated {
		t.Fatalf("save = %d %s", saved.Code, saved.Body.String())
	}
	savedBody := decode(t, saved)
	id := savedBody["scheduleId"].(string)

	english := s.viewIn(t, anID, id, "en")
	s.documentedAs(t, scheduleItem, "get", "200", english)
	body := decode(t, english)

	var unverified map[string]any
	for _, warning := range body["warnings"].([]any) {
		if row := warning.(map[string]any); row["code"] == "holidayHoursUnverified" {
			unverified = row
		}
	}
	if unverified == nil || unverified["date"] != "2027-01-01" || unverified["stopId"] == nil || unverified["message"] == "" {
		t.Fatalf("warnings = %v, want holidayHoursUnverified for the stop on 2027-01-01 with a message", body["warnings"])
	}
	vietnamese := decode(t, s.viewIn(t, anID, id, "vi"))
	for _, warning := range vietnamese["warnings"].([]any) {
		if row := warning.(map[string]any); row["code"] == "holidayHoursUnverified" && row["message"] == unverified["message"] {
			t.Errorf("the Vietnamese message is the English one: %v", row["message"])
		}
	}
	if !reflect.DeepEqual(body["group"], map[string]any{"groupId": groupID, "name": "Saigon Weekend"}) || body["creatorDisplayName"] != "Minh" || body["scope"] != "group" {
		t.Errorf("group %v, creator %v, scope %v; want Saigon Weekend, Minh and group", body["group"], body["creatorDisplayName"], body["scope"])
	}
	if got := participantIDs(body); !reflect.DeepEqual(got, []string{linhID, minhID}) {
		t.Errorf("participants = %v, want Linh and Minh", got)
	}
	for _, field := range []string{"participants", "totalVnd", "budgetAtAcceptanceVnd", "itinerary"} {
		if !reflect.DeepEqual(body[field], savedBody[field]) {
			t.Errorf("%s = %v, want what the Save accepted: %v", field, body[field], savedBody[field])
		}
	}
	if got := statusOf(t, body); !reflect.DeepEqual(got, wantStatus("withinLimits", 3_000_000, []any{}, []any{})) {
		t.Errorf("budgetStatus = %v, want withinLimits under 3000000", got)
	}
}

// FEAT-004-T06.3-AC-02: a non-member, and a member after leaving the group, the
// creator included, get the 404 of an unknown schedule. The creator's replay of
// the accepted Save still answers 200.
func TestViewAGroupScheduleIsNotFoundOutsideTheGroup(t *testing.T) {
	s := newGroupViewServer(t)
	session := s.groupDraft(t, minhID, []string{linhID, minhID}, "p001", optionP001D1)
	review := s.reviewAs(t, minhID, session)
	saved := s.save(t, minhID, groupViewKey, review.body(), "Accept-Language: en")
	if saved.Code != http.StatusCreated {
		t.Fatalf("save = %d %s", saved.Code, saved.Body.String())
	}
	id := decode(t, saved)["scheduleId"].(string)
	unknown := s.send(t, http.MethodGet, "/schedules/"+unknownScheduleID, linhID)
	s.documentedAs(t, scheduleItem, "get", "404", unknown)

	assertNotFound := func(what string, response *httptest.ResponseRecorder) {
		t.Helper()
		s.documentedAs(t, scheduleItem, "get", "404", response)
		if problemType(t, response) != "schedule-not-found" || response.Body.String() != unknown.Body.String() {
			t.Errorf("%s: %s, want the body of an unknown schedule %s", what, response.Body.String(), unknown.Body.String())
		}
	}
	assertNotFound("Bao, who is not a member", s.send(t, http.MethodGet, "/schedules/"+id, baoViewID))

	s.exec(`UPDATE travel_groups SET organizer_account_id = $2 WHERE id = $1`, groupID, minhID)
	s.exec(`DELETE FROM group_memberships WHERE group_id = $1 AND account_id = $2`, groupID, linhID)
	assertNotFound("Linh after leaving", s.send(t, http.MethodGet, "/schedules/"+id, linhID))

	s.exec(`UPDATE travel_groups SET organizer_account_id = $2 WHERE id = $1`, groupID, anID)
	s.exec(`DELETE FROM group_memberships WHERE group_id = $1 AND account_id = $2`, groupID, minhID)
	assertNotFound("Minh, the creator, after leaving", s.send(t, http.MethodGet, "/schedules/"+id, minhID))

	replay := s.save(t, minhID, groupViewKey, review.body(), "Accept-Language: en")
	s.documentedAs(t, schedulesItem, "post", "200", replay)
	if got := decode(t, replay); got["scheduleId"] != id || got["group"] != nil || got["budgetStatus"] != nil {
		t.Errorf("replay = schedule %v, group %v, status %v; want %s without a group or a status", got["scheduleId"], got["group"], got["budgetStatus"], id)
	}
}

// FEAT-004-T06.3-AC-03: a schedule stays visible to eligible members after its
// creator is suspended.
func TestViewAGroupScheduleAfterItsCreatorIsSuspended(t *testing.T) {
	s := newGroupViewServer(t)
	id, _ := s.savedGroupSchedule(t, linhID, minhID)
	s.exec(`UPDATE accounts SET status = 'suspended' WHERE id = $1`, minhID)

	response := s.viewIn(t, linhID, id, "en")

	s.documentedAs(t, scheduleItem, "get", "200", response)
	body := decode(t, response)
	if body["creatorDisplayName"] != "Minh" {
		t.Errorf("creatorDisplayName = %v, want Minh", body["creatorDisplayName"])
	}
	if got := statusOf(t, body); !reflect.DeepEqual(got, wantStatus("withinLimits", 3_000_000, []any{}, []any{})) {
		t.Errorf("budgetStatus = %v, want withinLimits", got)
	}
}

// FEAT-004-T06.3-AC-05: the status follows the group budget, and the accepted
// amounts do not change.
func TestViewAGroupScheduleFollowsTheGroupBudget(t *testing.T) {
	s := newGroupViewServer(t)
	id, _ := s.savedGroupSchedule(t, linhID, minhID, anID)

	s.setGroupBudget(t, linhID, 2_500_000)
	cut := s.viewIn(t, anID, id, "en")
	s.documentedAs(t, scheduleItem, "get", "200", cut)
	body := decode(t, cut)
	if got := statusOf(t, body); !reflect.DeepEqual(got, wantStatus("overBudget", 2_500_000, []any{"groupBudget"}, []any{})) {
		t.Errorf("budgetStatus after the cut = %v, want overBudget with groupBudget", got)
	}
	for _, participant := range body["participants"].([]any) {
		if participant.(map[string]any)["estimateVnd"] != float64(900_000) {
			t.Errorf("participant = %v, want an estimate of 900000", participant)
		}
	}
	if body["budgetAtAcceptanceVnd"] != float64(3_000_000) || body["totalVnd"] != float64(2_700_000) {
		t.Errorf("budget at acceptance %v, total %v; want 3000000 and 2700000", body["budgetAtAcceptanceVnd"], body["totalVnd"])
	}

	s.setGroupBudget(t, linhID, 3_000_000)
	if got := statusOf(t, decode(t, s.viewIn(t, anID, id, "en"))); !reflect.DeepEqual(got, wantStatus("withinLimits", 3_000_000, []any{}, []any{})) {
		t.Errorf("budgetStatus after the budget returned = %v, want withinLimits", got)
	}
}

// keysOf lists every object key of a decoded body.
func keysOf(value any) []string {
	var keys []string
	switch v := value.(type) {
	case map[string]any:
		for key, inner := range v {
			keys = append(keys, key)
			keys = append(keys, keysOf(inner)...)
		}
	case []any:
		for _, inner := range v {
			keys = append(keys, keysOf(inner)...)
		}
	}
	return keys
}

// FEAT-004-T06.3-AC-06: a cap set by a participant applies to everyone, and no
// response shows its value or its holder.
func TestViewAGroupScheduleFollowsAParticipantsCapWithoutShowingIt(t *testing.T) {
	s := newGroupViewServer(t)
	id, _ := s.savedGroupSchedule(t, linhID, minhID, anID)

	s.setMyCap(t, minhID, 800_000)
	response := s.viewIn(t, linhID, id, "en")

	s.documentedAs(t, scheduleItem, "get", "200", response)
	body := decode(t, response)
	if got := statusOf(t, body); !reflect.DeepEqual(got, wantStatus("overBudget", 3_000_000, []any{"applicableCap"}, []any{linhID, minhID, anID})) {
		t.Errorf("budgetStatus = %v, want overBudget with applicableCap and all three participants", got)
	}
	if strings.Contains(response.Body.String(), "800000") {
		t.Errorf("the response contains the cap: %s", response.Body.String())
	}
	for _, key := range keysOf(body) {
		if strings.Contains(strings.ToLower(key), "cap") && key != "participantsOverCap" {
			t.Errorf("the response has the field %q, which could name a cap or its holder", key)
		}
	}
}

// FEAT-004-T06.3-AC-07: the cap of a member outside the trip does not apply,
// and an estimate equal to the applicable cap is within it.
func TestViewAGroupScheduleIgnoresTheCapOfAMemberOutsideTheTrip(t *testing.T) {
	s := newGroupViewServer(t)
	s.setMyCap(t, anID, 2_000_000)
	id, _ := s.savedGroupSchedule(t, linhID, minhID)

	s.setMyCap(t, anID, 300_000)
	for _, account := range []string{linhID, minhID, anID} {
		if got := statusOf(t, decode(t, s.viewIn(t, account, id, "en"))); !reflect.DeepEqual(got, wantStatus("withinLimits", 3_000_000, []any{}, []any{})) {
			t.Errorf("%s after An lowered her cap: %v, want withinLimits", account, got)
		}
	}
	s.setMyCap(t, minhID, 900_000)
	for _, account := range []string{linhID, minhID, anID} {
		if got := statusOf(t, decode(t, s.viewIn(t, account, id, "en"))); !reflect.DeepEqual(got, wantStatus("withinLimits", 3_000_000, []any{}, []any{})) {
			t.Errorf("%s after Minh's cap equals the estimates: %v, want withinLimits", account, got)
		}
	}
}

// FEAT-004-T06.3-AC-08: a suspended participant's cap stops applying, their
// estimate stays in the total, and the cap applies again once they return.
func TestViewAGroupScheduleFollowsASuspendedCapHolder(t *testing.T) {
	s := newGroupViewServer(t)
	id, _ := s.savedGroupSchedule(t, linhID, minhID, anID)
	s.setMyCap(t, anID, 800_000)

	over := wantStatus("overBudget", 3_000_000, []any{"applicableCap"}, []any{linhID, minhID, anID})
	if got := statusOf(t, decode(t, s.viewIn(t, linhID, id, "en"))); !reflect.DeepEqual(got, over) {
		t.Fatalf("budgetStatus = %v, want %v", got, over)
	}

	s.exec(`UPDATE accounts SET status = 'suspended' WHERE id = $1`, anID)
	for _, account := range []string{linhID, minhID} {
		body := decode(t, s.viewIn(t, account, id, "en"))
		if got := statusOf(t, body); !reflect.DeepEqual(got, wantStatus("withinLimits", 3_000_000, []any{}, []any{})) {
			t.Errorf("%s while An is suspended: %v, want withinLimits", account, got)
		}
		if body["totalVnd"] != float64(2_700_000) {
			t.Errorf("%s: total = %v, want 2700000 including An's estimate", account, body["totalVnd"])
		}
	}

	s.exec(`UPDATE accounts SET status = 'active' WHERE id = $1`, anID)
	if got := statusOf(t, decode(t, s.viewIn(t, linhID, id, "en"))); !reflect.DeepEqual(got, over) {
		t.Errorf("budgetStatus after An returned = %v, want %v", got, over)
	}
}
