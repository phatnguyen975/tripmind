//go:build integration

package planningintegration

import (
	"net/http"
	"reflect"
	"testing"
)

const (
	scheduleItem = "paths/planning/schedule.yaml"
	// unknownScheduleID is well formed and names no schedule.
	unknownScheduleID = "6a1f0c52-8d3b-4e7a-9c14-2b5d7e9f3a60"
)

// savedIndividual has Linh save the draft of the spec in English and returns
// the schedule identifier and the body of the Save's 201 response.
func (s *startServer) savedIndividual(t *testing.T) (string, map[string]any) {
	t.Helper()
	session, _, _ := s.linhsSpecDraft(t)
	response := s.save(t, linhID, saveKey, s.review(t, session).body(), "Accept-Language: en")
	if response.Code != http.StatusCreated {
		t.Fatalf("save = %d %s", response.Code, response.Body.String())
	}
	body := decode(t, response)
	return body["scheduleId"].(string), body
}

// FEAT-004-T06.2-AC-01: Linh reads her individual schedule and gets what her
// Save answered, with no group and no budget status.
func TestViewAnIndividualScheduleAsItsCreator(t *testing.T) {
	s := newSaveServer(t)
	id, saved := s.savedIndividual(t)

	response := s.send(t, http.MethodGet, "/schedules/"+id, linhID)

	s.documentedAs(t, scheduleItem, "get", "200", response)
	body := decode(t, response)
	if !reflect.DeepEqual(body, saved) {
		t.Errorf("GET body differs from the Save's 201 body:\n got %v\nwant %v", body, saved)
	}
	if body["scope"] != "individual" || body["mode"] != "manual" || body["group"] != nil || body["budgetStatus"] != nil {
		t.Errorf("scope, mode, group, budgetStatus = %v, %v, %v, %v", body["scope"], body["mode"], body["group"], body["budgetStatus"])
	}
	if body["totalVnd"] != float64(90_000) || body["budgetAtAcceptanceVnd"] != float64(1_000_000) {
		t.Errorf("total %v, budget at acceptance %v, want 90000 and 1000000", body["totalVnd"], body["budgetAtAcceptanceVnd"])
	}
}

// FEAT-004-T06.2-AC-02: another eligible member, an unknown schedule and a
// malformed identifier are the same 404 and say nothing about the schedule.
func TestViewAScheduleOfSomeoneElseOrUnknownIsNotFound(t *testing.T) {
	s := newSaveServer(t)
	id, _ := s.savedIndividual(t)

	var first string
	for name, request := range map[string]struct{ account, target string }{
		"another member's schedule":     {minhID, "/schedules/" + id},
		"unknown schedule for Minh":     {minhID, "/schedules/" + unknownScheduleID},
		"unknown schedule for Linh":     {linhID, "/schedules/" + unknownScheduleID},
		"malformed identifier for Minh": {minhID, "/schedules/not-a-uuid"},
		"malformed identifier for Linh": {linhID, "/schedules/not-a-uuid"},
	} {
		response := s.send(t, http.MethodGet, request.target, request.account)
		s.documentedAs(t, scheduleItem, "get", "404", response)
		if got := problemType(t, response); got != "schedule-not-found" {
			t.Errorf("%s: problem %q, want schedule-not-found", name, got)
		}
		if first == "" {
			first = response.Body.String()
		} else if response.Body.String() != first {
			t.Errorf("%s: body %s differs from %s", name, response.Body.String(), first)
		}
	}
}

// FEAT-004-T06.2-AC-03: an account that is not an active member gets 403 before
// any lookup, whatever the identifier, and a request without a token gets 401.
func TestViewRefusesAnAccountThatIsNotAnActiveMemberBeforeAnyLookup(t *testing.T) {
	s := newSaveServer(t)
	s.seedSaigonWeekend()
	id, _ := s.savedIndividual(t)
	s.exec(`UPDATE accounts SET status = 'suspended' WHERE id = $1`, anID)

	for name, request := range map[string]struct{ account, target string }{
		"suspended An, saved schedule":    {anID, "/schedules/" + id},
		"suspended An, unknown schedule":  {anID, "/schedules/" + unknownScheduleID},
		"administrator, saved schedule":   {adminID, "/schedules/" + id},
		"administrator, unknown schedule": {adminID, "/schedules/" + unknownScheduleID},
		"administrator, malformed":        {adminID, "/schedules/not-a-uuid"},
	} {
		response := s.send(t, http.MethodGet, request.target, request.account)
		s.documentedAs(t, scheduleItem, "get", "403", response)
		if got := problemType(t, response); got != "access-denied" {
			t.Errorf("%s: problem %q, want access-denied", name, got)
		}
	}
	for _, target := range []string{"/schedules/" + id, "/schedules/" + unknownScheduleID} {
		s.documentedAs(t, scheduleItem, "get", "401", s.send(t, http.MethodGet, target, ""))
	}
}

// FEAT-004-T06.2-AC-04: with no active release the schedule is still read, from
// the release it was accepted with.
func TestViewWithoutAnActiveReleaseReadsTheAcceptedRelease(t *testing.T) {
	s := newSaveServer(t)
	id, saved := s.savedIndividual(t)
	s.exec(`UPDATE checked_releases SET is_active = false`)

	response := s.send(t, http.MethodGet, "/schedules/"+id, linhID)

	s.documentedAs(t, scheduleItem, "get", "200", response)
	body := decode(t, response)
	if release, _ := body["release"].(map[string]any); release["version"] != "hcm-r1" {
		t.Errorf("release = %v, want version hcm-r1", body["release"])
	}
	if !reflect.DeepEqual(body, saved) {
		t.Errorf("GET body differs from the Save's body, so a name or option did not come from the accepted release:\n got %v\nwant %v", body, saved)
	}
}
