//go:build integration

package planningintegration

import (
	"context"
	"encoding/base64"
	"strings"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/bootstrap"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// seedConfirmedGeneration seeds two queued runs and moves the older one to a
// confirmed generation stage.
func seedConfirmedGeneration(t *testing.T, s *store) {
	t.Helper()
	seedAgentWork(t, s)
	s.exec(`INSERT INTO agent_candidate_selections (run_id, selection_revision, proposal, pinned_place_ids,
		removed_place_ids, confirmed_at, confirmation_digest)
		VALUES ($1, 1, '{}', '{}', '{}', '2026-12-07T03:00:00Z', sha256('confirmation'::bytea))`, workOne)
	s.exec(`UPDATE agent_runs SET stage = 'generation', selection_revision = 1,
		queued_at = '2026-12-07T02:00:00Z', admitted_at = '2026-12-07T02:00:00Z' WHERE id = $1`, workOne)
}

// runRecord is everything a claim would change on a run.
func runRecord(t *testing.T, s *store, runID string) string {
	t.Helper()
	var record string
	if err := s.conn.QueryRow(s.ctx, `SELECT concat_ws(' ', state, stage, claim_token, claim_expires_at, progress_revision,
		(SELECT count(*) FROM agent_run_events e WHERE e.run_id = r.id))
		FROM agent_runs r WHERE id = $1`, runID).Scan(&record); err != nil {
		t.Fatal(err)
	}
	return record
}

// A server that runs only the proposal stage leaves a confirmed run alone, so
// the run holds no processing slot and stays claimable.
func TestAgentClaimTakesOnlyTheStagesItRuns(t *testing.T) {
	for name, arrange := range map[string]string{
		"queued": "",
		"expired lease": `UPDATE agent_runs SET state = 'processing', claim_token = gen_random_uuid(),
			claim_expires_at = '2026-12-07T03:00:00Z' WHERE id = $1`,
	} {
		t.Run(name, func(t *testing.T) {
			s := newStore(t)
			seedConfirmedGeneration(t, s)
			if arrange != "" {
				s.exec(arrange, workOne)
			}
			now := func() time.Time { return time.Date(2026, 12, 7, 3, 1, 0, 0, time.UTC) }
			before := runRecord(t, s, workOne)
			proposals := postgres.PlanningAgentWork{Pool: s.pool, Now: now, Stages: []string{"proposal"},
				ProfileVersion: "work-profile-v1"}
			claim, found, err := proposals.Claim(s.ctx, 1, time.Minute)
			if err != nil || !found || claim.RunID != workTwo {
				t.Errorf("claim = %+v, %t, %v, want the queued proposal", claim, found, err)
			}
			if got := runRecord(t, s, workOne); got != before {
				t.Errorf("confirmed run = %s, was %s", got, before)
			}
			every := postgres.PlanningAgentWork{Pool: s.pool, Now: now}
			claim, found, err = every.Claim(s.ctx, 2, time.Minute)
			if err != nil || !found || claim.RunID != workOne || claim.Stage != "generation" {
				t.Errorf("claim of every stage = %+v, %t, %v", claim, found, err)
			}
		})
	}
}

// A run of another bundle cannot resume on this server, so it is claimed at
// any stage and ended.
func TestAgentClaimTakesAnotherBundlesRunAtAnyStage(t *testing.T) {
	s := newStore(t)
	seedConfirmedGeneration(t, s)
	work := postgres.PlanningAgentWork{Pool: s.pool,
		Now:    func() time.Time { return time.Date(2026, 12, 7, 3, 1, 0, 0, time.UTC) },
		Stages: []string{"proposal"}, ProfileVersion: "work-profile-v2"}
	claim, found, err := work.Claim(s.ctx, 1, time.Minute)
	if err != nil || !found || claim.RunID != workOne || claim.Stage != "generation" {
		t.Errorf("claim = %+v, %t, %v, want the older run of the earlier bundle", claim, found, err)
	}
}

// The composed server claims with the stages it was given.
func TestAgentServerLeavesStagesItDoesNotRunQueued(t *testing.T) {
	s := newStore(t)
	seedConfirmedGeneration(t, s)
	before := runRecord(t, s, workOne)
	key := func(ch string) string { return base64.StdEncoding.EncodeToString([]byte(strings.Repeat(ch, 32))) }
	values := map[string]string{
		"DATABASE_URL": s.database.DSN, "ACCESS_TOKEN_SIGNING_KEY": key("x"),
		"REGISTRATION_REF_SIGNING_KEY": key("y"), "ACTIVATION_CODE_DIGEST_KEY": key("z"),
		"GOOGLE_CLIENT_ID": "fixture.apps.googleusercontent.com", "EMAIL_PROVIDER": "mailpit",
		"EMAIL_FROM": "TripMind <noreply@example.test>", "MAILPIT_SMTP_ADDR": "127.0.0.1:1",
		"AGENT_MODE_ENABLED": "true", "AGENT_MODEL_PROFILE_VERSION": "work-profile-v1",
		"AGENT_PENDING_LIMIT": "20", "AGENT_PROCESSING_LIMIT": "2",
	}
	entered := make(chan string, 4)
	_, stop, err := bootstrap.NewHandlerWithAgentStages(s.ctx, func(name string) string { return values[name] },
		"https://tripmind.example.test", bootstrap.AgentStages{
			Stages: []string{"proposal"},
			ResolveProfile: func(_ context.Context, version string) (planning.AgentExecutionProfile, error) {
				return planning.AgentExecutionProfile{Version: version, Provider: "fake", Model: "fixture",
					PromptRevision: "fixture", ToolSchemaRevision: "fixture"}, nil
			},
			Execute: func(ctx context.Context, stage planning.AgentStage) (planning.AgentStageOutput, error) {
				entered <- stage.Claim.RunID
				<-ctx.Done()
				return planning.AgentStageOutput{}, ctx.Err()
			},
		})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(stop)
	select {
	case runID := <-entered:
		if runID != workTwo {
			t.Errorf("the server ran %s, want the queued proposal", runID)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the server claimed nothing")
	}
	// The executor scans once a second and has a second, free slot.
	select {
	case runID := <-entered:
		t.Errorf("the server also ran %s", runID)
	case <-time.After(2500 * time.Millisecond):
	}
	if got := runRecord(t, s, workOne); got != before {
		t.Errorf("confirmed run = %s, was %s", got, before)
	}
}
