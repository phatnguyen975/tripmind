//go:build integration

package planningintegration

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/dataimport"
)

const newYear = "2027-01-01"

// newYearRequest is Linh's individual trip of 2027-01-01, a public holiday.
const newYearRequest = `{"v":1,"days":[{"date":"2027-01-01","opensAtMinute":480,"closesAtMinute":1260}],` +
	`"startingPlaceId":"p017","individualBudgetVnd":1000000,"participantIds":["` + linhID + `"]}`

// sellingRelease is the priced release with a free entry and a parking add-on
// at p015, changed by edit.
func sellingRelease(version string, edit func(*dataimport.Checked), holidays ...holidayHours) release {
	spec := pricedRelease()
	priced := spec.edit
	spec.version, spec.holidays = version, holidays
	spec.effects["p015-m1"], spec.effects["p015-m2"] = "covers_visit", "add_on"
	spec.edit = func(r *dataimport.Checked) {
		priced(r)
		if edit != nil {
			edit(r)
		}
	}
	return spec
}

func linhOptions(options ...string) string {
	entries := make([]string, 0, len(options)/2)
	for i := 0; i < len(options); i += 2 {
		entries = append(entries, `{"optionId":"`+options[i]+`","quantity":`+options[i+1]+`}`)
	}
	return linhEntry(`"options":[` + strings.Join(entries, ",") + `]`)
}

// agentSaver is Linh's Agent Mode workspace over the selling release with a
// controlled forecast of little rain.
func agentSaver(t *testing.T, request string, holidays ...holidayHours) (*startServer, *forecasts) {
	t.Helper()
	spec := sellingRelease("hcm-r2", nil, holidays...)
	source := &forecasts{forecast: forecastOn(controlledNow)}
	s := newConfiguredServer(t, serverConfig{
		published: true, now: at(2026, time.December, 7, 10, 0), agentMode: true, release: &spec, source: source,
	})
	insertAgentWorkspace(s, sessionRow{id: readOne, request: request})
	return s, source
}

// draftStops replaces the draft of the session with the stops of one date.
func (s *startServer) draftStops(t *testing.T, session string, revision int, date string, stops ...string) {
	t.Helper()
	s.documentedAs(t, draftItem, "put", "200", s.put(t, linhID, session, edit(revision, date, stops...)))
}

// problemCodes are the violation codes of a schedule-invalid response.
func problemCodes(body map[string]any) []string {
	var codes []string
	violations, _ := body["violations"].([]any)
	for _, violation := range violations {
		codes = append(codes, violation.(map[string]any)["code"].(string))
	}
	return codes
}

func warningCodesOf(warnings []map[string]any) []string {
	var codes []string
	for _, warning := range warnings {
		codes = append(codes, warning["code"].(string))
	}
	return codes
}

const storedWarningCodes = `SELECT COALESCE(string_agg(w->>'code', ',' ORDER BY w->>'code'), '')
	FROM schedule_revisions r, jsonb_array_elements(r.warnings) w`

// FEAT-006-T05.6-AC-01: Save judges a reviewed Agent draft by the evidence that
// is current when it runs.
func TestAgentSaveRechecksCurrentEvidence(t *testing.T) {
	museum := stopJSON("", "p001", 540, 630, linhOptions("p001-m1", "1", "p001-m2", "2"))
	history := stopJSON("", "p002", 540, 600, linhOptions("p002-m2", "1"))
	cathedral := stopJSON("", "p015", 540, 600, linhOptions("p015-m1", "1"))
	republish := func(edit func(*dataimport.Checked), holidays ...holidayHours) func(*startServer, *forecasts) {
		return func(s *startServer, _ *forecasts) { s.publishRelease(sellingRelease("hcm-r3", edit, holidays...)) }
	}
	rain := func(percent int) func(*startServer, *forecasts) {
		return func(_ *startServer, source *forecasts) {
			for hour := range source.forecast.RainPercent {
				source.forecast.RainPercent[hour] = percent
			}
		}
	}
	open := holidayHours{place: "p001", date: newYear, periods: [][]string{{"07:30", "17:30"}}}
	for name, test := range map[string]struct {
		date, request string
		holidays      []holidayHours
		stops         []string
		change        func(*startServer, *forecasts)
		// violation is the code of a refused Save, and warning the code an
		// accepted Save stores.
		violation, warning string
	}{
		"a break in opening periods": {stops: []string{history}, violation: "openingPeriod",
			change: republish(func(r *dataimport.Checked) {
				i := slices.IndexFunc(r.Places, func(p dataimport.Place) bool { return p.ID == "p002" })
				r.Places[i].Hours["sat"] = [][]string{{"08:00", "09:30"}, {"13:00", "17:00"}}
			})},
		"a gap shorter than the travel time": {violation: "travelGap",
			stops: []string{museum, stopJSON("", "p002", 650, 690, linhOptions("p002-m2", "1"))},
			change: republish(func(r *dataimport.Checked) {
				from, to := slices.Index(r.Travel.IDs, "p001"), slices.Index(r.Travel.IDs, "p002")
				*r.Travel.Minutes[from][to] = 45
			})},
		"a verified holiday closure": {date: newYear, request: newYearRequest, holidays: []holidayHours{open}, stops: []string{museum},
			violation: "holidayClosure", change: republish(nil, holidayHours{place: "p001", date: newYear})},
		"a holiday without verified hours": {date: newYear, request: newYearRequest, stops: []string{museum}, warning: "holidayHoursUnverified"},
		"61 percent rain":                  {stops: []string{cathedral}, change: rain(61), violation: "rain"},
		"60 percent rain":                  {stops: []string{cathedral}, change: rain(60)},
		"missing forecast hours": {stops: []string{cathedral}, warning: "forecastUnavailable",
			change: func(_ *startServer, source *forecasts) { clear(source.forecast.RainPercent) }},
		"a retired option": {stops: []string{museum}, violation: "optionNotInRelease",
			change: republish(func(r *dataimport.Checked) {
				r.Options = slices.DeleteFunc(r.Options, func(o dataimport.Option) bool { return o.ID == "p001-m2" })
			})},
	} {
		t.Run(name, func(t *testing.T) {
			if test.date == "" {
				test.date, test.request = saturday, individualRequest
			}
			s, source := agentSaver(t, test.request, test.holidays...)
			s.draftStops(t, readOne, 1, test.date, test.stops...)
			review := s.review(t, readOne)
			if !review.saveable {
				t.Fatalf("the reviewed draft is not valid: %v", s.evaluationOf(t, readOne)["violations"])
			}
			if test.change != nil {
				test.change(s, source)
			}
			before := s.snapshot(readOne)

			response := s.save(t, linhID, saveKey, review.body())

			if test.violation != "" {
				s.documentedAs(t, schedulesItem, "post", "422", response)
				if codes := problemCodes(decode(t, response)); problemType(t, response) != "schedule-invalid" || !slices.Contains(codes, test.violation) {
					t.Errorf("problem %s with %v, want schedule-invalid with %s", problemType(t, response), codes, test.violation)
				}
				s.assertUntouched(t, review, before)
				return
			}
			s.documentedAs(t, schedulesItem, "post", "201", response)
			if got := s.scalar(storedWarningCodes); got != test.warning {
				t.Errorf("stored warnings = %q, want %q", got, test.warning)
			}
		})
	}
}

// FEAT-006-T05.6-AC-01: a price change needs a new review of the quantities at
// the new price.
func TestAgentSaveAsksForAnotherReviewAfterAPriceChange(t *testing.T) {
	s, _ := agentSaver(t, individualRequest)
	s.draftStops(t, readOne, 1, saturday, stopJSON("", "p001", 540, 630, linhOptions("p001-m1", "1", "p001-m2", "2")))
	review := s.review(t, readOne)
	if review.totalVnd != 100_000 {
		t.Fatalf("reviewed total = %v, want 100000", review.totalVnd)
	}
	s.publishRelease(sellingRelease("hcm-r3", func(r *dataimport.Checked) {
		for i := range r.Options {
			if r.Options[i].ID == "p001-m2" {
				*r.Options[i].Price = 20_000
			}
		}
	}))
	before := s.snapshot(readOne)

	response := s.save(t, linhID, saveKey, review.body())

	s.documentedAs(t, schedulesItem, "post", "409", response)
	evaluation, _ := decode(t, response)["evaluation"].(map[string]any)
	if problemType(t, response) != "estimate-changed" || evaluation == nil || evaluation["totalVnd"] != float64(110_000) {
		t.Fatalf("problem %s with %v, want estimate-changed at 110000", problemType(t, response), evaluation)
	}
	s.assertUntouched(t, review, before)

	review.digest = evaluation["estimateDigest"].(string)
	s.documentedAs(t, schedulesItem, "post", "201", s.save(t, linhID, saveKey, review.body()))
	if got := s.scalar(`SELECT estimated_spend_vnd::text FROM schedule_participants`); got != "110000" {
		t.Errorf("accepted estimate = %s, want 110000", got)
	}
}

// FEAT-006-T05.6-AC-02: every row without complete visit evidence is refused,
// and a checked free entry is a complete zero estimate.
func TestAgentSaveRequiresExplicitVisitEvidence(t *testing.T) {
	for name, test := range map[string]struct {
		place, selections, violation string
	}{
		"a listed admission without a selection":  {"p001", linhOptions("p001-m2", "1"), "agentAdmissionRequired"},
		"a listed free price without a selection": {"p015", "[]", "agentSelectionRequired"},
		"unresolved charging evidence":            {"p002", linhOptions("p002-m1", "1"), "optionUnresolved"},
		"a checked free entry":                    {"p015", linhOptions("p015-m1", "1"), ""},
	} {
		t.Run(name, func(t *testing.T) {
			s, _ := agentSaver(t, individualRequest)
			s.draftStops(t, readOne, 1, saturday, stopJSON("", test.place, 540, 600, test.selections))
			review := s.review(t, readOne)
			before := s.snapshot(readOne)

			response := s.save(t, linhID, saveKey, review.body())

			if test.violation == "" {
				s.documentedAs(t, schedulesItem, "post", "201", response)
				if got := s.scalar(`SELECT estimated_spend_vnd::text FROM schedule_participants`); got != "0" {
					t.Errorf("accepted estimate = %s, want 0", got)
				}
				return
			}
			s.documentedAs(t, schedulesItem, "post", "422", response)
			if codes := problemCodes(decode(t, response)); !slices.Contains(codes, test.violation) {
				t.Errorf("violations = %v, want %s", codes, test.violation)
			}
			s.assertUntouched(t, review, before)
		})
	}
}

// FEAT-006-T05.6-AC-02: the lowest cap of the selected travelers applies, and
// the violation names neither the cap nor its holder.
func TestAgentSaveAppliesTheSelectedTravelersCap(t *testing.T) {
	const outsider = "88888888-8888-4888-8888-888888888888"
	s, _ := agentSaver(t, individualRequest)
	s.exec(`UPDATE planning_sessions SET group_id = $2, request = $3::jsonb WHERE id = $1`, readOne, groupID, groupRequest)
	s.exec(`INSERT INTO accounts (id, email, display_name, role, status, password_hash, activated_at)
		VALUES ($1, 'outsider@example.test', 'Outsider', 'member', 'active', 'hash', now())`, outsider)
	s.exec(`INSERT INTO group_memberships (group_id, account_id, joined_at, personal_cap_vnd) VALUES ($1, $2, now(), 50000)`, groupID, outsider)
	s.exec(`UPDATE group_memberships SET personal_cap_vnd = 100000 WHERE group_id = $1 AND account_id = $2`, groupID, linhID)
	s.exec(`UPDATE travel_groups SET budget_vnd = 300000 WHERE id = $1`, groupID)
	s.draftStops(t, readOne, 1, saturday, stopJSON("", "p001", 540, 630,
		`[{"participantId":"`+linhID+`","options":[{"optionId":"p001-m1","quantity":1},{"optionId":"p001-m2","quantity":1}]},`+
			`{"participantId":"`+minhID+`","options":[{"optionId":"p001-m1","quantity":1},{"optionId":"p001-m2","quantity":3}]}]`))
	review := s.review(t, readOne)
	before := s.snapshot(readOne)

	response := s.save(t, linhID, saveKey, review.body())

	s.documentedAs(t, schedulesItem, "post", "422", response)
	violations, _ := decode(t, response)["violations"].([]any)
	if len(violations) != 1 {
		t.Fatalf("violations = %v, want the one cap violation", violations)
	}
	violation := violations[0].(map[string]any)
	if violation["code"] != "participantCapExceeded" || violation["participantId"] != minhID {
		t.Errorf("violation = %v, want participantCapExceeded for Minh", violation)
	}
	shown := fmt.Sprint(violation)
	for _, private := range []string{"100000", "100,000", "100.000", linhID, "Linh"} {
		if strings.Contains(shown, private) {
			t.Errorf("the violation names %q: %s", private, shown)
		}
	}
	if strings.Contains(response.Body.String(), "100000") {
		t.Errorf("the response carries the cap: %s", response.Body.String())
	}
	s.assertUntouched(t, review, before)
}

// twoStopDraft is the draft of the run at p001, where each traveler takes the
// admission and their own number of the add-on, and then at p015 with its free
// entry.
func twoStopDraft(runID string, linhUnits, minhUnits int) string {
	museum := func(participant string, units int) string {
		return `{"participantId":"` + participant + `","options":[{"optionId":"p001-m1","quantity":1},{"optionId":"p001-m2","quantity":` + itoa(units) + `}]}`
	}
	free := func(participant string) string {
		return `{"participantId":"` + participant + `","options":[{"optionId":"p015-m1","quantity":1}]}`
	}
	return `{` + agentHead(runID) + `,"itinerary":[{"date":"2026-12-12","stops":[` +
		`{"stopId":"` + stopP001 + `","placeId":"p001","startMinute":540,"endMinute":630,"selections":[` +
		museum(linhID, linhUnits) + `,` + museum(minhID, minhUnits) + `]},` +
		`{"stopId":"` + stopP002 + `","placeId":"p015","startMinute":840,"endMinute":900,"selections":[` +
		free(linhID) + `,` + free(minhID) + `]}]}]}`
}

// FEAT-006-T05.6-AC-03: one transaction stores the quantities, estimates,
// warnings and origin of a confirmed run, though the run has a newer selection.
func TestAgentSaveStoresTheAcceptedRevisionWithItsRun(t *testing.T) {
	p, _ := newConfirmedRun(t)
	p.publishRelease(sellingRelease("hcm-r2", nil))
	persistAgentDraft(p, twoStopDraft(p.runID, 2, 2))
	p.exec(`INSERT INTO agent_candidate_selections (run_id, selection_revision, proposal, pinned_place_ids, removed_place_ids)
		SELECT run_id, 2, proposal, pinned_place_ids, removed_place_ids FROM agent_candidate_selections WHERE run_id = $1`, p.runID)
	p.exec(`UPDATE agent_runs SET selection_revision = 2 WHERE id = $1`, p.runID)
	review := p.review(t, readOne)
	if !review.saveable || len(review.warnings) == 0 {
		t.Fatalf("saveable %t with warnings %v, want a valid draft with a warning", review.saveable, review.warnings)
	}

	// A failure in the last statement leaves nothing of the Save.
	p.exec(`CREATE FUNCTION refuse_accepted() RETURNS trigger LANGUAGE plpgsql AS
		$$ BEGIN IF NEW.kind = 'save_accepted' THEN RAISE EXCEPTION 'injected'; END IF; RETURN NEW; END $$`)
	p.exec(`CREATE TRIGGER refuse_accepted BEFORE INSERT ON planning_events FOR EACH ROW EXECUTE FUNCTION refuse_accepted()`)
	if failed := p.save(t, linhID, saveKey, review.body()); failed.Code != http.StatusInternalServerError {
		t.Fatalf("Save with a failing event = %d %s", failed.Code, failed.Body.String())
	}
	// The run's own calendar pins stay. Only the rows of a Save are counted.
	if got := p.scalar(`SELECT concat_ws(' ', (SELECT count(*) FROM schedules), (SELECT count(*) FROM schedule_revisions),
		(SELECT count(*) FROM schedule_save_requests), (SELECT count(*) FROM planning_calendar_uses WHERE schedule_id IS NOT NULL),
		(SELECT state FROM planning_sessions WHERE id = $1))`, readOne); got != "0 0 0 0 open" {
		t.Errorf("after the failed Save = %s, want 0 0 0 0 open", got)
	}
	p.exec(`DROP TRIGGER refuse_accepted ON planning_events`)

	response := p.save(t, linhID, saveKey, review.body())

	p.documentedAs(t, schedulesItem, "post", "201", response)
	body := decode(t, response)
	if body["mode"] != "agent" || strings.Contains(response.Body.String(), p.runID) {
		t.Errorf("mode %v, response %s; want agent mode without the run", body["mode"], response.Body.String())
	}
	for what, got := range map[string][2]string{
		"quantities": {p.scalar(`SELECT string_agg(concat_ws(' ', account_id = $1, option_id, quantity), ', ' ORDER BY account_id = $1, option_id)
			FROM schedule_stop_options`, linhID),
			"f p001-m1 1, f p001-m2 2, f p015-m1 1, t p001-m1 1, t p001-m2 2, t p015-m1 1"},
		"estimates": {p.scalar(`SELECT string_agg(estimated_spend_vnd::text, ',') FROM schedule_participants`), "100000,100000"},
		"origin":    {p.scalar(`SELECT originating_run_id::text FROM schedule_revisions`), p.runID},
		"mode":      {p.scalar(`SELECT mode FROM schedules`), "agent"},
		"state":     {p.scalar(`SELECT state FROM planning_sessions WHERE id = $1`, readOne), "saved"},
		"events":    {p.scalar(`SELECT count(*)::text FROM planning_events WHERE session_id = $1 AND kind = 'save_accepted'`, readOne), "1"},
		"warnings":  {p.scalar(storedWarningCodes), strings.Join(slices.Sorted(slices.Values(warningCodesOf(review.warnings))), ",")},
	} {
		if got[0] != got[1] {
			t.Errorf("%s = %s, want %s", what, got[0], got[1])
		}
	}

	replay := p.save(t, linhID, saveKey, review.body())
	p.documentedAs(t, schedulesItem, "post", "200", replay)
	if decode(t, replay)["scheduleId"] != body["scheduleId"] || p.scalar(`SELECT count(*)::text FROM schedules`) != "1" {
		t.Errorf("replay = %s, want the one schedule %v", replay.Body.String(), body["scheduleId"])
	}
}

// FEAT-006-T05.6-AC-04: a draft edited away from its confirmed pins and
// removals saves without another confirmation.
func TestAgentSaveAcceptsADraftEditedAwayFromItsSelection(t *testing.T) {
	p := newSelection(t)
	p.replace(t, "200", selectionJSON(1, []string{"p001"}, []string{"p002"}))
	p.confirm(t, "202", 2)
	p.publishRelease(sellingRelease("hcm-r2", nil))
	persistAgentDraft(p, `{"v":2,"provenance":{"runId":"`+p.runID+`","selectionRevision":2,"resultRevision":7},`+
		`"itinerary":[{"date":"2026-12-12","stops":[{"stopId":"`+stopP001+`","placeId":"p001","startMinute":540,"endMinute":630,"selections":[]}]}]}`)
	p.draftStops(t, readOne, 3, saturday, stopJSON("", "p002", 540, 600,
		`[{"participantId":"`+linhID+`","options":[{"optionId":"p002-m2","quantity":1}]},`+
			`{"participantId":"`+minhID+`","options":[{"optionId":"p002-m2","quantity":1}]}]`))
	confirmations := p.scalar(`SELECT string_agg(concat_ws(' ', selection_revision, confirmed_at), ',') FROM agent_candidate_selections`)

	response := p.save(t, linhID, saveKey, p.review(t, readOne).body())

	p.documentedAs(t, schedulesItem, "post", "201", response)
	if got := p.scalar(`SELECT originating_run_id::text FROM schedule_revisions`); got != p.runID {
		t.Errorf("originating run = %s, want %s", got, p.runID)
	}
	if got := p.scalar(`SELECT string_agg(concat_ws(' ', selection_revision, confirmed_at), ',') FROM agent_candidate_selections`); got != confirmations {
		t.Errorf("confirmations = %s, were %s", got, confirmations)
	}
}

// FEAT-006-T05.6-AC-04: a draft with no agent material saves without a run.
func TestAgentSaveWithoutAgentMaterialHasNoOrigin(t *testing.T) {
	s, _ := agentSaver(t, individualRequest)
	s.draftStops(t, readOne, 1, saturday, stopJSON("", "p001", 540, 630, linhOptions("p001-m1", "1")))

	s.documentedAs(t, schedulesItem, "post", "201", s.save(t, linhID, saveKey, s.review(t, readOne).body()))

	if got := s.scalar(`SELECT concat_ws(' ', s.mode, COALESCE(r.originating_run_id::text, 'no run'))
		FROM schedules s JOIN schedule_revisions r ON r.schedule_id = s.id`); got != "agent no run" {
		t.Errorf("stored = %s, want agent no run", got)
	}
}

// FEAT-006-T05.6-AC-05: a cancelled session stays closed, another member finds
// nothing, and a creator who left the group no longer reaches the session.
func TestAgentSaveKeepsClosedAndPrivateSessions(t *testing.T) {
	s, _ := agentSaver(t, groupRequest)
	s.exec(`UPDATE planning_sessions SET group_id = $2 WHERE id = $1`, readOne, groupID)
	body := func(session string) string {
		return reviewed{session: session, input: 1, draft: 1, digest: "e1.reviewed"}.body()
	}

	other := s.save(t, minhID, saveKey, body(readOne))
	s.documentedAs(t, schedulesItem, "post", "404", other)
	unknown := s.save(t, minhID, saveKey, body(unknownID))
	if strings.ReplaceAll(other.Body.String(), readOne, "") != strings.ReplaceAll(unknown.Body.String(), unknownID, "") {
		t.Errorf("another member gets %s, an unknown session %s", other.Body.String(), unknown.Body.String())
	}

	s.documentedAs(t, cancelItem, "post", "200", s.send(t, http.MethodPost, "/planning-sessions/"+readOne+"/cancellation", linhID))
	closed := s.save(t, linhID, saveKey, body(readOne))
	s.documentedAs(t, schedulesItem, "post", "409", closed)
	if problemType(t, closed) != "planning-session-closed" {
		t.Errorf("cancelled session = %s", closed.Body.String())
	}

	s.exec(`UPDATE planning_sessions SET creator_id = $2 WHERE id = $1`, readOne, minhID)
	s.exec(`DELETE FROM group_memberships WHERE group_id = $1 AND account_id = $2`, groupID, minhID)
	s.documentedAs(t, schedulesItem, "post", "404", s.save(t, minhID, saveKey, body(readOne)))

	if got := s.scalar(`SELECT concat_ws(' ', (SELECT count(*) FROM schedules), (SELECT count(*) FROM schedule_save_requests))`); got != "0 0" {
		t.Errorf("schedules and save keys = %s, want none", got)
	}
}

// FEAT-006-T05.6-AC-06: a Manual Mode Save stores one unit and no run.
func TestAgentModeLeavesManualSaveUnchanged(t *testing.T) {
	s := newSaveServer(t)
	session, _, _ := s.linhsSpecDraft(t)
	review := s.review(t, session)
	if !strings.HasPrefix(review.digest, "e1.") {
		t.Fatalf("digest = %s", review.digest)
	}

	s.documentedAs(t, schedulesItem, "post", "201", s.save(t, linhID, saveKey, review.body()))

	if got := s.scalar(`SELECT concat_ws(' ', s.mode, COALESCE(r.originating_run_id::text, 'no run'),
		(SELECT string_agg(quantity::text, ',') FROM schedule_stop_options))
		FROM schedules s JOIN schedule_revisions r ON r.schedule_id = s.id`); got != "manual no run 1,1" {
		t.Errorf("stored = %s, want manual no run 1,1", got)
	}
}
