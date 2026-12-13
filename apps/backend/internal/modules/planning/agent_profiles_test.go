package planning

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// profilePorts fakes the four reads and records each call with what it asked.
type profilePorts struct {
	party     AgentRunParty
	members   []GroupMember
	interests map[string][]string
	visits    map[string][]string
	fail      map[string]error
	calls     []string
	asked     map[string][]string
	actor     Actor
}

func (p *profilePorts) called(port string, ids []string) error {
	p.calls = append(p.calls, port)
	if p.asked == nil {
		p.asked = map[string][]string{}
	}
	p.asked[port] = slices.Clone(ids)
	return p.fail[port]
}

func (p *profilePorts) FindAgentRunParty(_ context.Context, runID string) (AgentRunParty, error) {
	return p.party, p.called("party", []string{runID})
}

type profileGroups struct{ *profilePorts }

func (p profileGroups) Read(_ context.Context, actor Actor, groupID string) (GroupInputs, error) {
	p.actor = actor
	budget := int64(5_000_000)
	return GroupInputs{GroupBudgetVnd: &budget, Members: p.members}, p.called("groups", []string{groupID})
}

type profileInterests struct{ *profilePorts }

func (p profileInterests) Read(_ context.Context, ids []string) (map[string][]string, error) {
	return p.interests, p.called("interests", ids)
}

type profileVisits struct{ *profilePorts }

func (p profileVisits) Read(_ context.Context, ids []string) (map[string][]string, error) {
	return p.visits, p.called("visits", ids)
}

func (p *profilePorts) tool() AgentProfiles {
	return AgentProfiles{Parties: p, Groups: profileGroups{p}, Interests: profileInterests{p}, Visits: profileVisits{p}}
}

const (
	linhAccount = "00000000-0000-0000-0000-00000000000A"
	minhAccount = "00000000-0000-0000-0000-00000000000b"
	linhLower   = "00000000-0000-0000-0000-00000000000a"
)

// groupProfiles is a two-person group trip whose creator is Linh.
func groupProfiles() *profilePorts {
	group, linhCap := "group-1", int64(765_432)
	return &profilePorts{
		party: AgentRunParty{Creator: Actor{AccountID: linhAccount, Role: "member", Status: "active"}, GroupID: &group,
			Accounts: map[string]string{"traveler-1": linhAccount, "traveler-2": minhAccount}},
		members: []GroupMember{
			{AccountID: linhLower, DisplayName: "Linh Private", Eligible: true, PersonalCapVnd: &linhCap},
			{AccountID: minhAccount, DisplayName: "Minh Private", Eligible: true},
		},
		interests: map[string][]string{linhLower: {"coffee", "art"}, minhAccount: nil},
		visits:    map[string][]string{linhLower: {"p002", "p001"}},
	}
}

func profileScope() AgentToolScope {
	return AgentToolScope{RunID: "run-1", ActorID: linhAccount, Stage: "proposal", ParticipantRefs: []string{"traveler-1", "traveler-2"}}
}

// FEAT-006-T03.3-AC-01
func TestAgentProfilesAnswersTwentyTravelersAsOneAttempt(t *testing.T) {
	ports := groupProfiles()
	ports.party.Accounts, ports.members, ports.interests = map[string]string{}, nil, map[string][]string{}
	refs := make([]string, 20)
	for i := range refs {
		refs[i] = fmt.Sprintf("traveler-%d", i+1)
		account := fmt.Sprintf("00000000-0000-0000-0000-0000000001%02d", i)
		ports.party.Accounts[refs[i]] = account
		ports.members = append(ports.members, GroupMember{AccountID: account, Eligible: true})
		ports.interests[account] = []string{"coffee"}
	}
	store := newGatewayStore("proposal", 0)
	store.input.ParticipantRefs = refs
	named, err := json.Marshal(map[string][]string{"members": refs})
	if err != nil {
		t.Fatal(err)
	}
	gateway := AgentToolGateway{Window: 1e9, Handlers: map[string]AgentToolHandler{"get_profile": ports.tool().Handle}}
	var replies []AgentToolReply
	inStage(t, store, nil, func(ctx context.Context, stage AgentStage) {
		replies, err = gateway.RunRound(ctx, stage, false, []AgentToolCall{{Ref: "c1", Name: "get_profile", Arguments: named}})
	})
	if err != nil || len(replies) != 1 || replies[0].Rejection != "" {
		t.Fatalf("replies = %s, error %v", replies, err)
	}
	var result struct {
		Profiles []struct{ Member string } `json:"profiles"`
	}
	if err := json.Unmarshal(replies[0].Content, &result); err != nil || len(result.Profiles) != 20 || result.Profiles[19].Member != "traveler-20" {
		t.Fatalf("profiles = %+v, %v", result, err)
	}
	if store.input.Usage.ToolAttempts != 1 || !slices.Equal(ports.calls, []string{"party", "groups", "interests", "visits"}) ||
		len(ports.asked["interests"]) != 20 || len(ports.asked["visits"]) != 20 {
		t.Errorf("%d attempts, port calls %v", store.input.Usage.ToolAttempts, ports.calls)
	}
}

// FEAT-006-T03.3-AC-02: only the reference, the tags and the place IDs leave.
func TestAgentProfilesCarryOnlyRunLocalFacts(t *testing.T) {
	linh := `{"member":"traveler-1","interests":["coffee","art"],"visitedPlaceIds":["p002","p001"]}`
	minh := `{"member":"traveler-2","interests":[],"visitedPlaceIds":[]}`
	for arguments, want := range map[string]string{
		`{"members":["traveler-2","traveler-1"]}`: `{"profiles":[` + minh + `,` + linh + `]}`,
		`{"member":"traveler-1"}`:                 `{"profiles":[` + linh + `]}`,
	} {
		ports := groupProfiles()
		content, rejection, err := ports.tool().Handle(context.Background(), profileScope(), json.RawMessage(arguments))
		if err != nil || rejection != "" || string(content) != want {
			t.Errorf("%s gave %s, %q, %v", arguments, content, rejection, err)
		}
		if ports.actor != ports.party.Creator || !slices.Equal(ports.asked["groups"], []string{"group-1"}) ||
			!slices.Equal(ports.asked["party"], []string{"run-1"}) {
			t.Errorf("authorized as %+v through %v", ports.actor, ports.asked)
		}
	}
}

// FEAT-006-T03.3-AC-01: an individual trip has no group to ask.
func TestAgentProfilesOfAnIndividualTripSkipTheGroup(t *testing.T) {
	ports := groupProfiles()
	ports.party.GroupID = nil
	content, rejection, err := ports.tool().Handle(context.Background(), profileScope(), json.RawMessage(`{"member":"traveler-1"}`))
	if err != nil || rejection != "" || !strings.Contains(string(content), `"member":"traveler-1"`) ||
		!slices.Equal(ports.calls, []string{"party", "interests", "visits"}) {
		t.Fatalf("%s, %q, %v after %v", content, rejection, err, ports.calls)
	}
}

// FEAT-006-T03.3-AC-03
func TestAgentProfilesRejectWhoTheRunMayNotRead(t *testing.T) {
	for name, tc := range map[string]struct {
		arguments string
		change    func(*profilePorts)
		calls     []string
	}{
		"unknown reference":          {`{"member":"traveler-9"}`, func(*profilePorts) {}, []string{"party"}},
		"one unknown in a batch":     {`{"members":["traveler-1","traveler-9"]}`, func(*profilePorts) {}, []string{"party"}},
		"an account id as reference": {`{"member":"` + linhAccount + `"}`, func(*profilePorts) {}, []string{"party"}},
		"member no longer active": {`{"members":["traveler-1","traveler-2"]}`,
			func(p *profilePorts) { p.members[1].Eligible = false }, []string{"party", "groups"}},
		"member left the group": {`{"member":"traveler-2"}`,
			func(p *profilePorts) { p.members = p.members[:1] }, []string{"party", "groups"}},
		"creator left the group": {`{"member":"traveler-1"}`,
			func(p *profilePorts) { p.fail = map[string]error{"groups": ErrGroupNotFound} }, []string{"party", "groups"}},
		"creator lost access": {`{"member":"traveler-1"}`,
			func(p *profilePorts) { p.fail = map[string]error{"groups": ErrAccessDenied} }, []string{"party", "groups"}},
		"account no longer a member": {`{"members":["traveler-1","traveler-2"]}`,
			func(p *profilePorts) { delete(p.interests, minhAccount) }, []string{"party", "groups", "interests"}},
		"individual no longer a member": {`{"member":"traveler-1"}`,
			func(p *profilePorts) { p.party.GroupID, p.interests = nil, map[string][]string{} }, []string{"party", "interests"}},
	} {
		t.Run(name, func(t *testing.T) {
			ports := groupProfiles()
			tc.change(ports)
			content, rejection, err := ports.tool().Handle(context.Background(), profileScope(), json.RawMessage(tc.arguments))
			if err != nil || rejection != "resourceNotAllowed" || content != nil {
				t.Errorf("%s, %q, %v", content, rejection, err)
			}
			if !slices.Equal(ports.calls, tc.calls) {
				t.Errorf("reads = %v, want %v", ports.calls, tc.calls)
			}
		})
	}
}

// FEAT-006-T03.3-AC-03: a failed read is a failure, never a partial profile.
func TestAgentProfilesReportAFailedRead(t *testing.T) {
	boom := errors.New("boom")
	for _, port := range []string{"party", "groups", "interests", "visits"} {
		ports := groupProfiles()
		ports.fail = map[string]error{port: boom}
		content, rejection, err := ports.tool().Handle(context.Background(), profileScope(), json.RawMessage(`{"member":"traveler-1"}`))
		if !errors.Is(err, boom) || rejection != "" || content != nil || ports.calls[len(ports.calls)-1] != port {
			t.Errorf("%s: %s, %q, %v after %v", port, content, rejection, err, ports.calls)
		}
	}
}
