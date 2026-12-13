//go:build integration

package planningintegration

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

func TestAgentStageRunnerResumesPinnedProfileAndCompletedCheckpoint(t *testing.T) {
	s := newStore(t)
	seedAgentWork(t, s)
	s.publishCalendars()
	s.exec(`UPDATE agent_runs SET input_snapshot = '{"language":"en","startingPlaceId":"p001",
		"participants":[{"ref":"traveler-1","accountId":"private-id","personalCapVnd":25000}]}' WHERE id = $1`, workOne)
	s.exec(`INSERT INTO planning_calendar_uses (id, run_id, calendar_release_id, calendar_year)
		SELECT gen_random_uuid(), $1, id, calendar_year FROM holiday_calendar_releases WHERE calendar_year = 2026`, workOne)
	s.exec("UPDATE agent_runs SET state = 'cancelled', finished_at = queued_at WHERE id = $1", workTwo)
	now := time.Date(2026, 12, 7, 3, 1, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	work := postgres.PlanningAgentWork{Pool: s.pool, Now: clock}
	profile := planning.AgentExecutionProfile{Version: "work-profile-v1", Provider: "fake", Model: "old-model",
		PromptRevision: "old-prompt", ToolSchemaRevision: "old-tools"}
	newDefault := planning.AgentExecutionProfile{Version: "work-profile-v2", Provider: "fake", Model: "new-model",
		PromptRevision: "new-prompt", ToolSchemaRevision: "new-tools"}
	profiles := map[string]planning.AgentExecutionProfile{newDefault.Version: newDefault, profile.Version: profile}
	var lastProgress int64
	var evidence []planning.AgentRunEvidence
	runner := planning.AgentStageRunner{
		Store: work, Now: clock,
		Evidence: func(_ context.Context, event planning.AgentRunEvidence) {
			evidence = append(evidence, event)
		},
		ResolveProfile: func(_ context.Context, version string) (planning.AgentExecutionProfile, error) {
			return profiles[version], nil
		},
		Notify: func(run string) {
			var revision int64
			err := s.conn.QueryRow(s.ctx, "SELECT progress_revision FROM agent_runs WHERE id = $1", run).Scan(&revision)
			if err != nil || run != workOne || revision <= lastProgress {
				t.Errorf("notification before committed progress = %s, %d, %v", run, revision, err)
			}
			lastProgress = revision
		},
	}
	proposal := planning.AgentStageData{CheckedPlaceIDs: []string{"p001"}, Result: &planning.AgentAvailableResult[planning.AgentStageResult]{
		Value: planning.AgentStageResult{Validation: "unchecked", PlaceIDs: []string{"p001"}},
	}}
	runner.Execute = func(ctx context.Context, stage planning.AgentStage) (planning.AgentStageOutput, error) {
		if stage.Profile != profile || stage.Input.Language != planning.English ||
			stage.Input.CheckedReleaseID != s.releaseID("hcm-r1") || len(stage.Input.CalendarPins) != 1 ||
			!slices.Equal(stage.Input.ParticipantRefs, []string{"traveler-1"}) {
			t.Fatalf("pinned stage input = %+v", stage.Input)
		}
		if err := stage.Save(ctx, proposal, planning.AgentProgress{Milestone: "findingCandidates"}); err != nil {
			return planning.AgentStageOutput{}, err
		}
		err := stage.Dispatch(ctx, planning.AgentDispatchRequest{Operation: planning.AgentModelAttempt, Window: 2 * time.Second},
			func(context.Context) ([]planning.AgentAttemptOutcome, error) {
				return nil, errors.New("unobserved provider result with private data")
			})
		if saveErr := stage.Save(ctx, planning.AgentStageData{CheckedPlaceIDs: []string{"p002"}},
			planning.AgentProgress{Milestone: "findingCandidates"}); saveErr == nil {
			t.Fatal("unsettled dispatch advanced the checkpoint")
		}
		return planning.AgentStageOutput{}, err
	}
	if found, err := runner.RunOne(s.ctx, 1, time.Minute); !found || !errors.Is(err, planning.ErrAgentStageInterrupted) {
		t.Fatalf("interrupted stage = %t, %v", found, err)
	}
	now = now.Add(time.Minute)
	// Restart with a different default available. Only the admitted profile may be selected.
	restarted := runner
	restarted.ResolveProfile = func(_ context.Context, version string) (planning.AgentExecutionProfile, error) {
		if version == "" {
			return newDefault, nil
		}
		return profiles[version], nil
	}
	restarted.Execute = func(_ context.Context, stage planning.AgentStage) (planning.AgentStageOutput, error) {
		if stage.Profile != profile || stage.Claim.RunID != workOne ||
			!slices.Equal(stage.Input.Checkpoint.CheckedPlaceIDs, []string{"p001"}) ||
			stage.Input.Checkpoint.Result == nil || stage.Input.Usage.Processing != 12*time.Second ||
			stage.Input.Usage.ToolAttempts != 4 {
			t.Fatalf("resumed proposal = %+v", stage.Input)
		}
		return planning.AgentStageOutput{Progress: planning.AgentProgress{State: "awaiting_confirmation", Milestone: "findingCandidates"}}, nil
	}
	if found, err := restarted.RunOne(s.ctx, 1, time.Minute); !found || err != nil {
		t.Fatalf("resumed stage = %t, %v", found, err)
	}
	var interrupted int
	if err := s.conn.QueryRow(s.ctx, `SELECT count(*) FROM agent_run_events
		WHERE run_id = $1 AND event_type = 'model_dispatch' AND outcome = 'interrupted'`, workOne).Scan(&interrupted); err != nil || interrupted != 1 {
		t.Fatalf("interrupted attempts = %d, %v", interrupted, err)
	}

	// Simulate the confirmation ticket's authorized commit.
	now = now.Add(5 * time.Minute)
	s.exec(`INSERT INTO agent_candidate_selections
		(run_id, selection_revision, proposal, pinned_place_ids, removed_place_ids, confirmed_at, confirmation_digest)
		VALUES ($1, 1, '{}', '{}', '{}', $2, sha256('confirmation'::bytea))`, workOne, now)
	s.exec(`UPDATE agent_runs SET state = 'queued', stage = 'generation', stage_revision = stage_revision + 1,
		selection_revision = 1, queued_at = $2 WHERE id = $1`, workOne, now)
	restarted.Execute = func(ctx context.Context, stage planning.AgentStage) (planning.AgentStageOutput, error) {
		if stage.Claim.RunID != workOne || stage.Claim.Stage != "generation" || stage.Profile != profile ||
			stage.Input.Checkpoint.Result != nil || !slices.Equal(stage.Input.Checkpoint.CheckedPlaceIDs, []string{"p001"}) ||
			stage.Input.Usage.Processing != 12*time.Second {
			t.Fatalf("generation input = %+v", stage.Input)
		}
		for _, op := range []planning.AgentOperation{planning.AgentCostCheck, planning.AgentValidationCheck} {
			if err := stage.Dispatch(ctx, planning.AgentDispatchRequest{Operation: op, Window: time.Second},
				func(context.Context) ([]planning.AgentAttemptOutcome, error) {
					now = now.Add(100 * time.Millisecond)
					return []planning.AgentAttemptOutcome{planning.AgentAttemptSucceeded}, nil
				}); err != nil {
				return planning.AgentStageOutput{}, err
			}
		}
		data := planning.AgentStageData{Result: &planning.AgentAvailableResult[planning.AgentStageResult]{
			SelectionRevision: stage.Claim.SelectionRevision,
			Value:             planning.AgentStageResult{Validation: "valid", PlaceIDs: []string{"p001"}},
		}}
		return planning.AgentStageOutput{Data: &data, Progress: planning.AgentProgress{State: "completed", Milestone: "finished"}}, nil
	}
	if found, err := restarted.RunOne(s.ctx, 1, time.Minute); !found || err != nil {
		t.Fatalf("generation stage = %t, %v", found, err)
	}
	requireDispatchCounters(t, s, workOne, 6, 1, 12_200)
	var confirmation, processing time.Duration
	var lastAttempt int64
	for _, event := range evidence {
		if event.RunID != workOne {
			t.Fatalf("uncorrelated evidence: %+v", event)
		}
		switch event.Kind {
		case "confirmation_wait":
			confirmation = event.Duration
		case "processing":
			processing = event.Duration
		case "dispatch":
			if event.EventNo <= lastAttempt {
				t.Fatalf("out of order dispatch evidence: %+v", event)
			}
			lastAttempt = event.EventNo
		}
	}
	if confirmation != 5*time.Minute || processing != 12*time.Second || lastAttempt == 0 {
		t.Fatalf("evidence timing = confirmation %v, active %v, attempt %d", confirmation, processing, lastAttempt)
	}
	var state, checkpoint, draft string
	err := s.conn.QueryRow(s.ctx, `SELECT r.state, r.checkpoint::text, p.draft::text
		FROM agent_runs r JOIN planning_sessions p ON p.id = r.session_id WHERE r.id = $1`, workOne).Scan(&state, &checkpoint, &draft)
	if err != nil || state != "completed" || draft != `{"v": 1, "itinerary": []}` ||
		!strings.Contains(checkpoint, `"validation": "valid"`) || !strings.Contains(checkpoint, `"selectionRevision": 1`) ||
		strings.Contains(checkpoint, "private-id") || strings.Contains(checkpoint, "25000") || strings.Contains(checkpoint, "unobserved provider") {
		t.Fatalf("saved generation = %s, %s, %s, %v", state, checkpoint, draft, err)
	}
}

func TestAgentStageRunnerFailsClosedWithoutPinnedProfile(t *testing.T) {
	s := newStore(t)
	seedAgentWork(t, s)
	now := time.Date(2026, 12, 7, 3, 1, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	work := postgres.PlanningAgentWork{Pool: s.pool, Now: clock}
	next := planning.AgentStageRunner{Store: work, Now: clock,
		Execute: func(context.Context, planning.AgentStage) (planning.AgentStageOutput, error) {
			t.Error("ran a stage without its pinned profile")
			return planning.AgentStageOutput{}, nil
		},
	}
	for i, resolve := range []func(context.Context, string) (planning.AgentExecutionProfile, error){
		func(context.Context, string) (planning.AgentExecutionProfile, error) {
			return planning.AgentExecutionProfile{}, errors.New("private resolver failure")
		},
		func(context.Context, string) (planning.AgentExecutionProfile, error) {
			return planning.AgentExecutionProfile{Version: "different-default", Provider: "fake", Model: "fake",
				PromptRevision: "prompt", ToolSchemaRevision: "tools"}, nil
		},
	} {
		next.ResolveProfile = resolve
		if found, err := next.RunOne(s.ctx, 1, time.Minute); !found || err != nil {
			t.Fatalf("profile failure %d = %t, %v", i, found, err)
		}
	}
	var failed int
	err := s.conn.QueryRow(s.ctx, `SELECT count(*) FROM agent_runs r JOIN planning_sessions p ON p.id = r.session_id
		WHERE r.state = 'failed' AND r.outcome_code = 'profileUnavailable' AND r.claim_token IS NULL
		AND p.draft = '{"v":1,"itinerary":[]}'::jsonb`).Scan(&failed)
	if err != nil || failed != 2 {
		t.Fatalf("safe profile failures = %d, %v", failed, err)
	}
}

func TestAgentStageRunnerStopsAfterCancellationOrSupersession(t *testing.T) {
	for _, change := range []string{"cancel", "supersede"} {
		t.Run(change, func(t *testing.T) {
			s := newStore(t)
			seedAgentWork(t, s)
			now := time.Date(2026, 12, 7, 3, 1, 0, 0, time.UTC)
			clock := func() time.Time { return now }
			work := postgres.PlanningAgentWork{Pool: s.pool, Now: clock}
			runner := planning.AgentStageRunner{
				Store: work, Now: clock,
				ResolveProfile: func(_ context.Context, version string) (planning.AgentExecutionProfile, error) {
					return planning.AgentExecutionProfile{Version: version, Provider: "fake", Model: "fake",
						PromptRevision: "fixture", ToolSchemaRevision: "fixture"}, nil
				},
				Execute: func(ctx context.Context, stage planning.AgentStage) (planning.AgentStageOutput, error) {
					if err := stage.Save(ctx, planning.AgentStageData{CheckedPlaceIDs: []string{"p001"}},
						planning.AgentProgress{Milestone: "findingCandidates"}); err != nil {
						return planning.AgentStageOutput{}, err
					}
					if change == "cancel" {
						sessions := postgres.PlanningSessions{Pool: s.pool, AgentModeEnabled: true}
						if _, err := sessions.CancelSession(ctx, stage.Claim.ActorID, stage.Claim.SessionID, now); err != nil {
							t.Fatal(err)
						}
					} else {
						// Admission's current-run pointer has moved away from this claim.
						s.exec("UPDATE planning_sessions SET current_run_id = NULL WHERE id = $1", stage.Claim.SessionID)
					}
					err := stage.Dispatch(ctx, planning.AgentDispatchRequest{Operation: planning.AgentModelAttempt, Window: time.Second},
						func(context.Context) ([]planning.AgentAttemptOutcome, error) {
							t.Error("stage dispatched after losing its claim")
							return nil, nil
						})
					return planning.AgentStageOutput{}, err
				},
			}
			if found, err := runner.RunOne(s.ctx, 1, time.Minute); !found || !errors.Is(err, planning.ErrAgentClaimStale) {
				t.Fatalf("obsolete stage = %t, %v", found, err)
			}
			var protected bool
			err := s.conn.QueryRow(s.ctx, `SELECT r.checkpoint->'data'->'checkedPlaceIds' = '["p001"]'::jsonb
				AND s.draft = '{"v":1,"itinerary":[]}'::jsonb
				AND NOT EXISTS (SELECT 1 FROM agent_run_events e WHERE e.run_id = r.id AND e.event_type = 'model_dispatch')
				FROM agent_runs r JOIN planning_sessions s ON s.id = r.session_id WHERE r.id = $1`,
				workOne).Scan(&protected)
			if err != nil || !protected {
				t.Fatalf("durable checkpoint and draft protected = %t, %v", protected, err)
			}
		})
	}
}

func TestAgentStageRunnerRejectsAnUnsafeCheckpoint(t *testing.T) {
	s := newStore(t)
	seedAgentWork(t, s)
	s.exec(`UPDATE agent_runs SET checkpoint = '{"v":1,"stage":"proposal","stageRevision":1,
		"data":{"checkedPlaceIds":["p001"],"continuation":"unexpected raw provider state"}}' WHERE id = $1`, workOne)
	now := time.Date(2026, 12, 7, 3, 1, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	work := postgres.PlanningAgentWork{Pool: s.pool, Now: clock}
	runner := planning.AgentStageRunner{
		Store: work, Now: clock,
		ResolveProfile: func(context.Context, string) (planning.AgentExecutionProfile, error) {
			t.Error("resolved a profile before checking the invalid stage context")
			return planning.AgentExecutionProfile{}, nil
		},
		Execute: func(context.Context, planning.AgentStage) (planning.AgentStageOutput, error) {
			t.Error("ran a stage with unsafe checkpoint data")
			return planning.AgentStageOutput{}, nil
		},
	}
	if found, err := runner.RunOne(s.ctx, 1, time.Minute); !found || err != nil {
		t.Fatalf("invalid stage context = %t, %v", found, err)
	}
	var state, code string
	err := s.conn.QueryRow(s.ctx, "SELECT state, outcome_code FROM agent_runs WHERE id = $1", workOne).Scan(&state, &code)
	if err != nil || state != "failed" || code != "checkpointUnavailable" {
		t.Fatalf("invalid stage outcome = %s, %s, %v", state, code, err)
	}
}
