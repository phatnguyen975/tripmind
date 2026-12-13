//go:build integration

package planningintegration

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// draftOfStop is a stored draft of the one stop at p001 with the selections.
func draftOfStop(head, selections string) string {
	return `{` + head + `,"itinerary":[{"date":"2026-12-12","stops":[{"stopId":"` + stopP001 +
		`","placeId":"p001","startMinute":540,"endMinute":630,"selections":` + selections + `}]}]}`
}

// agentHead is the version and provenance of an Agent Mode draft of the run.
func agentHead(runID string) string {
	return `"v":2,"provenance":{"runId":"` + runID + `","selectionRevision":1,"resultRevision":7}`
}

// newConfirmedRun is a group Agent Mode workspace at draft revision 3 whose
// run has a sealed selection revision 1 and has supplied no draft yet.
func newConfirmedRun(t *testing.T, configure ...func(*serverConfig)) (proposalRead, postgres.PlanningSessions) {
	t.Helper()
	p := newSelection(t, configure...)
	p.confirm(t, "202", 1)
	p.exec(`UPDATE planning_sessions SET draft_run_id = NULL WHERE id = $1`, readOne)
	return p, postgres.PlanningSessions{Pool: p.pool, AgentModeEnabled: true}
}

// persistAgentDraft stores the draft as a result of the run left it.
func persistAgentDraft(p proposalRead, draft string) {
	p.exec(`UPDATE planning_sessions SET draft = $2::jsonb, draft_run_id = $3 WHERE id = $1`, readOne, draft, p.runID)
}

// requireStoredDraft checks the stored draft, its revision and its run pointer
// in one row. An empty run means no pointer.
func requireStoredDraft(s *startServer, id, draft string, revision int, runID string) {
	s.t.Helper()
	var matches bool
	var stored string
	if err := s.conn.QueryRow(s.ctx, `SELECT draft = $2::jsonb AND draft_revision = $3
		AND draft_run_id IS NOT DISTINCT FROM NULLIF($4, '')::uuid,
		concat_ws(' ', draft::text, draft_revision, coalesce(draft_run_id::text, 'no run'))
		FROM planning_sessions WHERE id = $1`, id, draft, revision, runID).Scan(&matches, &stored); err != nil {
		s.t.Fatal(err)
	}
	if !matches {
		s.t.Errorf("stored = %s\nwant %s %d %q", stored, draft, revision, runID)
	}
}

// FEAT-006-T05.4-AC-01: a version 1 draft reads as unit selections in either
// mode without being rewritten, and a Manual Mode edit still writes version 1.
func TestAgentDraftReadsVersionOneAsUnits(t *testing.T) {
	s := newConfiguredServer(t, serverConfig{published: true, now: at(2026, time.December, 7, 10, 0), agentMode: true})
	stored := draftOfStop(`"v":1`, `[{"participantId":"`+linhID+`","optionIds":["p002-m2","p001-m1"]}]`)
	insertAgentWorkspace(s, sessionRow{id: readOne, draft: stored})
	s.insert(sessionRow{id: readTwo, draft: stored, updated: "2026-12-07T03:00:00Z"})
	store := postgres.PlanningSessions{Pool: s.pool, AgentModeEnabled: true}

	rowVersion := func(id string) (row string) {
		if err := s.conn.QueryRow(s.ctx, `SELECT xmin::text || draft::text FROM planning_sessions WHERE id = $1`, id).Scan(&row); err != nil {
			t.Fatal(err)
		}
		return row
	}
	want := []planning.DraftOption{{OptionID: "p002-m2", Quantity: 1}, {OptionID: "p001-m1", Quantity: 1}}
	for _, id := range []string{readOne, readTwo} {
		before := rowVersion(id)
		record, err := store.FindSession(s.ctx, linhID, id)
		if err != nil {
			t.Fatal(err)
		}
		if got := record.Draft.Itinerary[0].Stops[0].Selections[0].Selected(); !reflect.DeepEqual(got, want) {
			t.Errorf("%s selected = %+v, want %+v", id, got, want)
		}
		if after := rowVersion(id); after != before {
			t.Errorf("the read rewrote %s: %s, was %s", id, after, before)
		}
	}

	body := edit(1, saturday, stopJSON(stopP001, "p001", 540, 630, `[{"participantId":"`+linhID+`","optionIds":["p002-m2"]}]`))
	s.documentedAs(t, draftItem, "put", "200", s.put(t, linhID, readTwo, body))
	requireStoredDraft(s, readTwo, draftOfStop(`"v":1`, `[{"participantId":"`+linhID+`","optionIds":["p002-m2"]}]`), 2, "")
	s.documentedAs(t, draftItem, "put", "200", s.put(t, linhID, readOne, body))
	requireStoredDraft(s, readOne, draftOfStop(`"v":2`,
		`[{"participantId":"`+linhID+`","options":[{"optionId":"p002-m2","quantity":1}]}]`), 2, "")
}

// FEAT-006-T05.4-AC-02: order, quantities and provenance round-trip through
// PostgreSQL, and the same write points the session at the run.
func TestAgentDraftRoundTripsWithItsRun(t *testing.T) {
	p, store := newConfirmedRun(t)
	draft := planning.DraftDocument{
		V:          2,
		Provenance: &planning.DraftProvenance{RunID: p.runID, SelectionRevision: 1, ResultRevision: 7},
		Itinerary: []planning.DraftDate{{Date: "2026-12-12", Stops: []planning.DraftStop{{
			StopID: stopP001, PlaceID: "p001", StartMinute: 540, EndMinute: 630,
			Selections: []planning.DraftSelection{
				{ParticipantID: minhID, Options: []planning.DraftOption{{OptionID: "p002-m2", Quantity: 3}, {OptionID: "p001-m1", Quantity: 1}}},
				{ParticipantID: linhID, Options: []planning.DraftOption{{OptionID: "p001-m1", Quantity: 2}}},
			},
		}}}},
	}

	written, err := store.EditSession(p.ctx, planning.SessionEdit{
		SessionID: readOne, CreatorID: linhID, Basis: planning.DraftBasis, ExpectedRevision: 3,
		Draft: &draft, AdvanceDraft: true, Event: planning.EventDraftEdited, At: at(2026, time.December, 7, 10, 2)(),
	})
	if err != nil {
		t.Fatal(err)
	}
	read, err := store.FindSession(p.ctx, linhID, readOne)
	if err != nil {
		t.Fatal(err)
	}
	for name, got := range map[string]planning.SessionRecord{"write": written, "read": read} {
		if !reflect.DeepEqual(got.Draft, draft) {
			t.Errorf("%s draft = %+v\nwant %+v", name, got.Draft, draft)
		}
		if got.DraftRunID == nil || *got.DraftRunID != p.runID {
			t.Errorf("%s draft run = %v, want %s", name, got.DraftRunID, p.runID)
		}
	}
	requireStoredDraft(p.startServer, readOne, draftOfStop(agentHead(p.runID),
		`[{"participantId":"`+minhID+`","options":[{"optionId":"p002-m2","quantity":3},{"optionId":"p001-m1","quantity":1}]},`+
			`{"participantId":"`+linhID+`","options":[{"optionId":"p001-m1","quantity":2}]}]`), 4, p.runID)
}

// FEAT-006-T05.4-AC-03: a direct edit that keeps a stop preserves the
// provenance, and one that empties the itinerary clears it with the pointer.
func TestAgentDraftDirectEditKeepsThenClearsProvenance(t *testing.T) {
	p, _ := newConfirmedRun(t)
	persistAgentDraft(p, draftOfStop(agentHead(p.runID),
		`[{"participantId":"`+linhID+`","options":[{"optionId":"p002-m2","quantity":2}]}]`))

	kept := edit(3, saturday, stopJSON(stopP001, "p001", 570, 660, `[{"participantId":"`+linhID+`","optionIds":["p002-m2"]}]`))
	response := p.startServer.put(t, linhID, readOne, kept)
	p.documentedAs(t, draftItem, "put", "200", response)
	if got := decode(t, response)["draftRunId"]; got != p.runID {
		t.Errorf("draftRunId = %v, want %s", got, p.runID)
	}
	requireStoredDraft(p.startServer, readOne, `{`+agentHead(p.runID)+`,"itinerary":[{"date":"2026-12-12","stops":[{"stopId":"`+stopP001+
		`","placeId":"p001","startMinute":570,"endMinute":660,"selections":[{"participantId":"`+linhID+
		`","options":[{"optionId":"p002-m2","quantity":1}]}]}]}]}`, 4, p.runID)

	response = p.startServer.put(t, linhID, readOne, `{"draftRevision":4,"itinerary":[]}`)
	p.documentedAs(t, draftItem, "put", "200", response)
	if got := decode(t, response)["draftRunId"]; got != nil {
		t.Errorf("draftRunId = %v, want none", got)
	}
	requireStoredDraft(p.startServer, readOne, `{"v":2,"itinerary":[]}`, 5, "")
}

// FEAT-006-T05.4-AC-04: an input change keeps the draft and its provenance,
// and a write naming an earlier draft revision changes nothing.
func TestAgentDraftSurvivesInputChangeAndRefusesStaleWrites(t *testing.T) {
	p, store := newConfirmedRun(t)
	linhUnits := `{"participantId":"` + linhID + `","options":[{"optionId":"p002-m2","quantity":2}]}`
	draft := draftOfStop(agentHead(p.runID),
		`[`+linhUnits+`,{"participantId":"`+minhID+`","options":[{"optionId":"p002-m2","quantity":5}]}]`)
	persistAgentDraft(p, draft)

	p.documentedAs(t, sessionItem, "patch", "200", p.patch(t, linhID, readOne, change(1, `"startingPlaceId":"p001"`)))
	requireStoredDraft(p.startServer, readOne, draft, 3, p.runID)

	p.documentedAs(t, sessionItem, "patch", "200", p.patch(t, linhID, readOne, change(2, participantsJSON(linhID))))
	after := draftOfStop(agentHead(p.runID), `[`+linhUnits+`]`)
	requireStoredDraft(p.startServer, readOne, after, 4, p.runID)

	stale := planning.DraftDocument{V: 2, Itinerary: []planning.DraftDate{}}
	current, err := store.EditSession(p.ctx, planning.SessionEdit{
		SessionID: readOne, CreatorID: linhID, Basis: planning.DraftBasis, ExpectedRevision: 3,
		Draft: &stale, AdvanceDraft: true, Event: planning.EventDraftEdited, At: at(2026, time.December, 7, 10, 2)(),
	})
	if !errors.Is(err, planning.ErrRevisionStale) || current.Draft.Provenance == nil || current.Draft.Provenance.RunID != p.runID {
		t.Errorf("stale write = %+v, %v", current.Draft, err)
	}
	p.documentedAs(t, draftItem, "put", "409", p.startServer.put(t, linhID, readOne, `{"draftRevision":3,"itinerary":[]}`))
	requireStoredDraft(p.startServer, readOne, after, 4, p.runID)
}
