//go:build integration

package planningintegration

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

func TestAgentForwardRecoveryFromAdmissionSchema(t *testing.T) {
	s := newStoreAt(t, 13)
	seedAgentWork(t, s)
	const historicalSession = "00000000-0000-0000-0000-0000000000e3"
	const completed = "00000000-0000-0000-0000-0000000000b3"
	const limited = "00000000-0000-0000-0000-0000000000b4"
	const closedSession = "00000000-0000-0000-0000-0000000000e4"
	const closedRun = "00000000-0000-0000-0000-0000000000b5"
	if err := s.session(historicalSession, "agent", "open", 1, 1); err != nil {
		t.Fatal(err)
	}
	s.schedule(historicalSession, scheduleOne, s.releaseID("hcm-r1"))
	s.exec(`UPDATE schedules SET mode = 'agent' WHERE id = $1`, scheduleOne)
	for _, item := range []struct{ id, state string }{{completed, "completed"}, {limited, "limited"}} {
		s.exec(`INSERT INTO agent_runs (id, session_id, actor_id, start_key, start_digest, input_revision,
			input_snapshot, checked_release_id, model_profile_version, stage, state, stage_revision,
			progress_revision, queued_at, admitted_at, finished_at)
			SELECT $1, $2, actor_id, $1::uuid::text, start_digest, input_revision,
			input_snapshot, checked_release_id, model_profile_version, 'generation', $3, 1, 1,
			queued_at, admitted_at, admitted_at FROM agent_runs WHERE id = $4`,
			item.id, historicalSession, item.state, workOne)
	}
	s.exec(`UPDATE planning_sessions SET state = 'saved', current_run_id = $1, draft_run_id = $2 WHERE id = $3`,
		limited, completed, historicalSession)
	if err := s.session(closedSession, "agent", "cancelled", 1, 1); err != nil {
		t.Fatal(err)
	}
	// Seed pending work behind a closed workspace to verify that the claim
	// query filters it independently of terminal run state.
	s.exec(`INSERT INTO agent_runs (id, session_id, actor_id, start_key, start_digest, input_revision,
		input_snapshot, checked_release_id, model_profile_version, stage, state, stage_revision,
		progress_revision, queued_at, admitted_at)
		SELECT $1, $2, actor_id, $1::uuid::text, start_digest, input_revision,
		input_snapshot, checked_release_id, model_profile_version, stage, 'queued', 1, 1, queued_at, admitted_at
		FROM agent_runs WHERE id = $3`, closedRun, closedSession, workOne)
	s.exec("UPDATE planning_sessions SET current_run_id = $1 WHERE id = $2", closedRun, closedSession)
	history := func() string {
		t.Helper()
		var snapshot string
		err := s.conn.QueryRow(s.ctx, `SELECT jsonb_build_array(to_jsonb(p), to_jsonb(s), to_jsonb(v) - 'originating_run_id',
			(SELECT jsonb_agg(to_jsonb(r) - 'processing_accounted_at' - 'usage_counter_id' ORDER BY r.id) FROM agent_runs r WHERE r.session_id = p.id))::text
			FROM planning_sessions p JOIN schedules s ON s.session_id = p.id
			JOIN schedule_revisions v ON v.schedule_id = s.id AND v.revision_no = s.current_revision_no
			WHERE p.id = $1 AND p.draft_run_id = $2`, historicalSession, completed).Scan(&snapshot)
		if err != nil {
			t.Fatal(err)
		}
		return snapshot
	}
	before := history()

	now := time.Date(2026, 12, 7, 3, 1, 0, 0, time.UTC)
	proposal, err := json.Marshal(proposalOf(planning.AgentProposalComplete, 8).StageOutput().Data.Proposal)
	if err != nil {
		t.Fatal(err)
	}
	s.exec(`INSERT INTO agent_candidate_selections (run_id, selection_revision, proposal, pinned_place_ids,
		removed_place_ids, confirmed_at, confirmation_digest)
		VALUES ($1, 1, $3, '{}', '{}', $2, sha256('fixture'::bytea))`, workTwo, now, string(proposal))
	s.exec(`UPDATE agent_runs SET state = 'processing', stage = 'generation', selection_revision = 1,
		tool_attempt_count = 10, first_processing_at = queued_at, claim_token = gen_random_uuid(), claim_expires_at = $2
		WHERE id = $1`, workTwo, now)
	s.exec("UPDATE agent_runs SET tool_attempt_count = 8 WHERE id = $1", workOne)
	var postgresVersion string
	if err := s.conn.QueryRow(s.ctx, "SHOW server_version").Scan(&postgresVersion); err != nil {
		t.Fatal(err)
	}
	startVersion := s.version()
	if _, err := s.migrations.Up(s.ctx); err != nil {
		t.Fatal(err)
	}
	t.Logf("PostgreSQL %s, migrated %d → %d", postgresVersion, startVersion, s.version())

	clock := func() time.Time { return now }
	store := postgres.PlanningAgentWork{Pool: s.pool, Now: clock}
	old := planning.AgentExecutionProfile{Version: "work-profile-v1", Provider: "fake", Model: "retained",
		PromptRevision: "prompt-v1", ToolSchemaRevision: "tools-v1"}
	profiles := map[string]planning.AgentExecutionProfile{old.Version: old}
	var obsolete planning.AgentClaim
	runner := planning.AgentStageRunner{Store: store, Now: clock,
		ResolveProfile: func(_ context.Context, version string) (planning.AgentExecutionProfile, error) {
			return profiles[version], nil
		},
		Execute: func(ctx context.Context, stage planning.AgentStage) (planning.AgentStageOutput, error) {
			if stage.Claim.RunID != workTwo || stage.Profile != old || stage.Input.Usage.ToolAttempts != 10 {
				t.Fatalf("first recovered stage = %+v", stage)
			}
			for _, operation := range []planning.AgentOperation{planning.AgentCostCheck, planning.AgentValidationCheck} {
				if err := stage.Dispatch(ctx, planning.AgentDispatchRequest{Operation: operation, Window: time.Second},
					func(context.Context) ([]planning.AgentAttemptOutcome, error) {
						now = now.Add(time.Millisecond)
						return []planning.AgentAttemptOutcome{planning.AgentAttemptSucceeded}, nil
					}); err != nil {
					return planning.AgentStageOutput{}, err
				}
			}
			return planning.AgentStageOutput{
				Progress: planning.AgentProgress{State: "completed", Milestone: "finished"},
				Data: &planning.AgentStageData{Result: &planning.AgentAvailableResult[planning.AgentStageResult]{
					SelectionRevision: stage.Claim.SelectionRevision,
					Value:             planning.AgentStageResult{Validation: "valid", PlaceIDs: []string{"p001"}},
				}},
			}, nil
		},
	}
	run := func(want error) {
		t.Helper()
		if found, err := runner.RunOne(s.ctx, 1, time.Minute); !found || !errors.Is(err, want) {
			t.Fatalf("rehearsal stage = %t, %v, want %v", found, err, want)
		}
	}
	run(nil)
	requireDispatchCounters(t, s, workTwo, 12, 1, 10_002)
	runner.Execute = func(ctx context.Context, stage planning.AgentStage) (planning.AgentStageOutput, error) {
		obsolete = stage.Claim
		if obsolete.RunID != workOne || stage.Profile != old {
			t.Fatalf("queued stage = %+v", stage)
		}
		err := stage.Dispatch(ctx, planning.AgentDispatchRequest{Operation: planning.AgentOptionalToolBatch, BatchSize: 1, Window: 2 * time.Second},
			func(context.Context) ([]planning.AgentAttemptOutcome, error) {
				return nil, errors.New("private fixture prompt")
			})
		return planning.AgentStageOutput{}, err
	}
	run(planning.ErrAgentStageInterrupted)
	now = obsolete.ExpiresAt
	restartedPool, err := pgxpool.NewWithConfig(s.ctx, s.pool.Config())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(restartedPool.Close)
	runner.Store = postgres.PlanningAgentWork{Pool: restartedPool, Now: clock}
	newDefault := old
	newDefault.Version, newDefault.Model = "work-profile-v2", "new-default"
	runner.ResolveProfile = func(_ context.Context, version string) (planning.AgentExecutionProfile, error) {
		if version == "" {
			return newDefault, nil
		}
		return profiles[version], nil
	}
	runner.Execute = func(ctx context.Context, stage planning.AgentStage) (planning.AgentStageOutput, error) {
		if stage.Claim.RunID != obsolete.RunID || stage.Claim.Token == obsolete.Token || stage.Profile != old ||
			stage.Input.Usage.ToolAttempts != 9 || stage.Input.Usage.Processing != 12*time.Second {
			t.Fatalf("resumed stage = %+v", stage)
		}
		if err := store.PublishProgress(ctx, obsolete, planning.AgentProgress{Milestone: "findingCandidates"}); !errors.Is(err, planning.ErrAgentClaimStale) {
			t.Fatalf("obsolete worker write = %v", err)
		}
		err := stage.Dispatch(ctx, planning.AgentDispatchRequest{Operation: planning.AgentOptionalToolBatch, BatchSize: 2, Window: time.Second},
			func(context.Context) ([]planning.AgentAttemptOutcome, error) {
				t.Fatal("oversized optional round dispatched")
				return nil, nil
			})
		return planning.AgentStageOutput{}, err
	}
	run(nil)
	requireDispatchCounters(t, s, workOne, 9, 1, 12_000)
	snapshots := postgres.PlanningAgentSnapshots{Pool: s.pool}
	for _, expected := range []struct{ run, session, state, reason string }{
		{workOne, sessionOne, "limited", "toolLimit"}, {workTwo, sessionTwo, "completed", ""},
	} {
		got, err := snapshots.FindAgentRun(s.ctx, linhID, expected.session, expected.run)
		if err != nil || got.State != expected.state ||
			(expected.reason != "" && (got.OutcomeCode == nil || *got.OutcomeCode != expected.reason)) {
			t.Fatalf("saved snapshot = %+v, %v", got, err)
		}
	}
	var events string
	err = s.conn.QueryRow(s.ctx, `SELECT jsonb_agg(to_jsonb(e) ORDER BY event_no)::text
		FROM agent_run_events e WHERE run_id = $1`, workOne).Scan(&events)
	if err != nil || !strings.Contains(events, `"outcome": "interrupted"`) ||
		!strings.Contains(events, `"reason": "toolLimit"`) || strings.Contains(events, "private fixture prompt") {
		t.Fatalf("recovered evidence = %s, %v", events, err)
	}
	if found, err := runner.RunOne(s.ctx, 1, time.Minute); found || err != nil {
		t.Fatalf("terminal or closed work was eligible: %t, %v", found, err)
	}
	if after := history(); after != before {
		t.Fatal("accepted schedule, historical runs or draft provenance changed")
	}
}
