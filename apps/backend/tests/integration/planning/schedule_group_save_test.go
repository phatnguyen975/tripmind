//go:build integration

package planningintegration

import (
	"context"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/dataimport"
)

const (
	groupSaveKey = "save-key-group-0001"
	// optionP015D9 is a fixture add-on at p015 priced at 1,400,000 VND, so that
	// two travelers who choose it spend 2,800,000 VND.
	optionP015D9 = "p015-d9"
)

// groupSaveRelease is saveRelease with the large add-on of p015.
func groupSaveRelease() *release {
	spec := saveRelease()
	spec.effects[optionP015D9] = "add_on"
	earlier := spec.edit
	spec.edit = func(r *dataimport.Checked) {
		earlier(r)
		price := int64(1_400_000)
		r.Options = append(r.Options, dataimport.Option{ID: optionP015D9, PlaceID: "p015", Name: "Tiệc tối", Kind: "service", Price: &price})
	}
	return spec
}

// newGroupSaveServer is the Save server with An in "Saigon Weekend", joined
// after Linh and Minh, and a group budget of 3,000,000 VND. Nobody has a cap.
func newGroupSaveServer(t *testing.T) *startServer {
	t.Helper()
	return newGroupSaveServerWith(t, nil)
}

// newGroupSaveServerWith is newGroupSaveServer with a hook at the points of a
// Save transaction.
func newGroupSaveServerWith(t *testing.T, hook func(context.Context, postgres.SavePoint) error) *startServer {
	t.Helper()
	s := newConfiguredServer(t, serverConfig{
		published: true, now: at(2026, time.December, 7, 10, 0), release: groupSaveRelease(),
		source: &forecasts{forecast: forecastOn(controlledNow)}, hook: hook,
	})
	s.exec(`INSERT INTO accounts (id, email, display_name, role, status, password_hash, activated_at)
		VALUES ($1, 'an@example.test', 'An', 'member', 'active', 'hash', now())`, anID)
	s.exec(`INSERT INTO group_memberships (group_id, account_id, joined_at) VALUES ($1, $2, '2026-12-01 12:00:00+00')`, groupID, anID)
	return s
}

// groupDraft starts the creator's group session of 2026-12-12 for "Saigon
// Weekend", selects the participants and gives it one stop at the place, where
// every participant selects the option when one is given. It returns the session.
func (s *startServer) groupDraft(t *testing.T, creator string, participants []string, place, option string) string {
	t.Helper()
	session := s.startGroupSession(t, creator)
	input, _ := s.revisions(session)
	if participants != nil {
		if response := s.patch(t, creator, session, change(input, participantsJSON(participants...))); response.Code != http.StatusOK {
			t.Fatalf("participants = %d %s", response.Code, response.Body.String())
		}
	}
	selections := ""
	if option != "" {
		var each []string
		for _, id := range s.storedParticipants(session) {
			each = append(each, `{"participantId":"`+id+`","optionIds":["`+option+`"]}`)
		}
		selections = `[` + strings.Join(each, ",") + `]`
	}
	_, draft := s.revisions(session)
	if response := s.put(t, creator, session, edit(draft, saturday, stopJSON("", place, 540, 600, selections))); response.Code != http.StatusOK {
		t.Fatalf("draft = %d %s", response.Code, response.Body.String())
	}
	return session
}

// participantIDs lists the participant IDs of a schedule response.
func participantIDs(body map[string]any) []string {
	var ids []string
	for _, participant := range body["participants"].([]any) {
		ids = append(ids, participant.(map[string]any)["participantId"].(string))
	}
	return ids
}

// problemViolationCodes lists the codes of a problem's violations.
func problemViolationCodes(body map[string]any) []string {
	var codes []string
	for _, violation := range body["violations"].([]any) {
		codes = append(codes, violation.(map[string]any)["code"].(string))
	}
	return codes
}

// FEAT-004-T05.3-AC-01: Minh saves the group draft of Linh and Minh. The
// response names the group, its creator, the accepted estimates and the budget
// at acceptance, and reports the group as within its limits.
func TestSaveAGroupScheduleStoresItsGroupAndReportsItsStatus(t *testing.T) {
	s := newGroupSaveServer(t)
	session := s.groupDraft(t, minhID, []string{linhID, minhID}, "p001", optionP001D1)
	review := s.reviewAs(t, minhID, session)
	if !review.saveable {
		t.Fatalf("the draft does not pass every rule")
	}

	response := s.save(t, minhID, groupSaveKey, review.body())

	s.documentedAs(t, schedulesItem, "post", "201", response)
	body := decode(t, response)
	if body["scope"] != "group" || !reflect.DeepEqual(body["group"], map[string]any{"groupId": groupID, "name": "Saigon Weekend"}) {
		t.Errorf("scope %v, group %v, want a group schedule of Saigon Weekend", body["scope"], body["group"])
	}
	if body["creatorDisplayName"] != "Minh" {
		t.Errorf("creatorDisplayName = %v, want Minh", body["creatorDisplayName"])
	}
	if got := participantIDs(body); !reflect.DeepEqual(got, []string{linhID, minhID}) {
		t.Errorf("participants = %v, want Linh and Minh", got)
	}
	for _, participant := range body["participants"].([]any) {
		row := participant.(map[string]any)
		if want := review.estimates[row["participantId"].(string)]; row["estimateVnd"] != want {
			t.Errorf("estimate of %v = %v, want the reviewed %v", row["displayName"], row["estimateVnd"], want)
		}
	}
	if body["budgetAtAcceptanceVnd"] != float64(3_000_000) {
		t.Errorf("budgetAtAcceptanceVnd = %v, want 3000000", body["budgetAtAcceptanceVnd"])
	}
	wantStatus := map[string]any{"state": "withinLimits", "currentGroupBudgetVnd": float64(3_000_000), "exceededLimits": []any{}, "participantsOverCap": []any{}}
	if !reflect.DeepEqual(body["budgetStatus"], wantStatus) {
		t.Errorf("budgetStatus = %v, want %v", body["budgetStatus"], wantStatus)
	}

	var storedGroup *string
	if err := s.conn.QueryRow(s.ctx, `SELECT group_id::text FROM schedules WHERE id = $1`, body["scheduleId"]).Scan(&storedGroup); err != nil {
		t.Fatalf("schedule row: %v", err)
	}
	if storedGroup == nil || *storedGroup != groupID {
		t.Errorf("stored group = %v, want %s", storedGroup, groupID)
	}
	if state := s.stateOf(session); state != "saved" {
		t.Errorf("session state = %s, want saved", state)
	}
	_, draft := s.revisions(session)
	closed := s.put(t, minhID, session, edit(draft, saturday, stopJSON("", "p001", 540, 600, "")))
	if closed.Code != http.StatusConflict || problemType(t, closed) != "planning-session-closed" {
		t.Errorf("edit of the saved draft = %d %s, want 409 planning-session-closed", closed.Code, closed.Body.String())
	}
}

// FEAT-004-T05.3-AC-02: personal caps are stored for the participants who have
// one and appear nowhere in the response. The replay half of the criterion,
// that a replay body carries no cap either, is proved with the replay in
// FEAT-004-T05.5.
func TestSaveAGroupScheduleStoresEachParticipantsOwnCapAndNeverReturnsIt(t *testing.T) {
	s := newGroupSaveServer(t)
	s.exec(`UPDATE group_memberships SET personal_cap_vnd = 800000 WHERE group_id = $1 AND account_id = $2`, groupID, linhID)
	s.exec(`UPDATE group_memberships SET personal_cap_vnd = 400000 WHERE group_id = $1 AND account_id = $2`, groupID, anID)
	session := s.groupDraft(t, minhID, []string{linhID, minhID}, "p001", optionP001D1)
	review := s.reviewAs(t, minhID, session)

	response := s.save(t, minhID, groupSaveKey, review.body())

	s.documentedAs(t, schedulesItem, "post", "201", response)
	caps := map[string]*int64{}
	rows, err := s.conn.Query(s.ctx, `SELECT account_id::text, personal_cap_vnd FROM schedule_participants`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var account string
		var capAtAcceptance *int64
		if err := rows.Scan(&account, &capAtAcceptance); err != nil {
			t.Fatal(err)
		}
		caps[account] = capAtAcceptance
	}
	if len(caps) != 2 || caps[linhID] == nil || *caps[linhID] != 800_000 || caps[minhID] != nil {
		t.Errorf("stored caps = %v, want 800000 for Linh, none for Minh and no row for An", caps)
	}
	if _, found := caps[anID]; found {
		t.Errorf("An is not a participant and has a row")
	}
	for _, leak := range []string{"800000", "400000"} {
		if strings.Contains(response.Body.String(), leak) {
			t.Errorf("the response contains %s: %s", leak, response.Body.String())
		}
	}
}

// FEAT-004-T05.3-AC-03: a creator who deselects herself saves a schedule for
// the other members.
func TestSaveAGroupScheduleThatLeavesTheCreatorOut(t *testing.T) {
	s := newGroupSaveServer(t)
	session := s.groupDraft(t, linhID, []string{minhID, anID}, "p015", "")
	review := s.reviewAs(t, linhID, session)

	response := s.save(t, linhID, groupSaveKey, review.body())

	s.documentedAs(t, schedulesItem, "post", "201", response)
	body := decode(t, response)
	if got := participantIDs(body); !reflect.DeepEqual(got, []string{minhID, anID}) {
		t.Errorf("participants = %v, want Minh and An", got)
	}
	if body["creatorDisplayName"] != "Linh" {
		t.Errorf("creatorDisplayName = %v, want Linh", body["creatorDisplayName"])
	}
}

// FEAT-004-T05.3-AC-04: a group budget cut after the draft was evaluated is
// applied at Save, which saves nothing and leaves the session as it was.
func TestSaveAGroupScheduleAppliesABudgetCutMadeAfterTheEvaluation(t *testing.T) {
	s := newGroupSaveServer(t)
	session := s.groupDraft(t, minhID, []string{linhID, minhID}, "p015", optionP015D9)
	review := s.reviewAs(t, minhID, session)
	if !review.saveable || review.totalVnd != 2_800_000 {
		t.Fatalf("the draft is saveable %t and totals %v, want saveable at 2800000", review.saveable, review.totalVnd)
	}
	s.exec(`UPDATE travel_groups SET budget_vnd = 2500000 WHERE id = $1`, groupID)

	response := s.save(t, minhID, groupSaveKey, review.body())

	s.documentedAs(t, schedulesItem, "post", "422", response)
	if problemType(t, response) != "schedule-invalid" {
		t.Errorf("problem = %s, want schedule-invalid", problemType(t, response))
	}
	if codes := problemViolationCodes(decode(t, response)); !slices.Contains(codes, "groupBudgetExceeded") {
		t.Errorf("violations = %v, want groupBudgetExceeded", codes)
	}
	s.assertNothingSaved(t, review)
}

// FEAT-004-T05.3-AC-05: a participant suspended after the draft was evaluated
// is refused at Save, and the Save goes through once the creator removes them.
func TestSaveAGroupScheduleRefusesAParticipantSuspendedAfterTheEvaluation(t *testing.T) {
	s := newGroupSaveServer(t)
	session := s.groupDraft(t, linhID, []string{linhID, minhID}, "p015", "")
	review := s.reviewAs(t, linhID, session)
	s.exec(`UPDATE accounts SET status = 'suspended' WHERE id = $1`, minhID)

	refused := s.save(t, linhID, groupSaveKey, review.body())

	s.documentedAs(t, schedulesItem, "post", "422", refused)
	body := decode(t, refused)
	if problemType(t, refused) != "schedule-invalid" || !reflect.DeepEqual(problemViolationCodes(body), []string{"participantIneligible"}) {
		t.Errorf("problem %s with violations %v, want schedule-invalid with participantIneligible", problemType(t, refused), problemViolationCodes(body))
	}
	if who := body["violations"].([]any)[0].(map[string]any)["participantId"]; who != minhID {
		t.Errorf("the violation names %v, want Minh", who)
	}
	s.assertNothingSaved(t, review)

	input, _ := s.revisions(session)
	if removed := s.patch(t, linhID, session, change(input, participantsJSON(linhID))); removed.Code != http.StatusOK {
		t.Fatalf("remove Minh = %d %s", removed.Code, removed.Body.String())
	}
	corrected := s.reviewAs(t, linhID, session)
	saved := s.save(t, linhID, groupSaveKey, corrected.body())

	s.documentedAs(t, schedulesItem, "post", "201", saved)
	if got := participantIDs(decode(t, saved)); !reflect.DeepEqual(got, []string{linhID}) {
		t.Errorf("participants = %v, want Linh alone", got)
	}
}

// FEAT-004-T05.3-AC-06: a Save by a creator who has left the group saves
// nothing and answers 404 planning-session-not-found: the group's session is no
// longer theirs to reach. The creator is Linh, so the fixture hands the
// organizer role to Minh first: an organizer cannot leave.
func TestSaveAGroupScheduleOfACreatorWhoLeftTheGroupSavesNothing(t *testing.T) {
	s := newGroupSaveServer(t)
	session := s.groupDraft(t, linhID, []string{linhID, minhID}, "p015", "")
	review := s.reviewAs(t, linhID, session)
	s.exec(`UPDATE travel_groups SET organizer_account_id = $2 WHERE id = $1`, groupID, minhID)
	s.exec(`DELETE FROM group_memberships WHERE group_id = $1 AND account_id = $2`, groupID, linhID)

	response := s.save(t, linhID, groupSaveKey, review.body())

	s.documentedAs(t, schedulesItem, "post", "404", response)
	if got := problemType(t, response); got != "planning-session-not-found" {
		t.Errorf("save after leaving the group: %s, want planning-session-not-found", got)
	}
	s.assertNothingSaved(t, review)
}
