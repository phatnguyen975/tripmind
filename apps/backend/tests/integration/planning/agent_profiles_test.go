//go:build integration

package planningintegration

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/bootstrap"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// FEAT-006-T03.3-AC-01, AC-02, AC-03: one get_profile round over the real
// stores names twenty travelers, is charged once, and stops answering for a
// traveler who lost access.
func TestAgentProfileToolReadsTheAuthorizedParticipants(t *testing.T) {
	s := newStore(t)
	seedAgentWork(t, s)
	s.exec(`UPDATE planning_sessions SET group_id = $2 WHERE id = $1`, sessionOne, groupID)
	s.exec(`UPDATE agent_runs SET state = 'cancelled', finished_at = queued_at WHERE id = $1`, workTwo)

	accounts := []string{linhID, minhID}
	for i := 3; i <= 20; i++ {
		account := fmt.Sprintf("00000000-0000-0000-0000-0000000002%02d", i)
		s.exec(`INSERT INTO accounts (id, email, display_name, role, status, password_hash, activated_at)
			VALUES ($1, $2, 'Private Name', 'member', 'active', 'hash', now())`, account, fmt.Sprintf("t%d@example.test", i))
		s.exec(`INSERT INTO group_memberships (group_id, account_id, joined_at) VALUES ($1, $2, '2026-12-02 10:00:00+00')`, groupID, account)
		accounts = append(accounts, account)
	}
	participants := make([]map[string]any, len(accounts))
	refs := make([]string, len(accounts))
	for i, account := range accounts {
		refs[i] = fmt.Sprintf("traveler-%d", i+1)
		participants[i] = map[string]any{"ref": refs[i], "accountId": account, "personalCapVnd": 765432}
	}
	snapshot, err := json.Marshal(map[string]any{"language": "en", "startingPlaceId": "p001", "participants": participants})
	if err != nil {
		t.Fatal(err)
	}
	s.exec(`UPDATE agent_runs SET input_snapshot = $2 WHERE id = $1`, workOne, snapshot)

	s.exec(`UPDATE accounts SET interest_tags = '{coffee,art}' WHERE id = $1`, linhID)
	for visit, item := range []struct{ account, place, at string }{
		{linhID, "p002", "2026-12-01 03:00:00+00"},
		{linhID, "p001", "2026-12-02 03:00:00+00"},
		{linhID, "p001", "2026-12-03 03:00:00+00"},
		{minhID, "p003", "2026-12-04 03:00:00+00"},
	} {
		s.exec(`INSERT INTO place_check_ins (id, account_id, place_id, checked_in_at) VALUES ($1, $2, $3, $4)`,
			fmt.Sprintf("00000000-0000-0000-0000-0000000003%02d", visit), item.account, item.place, item.at)
	}
	s.exec(`INSERT INTO saved_places (account_id, place_id, saved_at) VALUES ($1, 'p004', now())`, linhID)

	now := time.Date(2026, 12, 7, 3, 1, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	work := postgres.PlanningAgentWork{Pool: s.pool, Now: clock}
	gateway := planning.AgentToolGateway{Window: time.Second, Handlers: map[string]planning.AgentToolHandler{
		"get_profile": bootstrap.PlanningAgentProfiles(s.pool).Handle,
	}}
	named, err := json.Marshal(map[string]string{"member": refs[0]})
	if err != nil {
		t.Fatal(err)
	}
	ask := func(ctx context.Context, stage planning.AgentStage, ref string, arguments []byte) planning.AgentToolReply {
		t.Helper()
		replies, err := gateway.RunRound(ctx, stage, false,
			[]planning.AgentToolCall{{Ref: ref, Name: "get_profile", Arguments: arguments}})
		if err != nil || len(replies) != 1 {
			t.Fatalf("round %s = %s, %v", ref, replies, err)
		}
		return replies[0]
	}
	ran := false
	runner := planning.AgentStageRunner{Store: work, Now: clock,
		ResolveProfile: func(_ context.Context, version string) (planning.AgentExecutionProfile, error) {
			return planning.AgentExecutionProfile{Version: version, Provider: "fake", Model: "fake",
				PromptRevision: "p1", ToolSchemaRevision: "t1"}, nil
		},
		Execute: func(ctx context.Context, stage planning.AgentStage) (planning.AgentStageOutput, error) {
			ran = true
			reply := ask(ctx, stage, "c1", named)
			var result struct {
				Profiles []struct {
					Member          string   `json:"member"`
					Interests       []string `json:"interests"`
					VisitedPlaceIDs []string `json:"visitedPlaceIds"`
				} `json:"profiles"`
			}
			if err := json.Unmarshal(reply.Content, &result); err != nil || len(result.Profiles) != 20 {
				t.Fatalf("reply = %s, %v", reply.Content, err)
			}
			for i, want := range []string{
				`{"Member":"traveler-1","Interests":["coffee","art"],"VisitedPlaceIDs":["p001","p002"]}`,
				`{"Member":"traveler-2","Interests":[],"VisitedPlaceIDs":["p003"]}`,
				`{"Member":"traveler-3","Interests":[],"VisitedPlaceIDs":[]}`,
			} {
				profile := result.Profiles[i]
				got := fmt.Sprintf(`{"Member":%q,"Interests":%s,"VisitedPlaceIDs":%s}`,
					profile.Member, mustJSON(t, profile.Interests), mustJSON(t, profile.VisitedPlaceIDs))
				if got != want {
					t.Errorf("profile %d = %s, want %s", i+1, got, want)
				}
			}
			for _, private := range append([]string{"Linh", "Private Name", "example.test", "765432", "2026-12-0", "p004"}, accounts...) {
				if strings.Contains(string(reply.Content), private) {
					t.Errorf("the result carries %q", private)
				}
			}
			var attempts int
			if err := s.conn.QueryRow(s.ctx, `SELECT tool_attempt_count FROM agent_runs WHERE id = $1`, workOne).Scan(&attempts); err != nil || attempts != 5 {
				t.Errorf("tool attempts = %d, %v; want the seeded 4 and this one", attempts, err)
			}

			s.exec(`UPDATE accounts SET status = 'suspended' WHERE id = $1`, minhID)
			if reply := ask(ctx, stage, "c2", []byte(`{"member":"traveler-1"}`)); reply.Rejection != planning.AgentToolResourceNotAllowed {
				t.Errorf("suspended traveler: %s", reply.Content)
			}
			s.exec(`DELETE FROM group_memberships WHERE group_id = $1 AND account_id = $2`, groupID, accounts[2])
			if reply := ask(ctx, stage, "c3", []byte(`{"member":"traveler-3"}`)); reply.Rejection != planning.AgentToolResourceNotAllowed {
				t.Errorf("departed traveler: %s", reply.Content)
			}
			// The anchor remains eligible, but this scoped lookup needs the
			// whole selected party. It must not silently return a partial group.
			if reply := ask(ctx, stage, "c4", []byte(`{"member":"traveler-1"}`)); reply.Rejection != planning.AgentToolResourceNotAllowed {
				t.Errorf("stale selected party: %s", reply.Content)
			}
			return planning.AgentStageOutput{Progress: planning.AgentProgress{Milestone: "finished", State: "failed", Outcome: "invalidModelOutput"}}, nil
		},
	}
	if found, err := runner.RunOne(s.ctx, 1, time.Minute); !found || err != nil || !ran {
		t.Fatalf("stage = %t, %v, ran %t", found, err, ran)
	}
}

// FEAT-006-T03.3-AC-03: an individual run names its creator and no group.
func TestAgentRunPartyOfAnIndividualTrip(t *testing.T) {
	s := newStore(t)
	seedAgentWork(t, s)
	s.exec(`UPDATE agent_runs SET input_snapshot = jsonb_build_object('participants',
		jsonb_build_array(jsonb_build_object('ref', 'traveler-1', 'accountId', $2::text))) WHERE id = $1`, workOne, linhID)
	party, err := postgres.PlanningAgentWork{Pool: s.pool}.FindAgentRunParty(s.ctx, workOne)
	want := planning.AgentRunParty{Creator: planning.Actor{AccountID: linhID, Role: "member", Status: "active"},
		Accounts: map[string]string{"traveler-1": linhID}}
	if err != nil || !reflect.DeepEqual(party, want) {
		t.Fatalf("party = %+v, %v", party, err)
	}
}

func mustJSON(t *testing.T, value any) string {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(encoded)
}
