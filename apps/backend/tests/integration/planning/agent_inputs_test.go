//go:build integration

package planningintegration

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

func TestAgentInputChangeFencesRunAndPreservesDraft(t *testing.T) {
	cancelled := &cancelledRuns{}
	s := newConfiguredServer(t, serverConfig{published: true, now: at(2026, time.December, 7, 10, 0), agentMode: true,
		cancelled: cancelled.record})
	insertAgentWorkspace(s, sessionRow{id: readOne, draft: stoppedDraft})
	service := newAgentAdmissions(s, 1)
	run, err := service.Start(s.ctx, agentMember(linhID), planning.AgentStartRequest{
		SessionID: readOne, InputRevision: 1, IdempotencyKey: strings.Repeat("v", 16),
	})
	if err != nil {
		t.Fatal(err)
	}
	s.exec(`UPDATE agent_runs SET state = 'processing', claim_token = gen_random_uuid(),
		claim_expires_at = now() + interval '1 minute' WHERE id = $1`, run)
	s.exec(`UPDATE planning_sessions SET draft_run_id = $1 WHERE id = $2`, run, readOne)
	s.documentedAs(t, sessionItem, "patch", "404", s.patch(t, minhID, readOne, change(1, `"startingPlaceId":"p001"`)))
	s.documentedAs(t, sessionItem, "patch", "409", s.patch(t, linhID, readOne, change(2, `"startingPlaceId":"p001"`)))
	var before string
	if err := s.conn.QueryRow(s.ctx, `SELECT state FROM agent_runs WHERE id = $1`, run).Scan(&before); err != nil || before != "processing" {
		t.Fatalf("rejected edit changed claimed work: %s, %v", before, err)
	}
	if reported := cancelled.snapshot(); len(reported) != 0 {
		t.Fatalf("rejected edits reported cancellations: %+v", reported)
	}
	patched := s.patch(t, linhID, readOne, change(1, `"startingPlaceId":"p001"`))
	s.documentedAs(t, sessionItem, "patch", "200", patched)
	if patched.Code != http.StatusOK || decode(t, patched)["draftRunId"] != run {
		t.Fatalf("draft provenance: %s", patched.Body.String())
	}
	var fenced bool
	err = s.conn.QueryRow(s.ctx, `SELECT r.state = 'cancelled' AND r.stage_revision = 2
		AND r.progress_revision = 2 AND r.outcome_code = 'inputsChanged'
		AND r.claim_token IS NULL AND r.claim_expires_at IS NULL
		AND p.input_revision = 2 AND p.draft_revision = 1 AND p.draft = $2::jsonb
		FROM agent_runs r JOIN planning_sessions p ON p.id = r.session_id WHERE r.id = $1`,
		run, stoppedDraft).Scan(&fenced)
	if err != nil || !fenced {
		t.Fatalf("input change fenced old claim = %t, error %v", fenced, err)
	}
	requireCancelledEvidence(t, s.store, cancelled, readOne, "inputsChanged", 1)
}

func TestAgentInputChangeAndStartLockOrder(t *testing.T) {
	for _, startFirst := range []bool{false, true} {
		name := "edit first"
		if startFirst {
			name = "start first"
		}
		t.Run(name, func(t *testing.T) {
			s := newConfiguredServer(t, serverConfig{published: true, now: at(2026, time.December, 7, 10, 0), agentMode: true})
			insertAgentWorkspace(s, sessionRow{id: readOne, draft: stoppedDraft})
			service := newAgentAdmissions(s, 1)
			request := planning.AgentStartRequest{SessionID: readOne, InputRevision: 1, IdempotencyKey: strings.Repeat("z", 16)}
			scope := 0
			if startFirst {
				scope = 73
				s.exec(`CREATE FUNCTION pause_admission_pointer() RETURNS trigger LANGUAGE plpgsql AS $$
					BEGIN IF NEW.input_revision = 1 THEN PERFORM pg_advisory_xact_lock(1414547780, 73); END IF;
					RETURN NEW; END; $$`)
				s.exec(`CREATE TRIGGER pause_admission_pointer BEFORE UPDATE OF current_run_id ON planning_sessions
					FOR EACH ROW EXECUTE FUNCTION pause_admission_pointer()`)
			}
			gate := s.holdPublicationLock(t, scope)
			t.Cleanup(func() { _ = gate.tx.Rollback(s.ctx); gate.conn.Release() })
			type admission struct {
				run string
				err error
			}
			started := make(chan admission, 1)
			go func() {
				run, err := service.Start(s.ctx, agentMember(linhID), request)
				started <- admission{run, err}
			}()
			s.waitForLockWaiter(t)
			patch := func() *httptest.ResponseRecorder {
				return s.patch(t, linhID, readOne, change(1, `"days":`+week("2026-12-14", 1)))
			}
			var edited *httptest.ResponseRecorder
			if !startFirst {
				edited = patch()
				gate.release(t, s.ctx)
			} else {
				editing := make(chan *httptest.ResponseRecorder, 1)
				go func() { editing <- patch() }()
				deadline := time.Now().Add(gateTimeout)
				for {
					var waiting bool
					err := s.conn.QueryRow(s.ctx, `SELECT EXISTS (
						SELECT 1 FROM pg_stat_activity WHERE wait_event_type = 'Lock'
						AND query LIKE '%name: EditPlanningSession%')`).Scan(&waiting)
					if err != nil {
						t.Fatal(err)
					}
					if waiting {
						break
					}
					if time.Now().After(deadline) {
						t.Fatal("input edit did not wait for the workspace lock")
					}
					time.Sleep(10 * time.Millisecond)
				}
				gate.release(t, s.ctx)
				edited = <-editing
			}
			s.documentedAs(t, sessionItem, "patch", "200", edited)
			old := <-started
			if startFirst {
				if old.err != nil || old.run == "" {
					t.Fatalf("old Start: %+v", old)
				}
				replayed, err := service.StartWithResult(s.ctx, agentMember(linhID), request)
				if err != nil || replayed.State != "cancelled" || replayed.CurrentWorkspace {
					t.Fatalf("old Start replay after edit: %+v, %v", replayed, err)
				}
			} else if !errors.Is(old.err, planning.ErrRevisionStale) || s.count("agent_runs") != 0 {
				t.Fatalf("Start against previous revision: %+v", old)
			}
			request.InputRevision, request.IdempotencyKey = 2, strings.Repeat("y", 16)
			fresh, err := service.StartWithResult(s.ctx, agentMember(linhID), request)
			if err != nil || fresh.RunID == old.run || fresh.InputRevision != 2 || fresh.SelectionRevision != nil {
				t.Fatalf("new Start: %+v, %v", fresh, err)
			}
		})
	}
}

func TestAgentInputChangeOnlyRemovesDeselectedParticipantOptions(t *testing.T) {
	s := newConfiguredServer(t, serverConfig{published: true, now: at(2026, time.December, 7, 10, 0), agentMode: true})
	s.seedSaigonWeekend()
	id := s.startGroupSession(t, linhID)
	s.exec(`UPDATE planning_sessions SET mode = 'agent' WHERE id = $1`, id)
	s.documentedAs(t, draftItem, "put", "200", s.put(t, linhID, id, edit(1, saturday, stopJSON("", "p002", 540, 630, minhSelection))))
	service := newAgentAdmissions(s, 1)
	run, err := service.Start(s.ctx, agentMember(linhID), planning.AgentStartRequest{
		SessionID: id, InputRevision: 1, IdempotencyKey: strings.Repeat("m", 16),
	})
	if err != nil {
		t.Fatal(err)
	}
	s.exec(`UPDATE agent_runs SET state = 'awaiting_confirmation' WHERE id = $1`, run)
	for _, tt := range []struct {
		revision     int
		participants string
	}{
		{1, participantsJSON(linhID, anID)}, {2, participantsJSON(linhID, minhID, anID)},
	} {
		response := s.patch(t, linhID, id, change(tt.revision, tt.participants))
		s.documentedAs(t, sessionItem, "patch", "200", response)
		body := decode(t, response)
		stops := stopsOf(t, body)
		if body["draft"].(map[string]any)["draftRevision"] != float64(3) || len(stops) != 1 || len(stops[0]["selections"].([]any)) != 0 {
			t.Fatalf("participant change did not preserve the stop or clear the removed options: %s", response.Body.String())
		}
	}
	var state string
	if err := s.conn.QueryRow(s.ctx, `SELECT state FROM agent_runs WHERE id = $1`, run).Scan(&state); err != nil || state != "cancelled" {
		t.Fatalf("previous confirmation state = %q, error %v", state, err)
	}
	s.exec(`UPDATE travel_groups SET organizer_account_id = $1 WHERE id = $2`, minhID, groupID)
	s.exec(`DELETE FROM group_memberships WHERE account_id = $1 AND group_id = $2`, linhID, groupID)
	s.documentedAs(t, sessionItem, "patch", "404", s.patch(t, linhID, id, change(3, `"days":`+week("2026-12-14", 1))))
	if input, draft := s.revisions(id); input != 3 || draft != 3 {
		t.Fatalf("lost group access changed revisions to %d/%d", input, draft)
	}
	s.documentedAs(t, sessionItem, "get", "404", s.send(t, http.MethodGet, "/planning-sessions/"+id, linhID))
	lists := s.send(t, http.MethodGet, "/planning-sessions?limit=1", linhID)
	s.documentedAs(t, listItem, "get", "200", lists)
	if body := decode(t, lists); len(body["items"].([]any)) != 0 || body["nextCursor"] != nil {
		t.Fatalf("lost group access still reveals the workspace: %s", lists.Body.String())
	}
}

func TestAgentDraftWriteChecksInputsUsedForEvaluation(t *testing.T) {
	s := newConfiguredServer(t, serverConfig{published: true, now: at(2026, time.December, 7, 10, 0), agentMode: true})
	insertAgentWorkspace(s, sessionRow{id: readOne, draft: stoppedDraft})
	store := postgres.PlanningSessions{Pool: s.pool, AgentModeEnabled: true}
	prior, err := store.FindSession(s.ctx, linhID, readOne)
	if err != nil {
		t.Fatal(err)
	}
	s.documentedAs(t, sessionItem, "patch", "200", s.patch(t, linhID, readOne, change(1, `"startingPlaceId":"p001"`)))
	current, err := store.EditSession(s.ctx, planning.SessionEdit{
		SessionID: readOne, CreatorID: linhID, Basis: planning.DraftBasis, ExpectedRevision: prior.DraftRevision,
		ExpectedInputRevision: prior.InputRevision, Draft: &planning.DraftDocument{V: 1, Itinerary: []planning.DraftDate{}},
		AdvanceDraft: true, Event: planning.EventDraftEdited, At: prior.UpdatedAt,
	})
	if !errors.Is(err, planning.ErrRevisionStale) || current.InputRevision != 2 ||
		current.DraftRevision != prior.DraftRevision || len(current.Draft.Itinerary) != 1 {
		t.Fatalf("late draft edit returned %+v, %v", current, err)
	}
}
