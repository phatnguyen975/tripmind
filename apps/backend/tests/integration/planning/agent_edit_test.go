//go:build integration

package planningintegration

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/dataimport"
)

// pricedRelease sells a 70,000 admission, a 15,000 add-on and a free entry at
// p001, and leaves the options of p002 other than p002-m2 unresolved.
func pricedRelease() release {
	spec := release1()
	spec.version = "hcm-r2"
	spec.effects = map[string]string{"p001-m1": "covers_visit", "p001-m2": "add_on", "p001-m3": "covers_visit", "p002-m2": "covers_visit"}
	spec.edit = func(r *dataimport.Checked) {
		for i := range r.Options {
			switch r.Options[i].ID {
			case "p001-m1":
				*r.Options[i].Price = 70000
			case "p001-m2":
				*r.Options[i].Price = 15000
			}
		}
	}
	return spec
}

// newAgentEditor is Linh's individual Agent Mode session and Manual Mode
// session, each with one empty stop at p001, over the priced release.
func newAgentEditor(t *testing.T) *startServer {
	t.Helper()
	s := newConfiguredServer(t, serverConfig{published: true, now: at(2026, time.December, 7, 10, 0), agentMode: true})
	s.publishRelease(pricedRelease())
	insertAgentWorkspace(s, sessionRow{id: readOne, draft: stoppedDraft})
	s.insert(sessionRow{id: readTwo, draft: stoppedDraft, updated: "2026-12-07T03:00:00Z"})
	return s
}

// linhEntry is Linh's selection entry with the fields.
func linhEntry(fields string) string { return `[{"participantId":"` + linhID + `",` + fields + `}]` }

// atMuseum edits the draft to the one stop at p001 with the selections.
func atMuseum(revision int, selections string) string {
	return edit(revision, saturday, stopJSON(stopP001, "p001", 540, 630, selections))
}

// optionsShown are the selected options of the first stop of a session body as
// "id xN", with "-" for no quantity.
func optionsShown(t *testing.T, body map[string]any) string {
	t.Helper()
	var shown []string
	for _, selection := range stopsOf(t, body)[0]["selections"].([]any) {
		for _, option := range selection.(map[string]any)["options"].([]any) {
			fields := option.(map[string]any)
			quantity := "-"
			if n, ok := fields["quantity"].(float64); ok {
				quantity = strconv.Itoa(int(n))
			}
			shown = append(shown, fields["optionId"].(string)+" x"+quantity)
		}
	}
	return strings.Join(shown, ", ")
}

// museumCost is the first participant's cost at the first stop of an evaluation.
func museumCost(evaluation map[string]any) map[string]any {
	return evaluation["stops"].([]any)[0].(map[string]any)["costs"].([]any)[0].(map[string]any)
}

func evaluationCodes(evaluation map[string]any) []string {
	var codes []string
	for _, violation := range evaluation["violations"].([]any) {
		codes = append(codes, violation.(map[string]any)["code"].(string))
	}
	return codes
}

// FEAT-006-T05.5-AC-01 and AC-06: two units of an add-on are stored, shown and
// priced; option IDs are one unit; Manual Mode shows no quantity.
func TestAgentEditHTTPPricesQuantities(t *testing.T) {
	s := newAgentEditor(t)

	response := s.put(t, linhID, readOne, atMuseum(1, linhEntry(`"options":[{"optionId":"p001-m1","quantity":1},{"optionId":"p001-m2","quantity":2}]`)))
	s.documentedAs(t, draftItem, "put", "200", response)
	body := decode(t, response)
	read := s.send(t, http.MethodGet, "/planning-sessions/"+readOne, linhID)
	s.documentedAs(t, sessionItem, "get", "200", read)
	for name, session := range map[string]map[string]any{"write": body, "read": decode(t, read)} {
		if shown := optionsShown(t, session); shown != "p001-m1 x1, p001-m2 x2" {
			t.Errorf("%s shows %s", name, shown)
		}
	}
	for name, evaluation := range map[string]map[string]any{"write": body["evaluation"].(map[string]any), "read": s.evaluationOf(t, readOne)} {
		cost := museumCost(evaluation)
		if cost["visitChargeVnd"] != float64(70000) || cost["addOnsVnd"] != float64(30000) || cost["totalVnd"] != float64(100000) || evaluation["totalVnd"] != float64(100000) {
			t.Errorf("%s evaluation = %v", name, cost)
		}
	}
	requireStoredDraft(s, readOne, draftOfStop(`"v":2`, linhEntry(`"options":[{"optionId":"p001-m1","quantity":1},{"optionId":"p001-m2","quantity":2}]`)), 2, "")

	s.documentedAs(t, evaluationItem, "get", "200", s.send(t, http.MethodGet, "/planning-sessions/"+readOne+"/evaluation", linhID))

	response = s.put(t, linhID, readOne, atMuseum(2, linhEntry(`"optionIds":["p001-m1","p001-m2"]`)))
	s.documentedAs(t, draftItem, "put", "200", response)
	if shown := optionsShown(t, decode(t, response)); shown != "p001-m1 x1, p001-m2 x1" {
		t.Errorf("option IDs show %s", shown)
	}

	manual := s.put(t, linhID, readTwo, atMuseum(1, linhEntry(`"optionIds":["p001-m1","p001-m2"]`)))
	s.documentedAs(t, draftItem, "put", "200", manual)
	for _, response := range []*httptest.ResponseRecorder{manual,
		s.send(t, http.MethodGet, "/planning-sessions/"+readTwo, linhID),
		s.send(t, http.MethodGet, "/planning-sessions/"+readTwo+"/evaluation", linhID)} {
		if strings.Contains(response.Body.String(), "quantity") {
			t.Errorf("Manual Mode response carries a quantity: %s", response.Body.String())
		}
	}
}

// FEAT-006-T05.5-AC-02: each draft without explicit visit evidence is stored
// and reported, and a checked zero-priced selection is complete.
func TestAgentEditHTTPReportsVisitEvidence(t *testing.T) {
	church := func(revision int) string {
		return edit(revision, saturday, stopJSON("", "p015", 540, 630, ""))
	}
	for name, tc := range map[string]struct {
		body     string
		has, not []string
		total    any
	}{
		"listed admission only": {atMuseum(1, linhEntry(`"options":[{"optionId":"p001-m2","quantity":1}]`)),
			[]string{"agentAdmissionRequired"}, []string{"agentSelectionRequired"}, nil},
		"listed free price only": {church(1), []string{"agentSelectionRequired"}, []string{"agentAdmissionRequired"}, nil},
		"checked zero-priced entry": {atMuseum(1, linhEntry(`"optionIds":["p001-m3"]`)),
			nil, []string{"agentSelectionRequired", "agentAdmissionRequired", "optionUnresolved", "visitChargeUnresolved"}, float64(0)},
		"unresolved option": {edit(1, saturday, stopJSON("", "p002", 540, 630, linhEntry(`"optionIds":["p002-m1"]`))),
			[]string{"optionUnresolved"}, []string{"agentSelectionRequired"}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			s := newAgentEditor(t)

			s.documentedAs(t, draftItem, "put", "200", s.put(t, linhID, readOne, tc.body))

			evaluation := s.evaluationOf(t, readOne)
			codes := strings.Join(evaluationCodes(evaluation), " ")
			for _, code := range tc.has {
				if !strings.Contains(codes, code) {
					t.Errorf("codes = %s, want %s", codes, code)
				}
			}
			for _, code := range tc.not {
				if strings.Contains(codes, code) {
					t.Errorf("codes = %s, want no %s", codes, code)
				}
			}
			if got := museumCost(evaluation)["totalVnd"]; got != tc.total {
				t.Errorf("stop total = %v, want %v", got, tc.total)
			}
			if _, draft := s.revisions(readOne); draft != 2 || evaluation["saveable"] != (tc.has == nil && len(codes) == 0) {
				t.Errorf("revision %d, saveable %v with %s", draft, evaluation["saveable"], codes)
			}
		})
	}
}

// FEAT-006-T05.5-AC-03: an unacceptable quantity write changes nothing, and the
// documented order of checks holds.
func TestAgentEditHTTPRefusesUnacceptableQuantities(t *testing.T) {
	s := newAgentEditor(t)
	state := func(id string) (row string) {
		if err := s.conn.QueryRow(s.ctx, `SELECT concat_ws(' ', p.draft::text, p.draft_revision, p.draft_run_id::text,
			(SELECT count(*) FROM planning_events e WHERE e.session_id = p.id), p.updated_at)
			FROM planning_sessions p WHERE p.id = $1`, id).Scan(&row); err != nil {
			t.Fatal(err)
		}
		return row
	}
	quantity := func(value string) string {
		return linhEntry(`"options":[{"optionId":"p001-m1","quantity":1},{"optionId":"p001-m2","quantity":` + value + `}]`)
	}
	const at = "/itinerary/0/stops/0/selections/0"
	for name, tc := range map[string]struct{ id, selections, pointer string }{
		"repeated option": {readOne, `[{"participantId":"` + linhID + `","optionIds":["p001-m2"]},{"participantId":"` + linhID +
			`","options":[{"optionId":"p001-m2","quantity":2}]}]`, "/itinerary/0/stops/0/selections/1/options/0/optionId"},
		"quantity zero":          {readOne, quantity("0"), at + "/options/1/quantity"},
		"quantity above the max": {readOne, quantity("9007199254740992"), at + "/options/1/quantity"},
		"amount above the limit": {readOne, quantity("9007199254740991"), at + "/options/1/quantity"},
		"options in Manual Mode": {readTwo, quantity("1"), at + "/options"},
	} {
		t.Run(name, func(t *testing.T) {
			before := state(tc.id)

			response := s.put(t, linhID, tc.id, atMuseum(1, tc.selections))

			s.documentedAs(t, draftItem, "put", "422", response)
			errors, _ := decode(t, response)["errors"].([]any)
			if len(errors) != 1 || errors[0].(map[string]any)["pointer"] != tc.pointer {
				t.Errorf("errors = %v, want one at %s", errors, tc.pointer)
			}
			if after := state(tc.id); after != before {
				t.Errorf("stored = %s, was %s", after, before)
			}
		})
	}

	if got := problemType(t, s.put(t, linhID, readOne, atMuseum(9, quantity("0")))); got != "planning-revision-stale" {
		t.Errorf("stale and unreadable = %s", got)
	}
	s.exec(`UPDATE planning_sessions SET state = 'cancelled' WHERE id = $1`, readTwo)
	if got := problemType(t, s.put(t, linhID, readTwo, atMuseum(1, quantity("1")))); got != "planning-session-closed" {
		t.Errorf("closed and Manual options = %s", got)
	}
}

// FEAT-006-T05.5-AC-04: a pinned place is replaced by a removed one without a
// new confirmation.
func TestAgentEditHTTPReplacesAPinnedPlace(t *testing.T) {
	p := newSelection(t)
	p.replace(t, "200", selectionJSON(1, []string{"p001"}, []string{"p002"}))
	p.confirm(t, "202", 2)
	head := `"v":2,"provenance":{"runId":"` + p.runID + `","selectionRevision":2,"resultRevision":7}`
	persistAgentDraft(p, draftOfStop(head, `[]`))
	confirmation := `SELECT concat_ws(' ', r.selection_revision, c.confirmed_at, c.pinned_place_ids::text,
		c.removed_place_ids::text, c.confirmation_digest::text, r.state, r.stage_revision)
		FROM agent_runs r JOIN agent_candidate_selections c
		ON c.run_id = r.id AND c.selection_revision = r.selection_revision WHERE r.id = $1`
	before := p.scan(t, confirmation)

	choices := `[{"participantId":"` + linhID + `","options":[{"optionId":"p002-m2","quantity":1}]},` +
		`{"participantId":"` + minhID + `","options":[{"optionId":"p002-m2","quantity":1}]}]`
	response := p.startServer.put(t, linhID, readOne, edit(3, saturday, stopJSON("", "p002", 540, 630, choices)))
	p.documentedAs(t, draftItem, "put", "200", response)

	body := decode(t, response)
	if shown := optionsShown(t, body); shown != "p002-m2 x1, p002-m2 x1" || body["evaluationStatus"] != "available" || body["draftRunId"] != p.runID {
		t.Errorf("edit shows %s, status %v, run %v", shown, body["evaluationStatus"], body["draftRunId"])
	}
	var kept bool
	if err := p.conn.QueryRow(p.ctx, `SELECT draft -> 'provenance' = $2::jsonb -> 'provenance'
		AND draft #>> '{itinerary,0,stops,0,placeId}' = 'p002' FROM planning_sessions WHERE id = $1`,
		readOne, `{`+head+`}`).Scan(&kept); err != nil || !kept {
		t.Errorf("market stored with its provenance = %t, %v", kept, err)
	}
	if after := p.scan(t, confirmation); after != before {
		t.Errorf("confirmation = %s, was %s", after, before)
	}
}

// FEAT-006-T05.5-AC-05: after the starting point and dates change, the draft is
// still edited and evaluated against them.
func TestAgentEditHTTPContinuesAfterInputsChange(t *testing.T) {
	p, _ := newConfirmedRun(t)
	persistAgentDraft(p, draftOfStop(agentHead(p.runID), `[]`))
	p.documentedAs(t, sessionItem, "patch", "200",
		p.patch(t, linhID, readOne, change(1, `"startingPlaceId":"p001","days":`+week("2026-12-19", 1))))

	choices := linhEntry(`"options":[{"optionId":"p002-m2","quantity":1}]`)
	response := p.startServer.put(t, linhID, readOne, edit(3, "2026-12-19", stopJSON(stopP001, "p002", 540, 630, ""), stopJSON("", "p002", 660, 720, choices)))
	p.documentedAs(t, draftItem, "put", "200", response)

	evaluation := p.evaluationOf(t, readOne)
	if evaluation["inputRevision"] != float64(2) || evaluation["draftRevision"] != float64(4) || decode(t, response)["draftRunId"] != p.runID {
		t.Errorf("evaluation revisions %v/%v", evaluation["inputRevision"], evaluation["draftRevision"])
	}
	if codes := strings.Join(evaluationCodes(evaluation), " "); strings.Contains(codes, "outsideTripDates") || !strings.Contains(codes, "agentSelectionRequired") {
		t.Errorf("codes = %s", codes)
	}
	var kept bool
	if err := p.conn.QueryRow(p.ctx, `SELECT draft #>> '{provenance,runId}' = draft_run_id::text
		AND draft #>> '{itinerary,0,stops,1,selections,0,options,0,quantity}' = '1'
		FROM planning_sessions WHERE id = $1`, readOne).Scan(&kept); err != nil || !kept {
		t.Errorf("quantity and provenance stored = %t, %v", kept, err)
	}
}

// FEAT-006-T05.5-AC-06: another participant of the group finds nothing, as for
// a session that does not exist.
func TestAgentEditHTTPHidesTheSessionFromOtherParticipants(t *testing.T) {
	p, _ := newConfirmedRun(t)
	const unknown = "99999999-9999-4999-8999-999999999999"
	for name, request := range map[string]func(id string) *httptest.ResponseRecorder{
		"draft": func(id string) *httptest.ResponseRecorder {
			return p.send(t, http.MethodGet, "/planning-sessions/"+id, minhID)
		},
		"evaluation": func(id string) *httptest.ResponseRecorder {
			return p.send(t, http.MethodGet, "/planning-sessions/"+id+"/evaluation", minhID)
		},
		"write": func(id string) *httptest.ResponseRecorder {
			return p.startServer.put(t, minhID, id, edit(3, saturday, stopJSON(stopP001, "p001", 540, 630, "")))
		},
	} {
		t.Run(name, func(t *testing.T) {
			hidden, missing := request(readOne), request(unknown)

			if hidden.Code != http.StatusNotFound || hidden.Body.String() != missing.Body.String() || strings.Contains(hidden.Body.String(), "p001") {
				t.Errorf("%d %s, unknown %d %s", hidden.Code, hidden.Body.String(), missing.Code, missing.Body.String())
			}
		})
	}
	if _, draft := p.startServer.revisions(readOne); draft != 3 {
		t.Errorf("draft revision = %d, want 3", draft)
	}
}
