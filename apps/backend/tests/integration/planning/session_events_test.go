//go:build integration

package planningintegration

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// reportedEvents keeps the planning events that the stores report.
type reportedEvents struct {
	mu     sync.Mutex
	events []planning.SessionEvent
}

func (r *reportedEvents) record(_ context.Context, event planning.SessionEvent) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, event)
}

// assertReported checks that the stores reported exactly the events the
// session has stored, in order, and that each known mode is the given one.
func (s *startServer) assertReported(t *testing.T, session, mode string) {
	t.Helper()
	var want, got []string
	for _, event := range s.eventsOf(session) {
		var detail struct {
			Reason string   `json:"reason"`
			Codes  []string `json:"codes"`
		}
		if err := json.Unmarshal([]byte(event.detail), &detail); err != nil {
			t.Fatal(err)
		}
		want = append(want, fmt.Sprintf("%s %d/%d %q %q", event.kind, event.input, event.draft, detail.Reason, detail.Codes))
	}
	s.reported.mu.Lock()
	defer s.reported.mu.Unlock()
	for _, event := range s.reported.events {
		if event.SessionID != session {
			continue
		}
		got = append(got, fmt.Sprintf("%s %d/%d %q %q", event.Kind, event.InputRevision, event.DraftRevision, event.Reason, event.Codes))
		if event.Mode != mode && (event.Mode != "" || event.Kind == "planning_started" || event.Kind == "save_accepted") {
			t.Errorf("%s has mode %q, want %q", event.Kind, event.Mode, mode)
		}
		if event.At.IsZero() {
			t.Errorf("%s has no time", event.Kind)
		}
	}
	if len(want) == 0 || !slices.Equal(got, want) {
		t.Errorf("reported events:\n%q\nwant the stored ones:\n%q", got, want)
	}
}

func TestStoresReportEveryCommittedPlanningEvent(t *testing.T) {
	s := newSaveServer(t)
	broken := s.brokenDraft(t)
	review := s.review(t, broken)
	s.save(t, linhID, saveKey, review.body())
	s.assertReported(t, broken, "manual")

	session, _, _ := s.linhsSpecDraft(t)
	review = s.review(t, session)
	for range 2 { // The second Save is a replay and adds no event.
		if response := s.save(t, linhID, saveKey, review.body()); response.Code != http.StatusCreated && response.Code != http.StatusOK {
			t.Fatalf("save = %d %s", response.Code, response.Body.String())
		}
	}
	s.assertReported(t, session, "manual")
}

func TestStoresReportNoEventOfASaveThatRollsBack(t *testing.T) {
	s := newConfiguredServer(t, serverConfig{
		published: true, now: at(2026, 12, 7, 10, 0), release: saveRelease(),
		source: &forecasts{forecast: forecastOn(controlledNow)},
		hook: func(_ context.Context, point postgres.SavePoint) error {
			if point == postgres.SavePointBeforeReplayMapping {
				return fmt.Errorf("stop the save")
			}
			return nil
		},
	})
	session, _, _ := s.linhsSpecDraft(t)
	review := s.review(t, session)
	if response := s.save(t, linhID, saveKey, review.body()); response.Code != http.StatusInternalServerError {
		t.Fatalf("save = %d, want 500", response.Code)
	}
	s.assertReported(t, session, "manual")
}

func TestStoresReportAViolationSeenOnlyAtSave(t *testing.T) {
	s := newGroupSaveServer(t)
	session := s.groupDraft(t, minhID, []string{linhID, minhID}, "p015", optionP015D9)
	review := s.reviewAs(t, minhID, session)
	s.exec(`UPDATE travel_groups SET budget_vnd = 2500000 WHERE id = $1`, groupID)
	s.save(t, minhID, groupSaveKey, review.body())
	if n := len(s.eventsOfKind(session, "violations_observed")); n != 1 {
		t.Fatalf("violations_observed = %d, want 1", n)
	}
	s.assertReported(t, session, "manual")
}

func TestStoresReportAnAdoptedAgentResult(t *testing.T) {
	p, revision := offeredRun(t, "invalid", planning.AgentRepairLimitReached.Progress())
	p.adopt(t, "200", linhID, p.runID, adoptionJSON(1, 3, revision))
	p.assertReported(t, readOne, "agent")
}
