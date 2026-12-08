//go:build integration

package planningintegration

import (
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
)

// creatorLeavesTheGroup hands the organizer role to Minh, since an organizer
// cannot leave, and removes Linh's membership.
func (s *startServer) creatorLeavesTheGroup() {
	s.t.Helper()
	s.exec(`UPDATE travel_groups SET organizer_account_id = $2 WHERE id = $1`, groupID, minhID)
	s.exec(`DELETE FROM group_memberships WHERE group_id = $1 AND account_id = $2`, groupID, linhID)
}

// assertScheduleForALeaver checks a schedule response read by a creator who is
// no longer a member: the schedule is the creator's own and is complete, and it
// shows nothing of the group as it is now, neither its name nor its status.
func assertScheduleForALeaver(t *testing.T, what string, got, original *httptest.ResponseRecorder) {
	t.Helper()
	body, first := decode(t, got), decode(t, original)
	if body["scheduleId"] != first["scheduleId"] || body["scope"] != "group" {
		t.Errorf("%s: scheduleId %v, scope %v, want %v and group", what, body["scheduleId"], body["scope"], first["scheduleId"])
	}
	if body["group"] != nil || body["budgetStatus"] != nil {
		t.Errorf("%s: group %v, budgetStatus %v, want neither for someone who left the group", what, body["group"], body["budgetStatus"])
	}
	for _, field := range []string{"participants", "itinerary", "totalVnd", "budgetAtAcceptanceVnd", "creatorDisplayName", "release", "days", "startingPlace", "savedAt", "warnings"} {
		if !reflect.DeepEqual(body[field], first[field]) {
			t.Errorf("%s: %s = %v, want the accepted %v", what, field, body[field], first[field])
		}
	}
	for _, leak := range []string{"800000", "400000"} {
		if strings.Contains(got.Body.String(), leak) {
			t.Errorf("%s contains %s: %s", what, leak, got.Body.String())
		}
	}
}

// A creator who left the group after the Save committed still gets the original
// schedule on a replay, as the contract promises, without the group's name or
// its current status, which only members see.
func TestSaveReplayForACreatorWhoLeftTheGroupAfterTheSave(t *testing.T) {
	s := newGroupSaveServer(t)
	s.exec(`UPDATE group_memberships SET personal_cap_vnd = 800000 WHERE group_id = $1 AND account_id = $2`, groupID, linhID)
	s.exec(`UPDATE group_memberships SET personal_cap_vnd = 400000 WHERE group_id = $1 AND account_id = $2`, groupID, anID)
	session := s.groupDraft(t, linhID, []string{linhID, minhID}, "p001", optionP001D1)
	review := s.reviewAs(t, linhID, session)
	first := s.save(t, linhID, groupSaveKey, review.body())
	s.documentedAs(t, schedulesItem, "post", "201", first)
	s.creatorLeavesTheGroup()

	replay := s.save(t, linhID, groupSaveKey, review.body())

	s.documentedAs(t, schedulesItem, "post", "200", replay)
	assertScheduleForALeaver(t, "the replay", replay, first)
	if n := s.countRows(`SELECT count(*) FROM schedules`); n != 1 {
		t.Errorf("schedules = %d, want 1", n)
	}
}

// A creator who leaves between the commit and the response gets the committed
// schedule in the same shape, not a 500 for a Save that is already stored.
func TestSaveResponseForACreatorWhoLeftTheGroupBeforeItIsBuilt(t *testing.T) {
	probe := &saveProbe{}
	s := newGroupSaveServerWith(t, probe.hook)
	session := s.groupDraft(t, linhID, []string{linhID, minhID}, "p001", optionP001D1)
	review := s.reviewAs(t, linhID, session)
	probe.pause(postgres.SavePointAfterCommit)
	saved := asyncSave(func() *httptest.ResponseRecorder { return s.save(t, linhID, groupSaveKey, review.body()) })
	probe.waitFor(t, postgres.SavePointAfterCommit, 1)

	s.creatorLeavesTheGroup()
	probe.resume()

	response := awaitSave(t, saved)
	s.documentedAs(t, schedulesItem, "post", "201", response)
	id := decode(t, response)["scheduleId"].(string)
	if got := response.Header().Get("Location"); got != "/schedules/"+id {
		t.Errorf("Location = %q, want /schedules/%s", got, id)
	}
	if state := s.stateOf(session); state != "saved" {
		t.Errorf("session state = %s, want saved", state)
	}
	replay := s.save(t, linhID, groupSaveKey, review.body())
	s.documentedAs(t, schedulesItem, "post", "200", replay)
	assertScheduleForALeaver(t, "the response", response, replay)
}

// A creator who leaves after the Save validated, before its transaction locks
// the group, gets the same 404 and nothing is saved.
func TestSaveByACreatorWhoLeftTheGroupAfterValidationIsNotFound(t *testing.T) {
	probe := &saveProbe{}
	s := newGroupSaveServerWith(t, probe.hook)
	session := s.groupDraft(t, linhID, []string{linhID, minhID}, "p015", "")
	review := s.reviewAs(t, linhID, session)
	probe.pause(postgres.SavePointAfterValidation)
	saved := asyncSave(func() *httptest.ResponseRecorder { return s.save(t, linhID, groupSaveKey, review.body()) })
	probe.waitFor(t, postgres.SavePointAfterValidation, 1)

	s.creatorLeavesTheGroup()
	probe.resume()

	response := awaitSave(t, saved)
	s.documentedAs(t, schedulesItem, "post", "404", response)
	if got := problemType(t, response); got != "planning-session-not-found" {
		t.Errorf("answer = %s, want planning-session-not-found", got)
	}
	s.assertNothingSaved(t, review)
}
