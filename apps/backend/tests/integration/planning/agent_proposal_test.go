//go:build integration

package planningintegration

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// proposalOf is a checked proposal of the first places of the release, each
// scored for one traveler.
func proposalOf(kind planning.AgentProposalKind, places int, reasons ...planning.AgentProposalReason) planning.AgentCheckedProposal {
	checked := planning.AgentCheckedProposal{Kind: kind, Reasons: reasons}
	for i := 1; i <= places; i++ {
		checked.Candidates = append(checked.Candidates, planning.AgentProposalCandidate{
			Place: fmt.Sprintf("p%03d", i), Scores: []planning.AgentProposalScore{
				{Member: "traveler-1", Score: 7.5, Rationale: "Fits the trip."},
			},
		})
	}
	checked.DayFrame = []planning.AgentDayFrameEntry{{Date: "2026-12-20", Period: "morning", PlaceIDs: []string{"p001", "p002"}}}
	return checked
}

// proposalRunner runs proposal work on the seeded runs with a fixed clock.
func proposalRunner(work postgres.PlanningAgentWork, execute func(context.Context, planning.AgentStage) (planning.AgentStageOutput, error)) planning.AgentStageRunner {
	return planning.AgentStageRunner{
		Store: work, Now: work.Now, Execute: execute,
		ResolveProfile: func(_ context.Context, version string) (planning.AgentExecutionProfile, error) {
			return planning.AgentExecutionProfile{Version: version, Provider: "fake", Model: "fake",
				PromptRevision: "fixture", ToolSchemaRevision: "fixture"}, nil
		},
	}
}

// commitProposal ends the first seeded run's proposal stage with a proposal.
func commitProposal(t *testing.T, s *store, work postgres.PlanningAgentWork, checked planning.AgentCheckedProposal) planning.AgentStageOutput {
	t.Helper()
	output := checked.StageOutput()
	runner := proposalRunner(work, func(context.Context, planning.AgentStage) (planning.AgentStageOutput, error) {
		return output, nil
	})
	if found, err := runner.RunOne(s.ctx, 1, time.Minute); !found || err != nil {
		t.Fatalf("proposal stage = %t, %v", found, err)
	}
	return output
}

// confirmProposal stands in for the confirmation task's commit.
func confirmProposal(s *store, at time.Time) {
	s.exec(`UPDATE agent_candidate_selections SET confirmed_at = $2, confirmation_digest = sha256('confirmation'::bytea)
		WHERE run_id = $1`, workOne, at)
	s.exec(`UPDATE agent_runs SET state = 'queued', stage = 'generation', stage_revision = stage_revision + 1,
		queued_at = $2 WHERE id = $1`, workOne, at)
}

func TestAgentCompleteProposalAwaitsConfirmation(t *testing.T) {
	s := newStore(t)
	seedAgentWork(t, s)
	now := time.Date(2026, 12, 7, 3, 1, 0, 0, time.UTC)
	work := postgres.PlanningAgentWork{Pool: s.pool, Now: func() time.Time { return now }}
	output := commitProposal(t, s, work, proposalOf(planning.AgentProposalComplete, 8))

	// The claim published revision 2; the outcome publishes revision 3.
	var saved bool
	var proposal []byte
	var checkpoint string
	err := s.conn.QueryRow(s.ctx, `SELECT r.state = 'awaiting_confirmation' AND r.selection_revision = 1
			AND r.claim_token IS NULL AND r.claim_expires_at IS NULL AND r.finished_at IS NULL
			AND r.outcome_code IS NULL AND r.progress_revision = 3
			AND c.pinned_place_ids = '{}' AND c.removed_place_ids = '{}'
			AND c.confirmed_at IS NULL AND c.confirmation_digest IS NULL
			AND (SELECT e.details->>'state' FROM agent_run_events e WHERE e.run_id = r.id
				ORDER BY e.event_no DESC LIMIT 1) = 'awaiting_confirmation',
			c.proposal, r.checkpoint::text
		FROM agent_runs r JOIN agent_candidate_selections c ON c.run_id = r.id AND c.selection_revision = 1
		WHERE r.id = $1`, workOne).Scan(&saved, &proposal, &checkpoint)
	if err != nil || !saved {
		t.Fatalf("complete proposal saved = %t, %v", saved, err)
	}
	kept, err := planning.DecodeAgentSelectionProposal(proposal)
	if err != nil || output.Data == nil || !reflect.DeepEqual(&kept, output.Data.Proposal) {
		t.Errorf("stored proposal = %+v, %v", kept, err)
	}
	var duplicated bool
	if err := s.conn.QueryRow(s.ctx, "SELECT checkpoint->'data' ? 'proposal' FROM agent_runs WHERE id = $1",
		workOne).Scan(&duplicated); err != nil || duplicated {
		t.Errorf("checkpoint repeats the selection row's proposal: %s, %v", checkpoint, err)
	}
}

func TestAgentUnconfirmableProposalStaysInTheCheckpoint(t *testing.T) {
	for _, tc := range []struct {
		name, kind, outcome, reason string
		checked                     planning.AgentCheckedProposal
	}{
		{"shortfall", "partial", "candidateShortfall", "insufficientCandidates",
			proposalOf(planning.AgentProposalPartial, 7, planning.AgentProposalInsufficientCandidates)},
		{"scoring defect", "invalid", "invalidModelOutput", "missingScore",
			proposalOf(planning.AgentProposalInvalid, 7, planning.AgentProposalMissingScore)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newStore(t)
			seedAgentWork(t, s)
			now := time.Date(2026, 12, 7, 3, 1, 0, 0, time.UTC)
			work := postgres.PlanningAgentWork{Pool: s.pool, Now: func() time.Time { return now }}
			commitProposal(t, s, work, tc.checked)

			var saved bool
			err := s.conn.QueryRow(s.ctx, `SELECT state = 'failed' AND outcome_code = $2 AND finished_at = $3
					AND selection_revision IS NULL AND claim_token IS NULL
					AND checkpoint->>'v' = '1' AND checkpoint->'data'->'proposal'->>'v' = '1'
					AND checkpoint->'data'->'proposal'->>'kind' = $4
					AND checkpoint->'data'->'proposal'->'reasons' = jsonb_build_array($5::text)
					AND jsonb_array_length(checkpoint->'data'->'proposal'->'candidates') = 7
					AND NOT EXISTS (SELECT 1 FROM agent_candidate_selections WHERE run_id = id)
				FROM agent_runs WHERE id = $1`, workOne, tc.outcome, now, tc.kind, tc.reason).Scan(&saved)
			if err != nil || !saved {
				t.Fatalf("unconfirmable proposal saved = %t, %v", saved, err)
			}
		})
	}
}

func TestAgentProposalCommitsOnlyUnderTheCurrentClaim(t *testing.T) {
	const lease = time.Minute
	for _, lost := range []string{"expired claim", "replaced claim", "changed input revision", "closed session"} {
		t.Run(lost, func(t *testing.T) {
			s := newStore(t)
			seedAgentWork(t, s)
			now := time.Date(2026, 12, 7, 3, 1, 0, 0, time.UTC)
			work := postgres.PlanningAgentWork{Pool: s.pool, Now: func() time.Time { return now }}
			take := func() planning.AgentClaim {
				claim, found, err := work.Claim(s.ctx, 2, lease)
				if err != nil || !found {
					t.Fatalf("claim = %t, %v", found, err)
				}
				return claim
			}
			claim := take()
			var current planning.AgentClaim
			switch lost {
			case "expired claim":
				now = now.Add(lease)
			case "replaced claim":
				now = now.Add(lease)
				current = take()
			case "changed input revision":
				s.exec("UPDATE planning_sessions SET input_revision = 2 WHERE id = $1", claim.SessionID)
			case "closed session":
				sessions := postgres.PlanningSessions{Pool: s.pool, AgentModeEnabled: true}
				if _, err := sessions.CancelSession(s.ctx, claim.ActorID, claim.SessionID, now); err != nil {
					t.Fatal(err)
				}
			}
			saved := func() (row string) {
				err := s.conn.QueryRow(s.ctx, `SELECT concat_ws('|', r.state, r.progress_revision, r.stage_revision,
						r.selection_revision, r.checkpoint, r.claim_token,
						(SELECT count(*) FROM agent_run_events e WHERE e.run_id = r.id),
						(SELECT count(*) FROM agent_candidate_selections c WHERE c.run_id = r.id))
					FROM agent_runs r WHERE r.id = $1`, claim.RunID).Scan(&row)
				if err != nil {
					t.Fatal(err)
				}
				return row
			}
			output := proposalOf(planning.AgentProposalComplete, 8).StageOutput()
			before := saved()
			if _, err := work.CommitAgentStage(s.ctx, claim, output.Data, output.Progress); !errors.Is(err, planning.ErrAgentClaimStale) {
				t.Fatalf("commit after %s = %v, want %v", lost, err, planning.ErrAgentClaimStale)
			}
			if after := saved(); after != before {
				t.Fatalf("commit after %s changed the run: %s, was %s", lost, after, before)
			}

			// The same commit under a current claim does write the selection.
			if current.Token == "" {
				current = take()
			}
			if _, err := work.CommitAgentStage(s.ctx, current, output.Data, output.Progress); err != nil {
				t.Fatal(err)
			}
			var written bool
			err := s.conn.QueryRow(s.ctx, `SELECT EXISTS (SELECT 1 FROM agent_candidate_selections
				WHERE run_id = $1 AND selection_revision = 1)`, current.RunID).Scan(&written)
			if err != nil || !written {
				t.Fatalf("current claim wrote a selection = %t, %v", written, err)
			}
		})
	}
}

func TestAgentResumedRunDecodesTheStoredProposal(t *testing.T) {
	for _, stored := range []string{"readable", "another row version", "another checkpoint version"} {
		t.Run(stored, func(t *testing.T) {
			s := newStore(t)
			seedAgentWork(t, s)
			// Only the first run resumes; the second was queued before the confirmation.
			s.exec("UPDATE agent_runs SET state = 'cancelled', finished_at = queued_at WHERE id = $1", workTwo)
			now := time.Date(2026, 12, 7, 3, 1, 0, 0, time.UTC)
			work := postgres.PlanningAgentWork{Pool: s.pool, Now: func() time.Time { return now }}
			var want *planning.AgentStoredProposal
			switch stored {
			case "another checkpoint version":
				s.exec(`UPDATE agent_runs SET checkpoint = '{"v":1,"stage":"proposal","stageRevision":1,"data":{"proposal":
					{"v":2,"kind":"partial","candidates":[],"dayFrame":[]}}}' WHERE id = $1`, workOne)
			default:
				output := commitProposal(t, s, work, proposalOf(planning.AgentProposalComplete, 8))
				if output.Data == nil {
					t.Fatal("no proposal to resume")
				}
				want = output.Data.Proposal
				confirmProposal(s, now)
				if stored == "another row version" {
					s.exec(`UPDATE agent_candidate_selections SET proposal = jsonb_set(proposal, '{v}', '2')
						WHERE run_id = $1`, workOne)
				}
			}
			ran := false
			runner := proposalRunner(work, func(_ context.Context, stage planning.AgentStage) (planning.AgentStageOutput, error) {
				ran = true
				if !reflect.DeepEqual(stage.Input.Proposal, want) {
					t.Errorf("resumed proposal = %+v, want %+v", stage.Input.Proposal, want)
				}
				return planning.AgentStageOutput{Progress: planning.AgentProgress{
					Milestone: "finished", State: "failed", Outcome: "providerUnavailable"}}, nil
			})
			if found, err := runner.RunOne(s.ctx, 1, time.Minute); !found || err != nil {
				t.Fatalf("resumed stage = %t, %v", found, err)
			}
			var outcome string
			if err := s.conn.QueryRow(s.ctx, "SELECT outcome_code FROM agent_runs WHERE id = $1", workOne).Scan(&outcome); err != nil {
				t.Fatal(err)
			}
			readable := stored == "readable"
			wantOutcome := "checkpointUnavailable"
			if readable {
				wantOutcome = "providerUnavailable"
			}
			if ran != readable || outcome != wantOutcome {
				t.Fatalf("stage ran %t with outcome %s, want %t and %s", ran, outcome, readable, wantOutcome)
			}
		})
	}
}
