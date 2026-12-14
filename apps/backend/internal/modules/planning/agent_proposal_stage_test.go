package planning

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

var proposalStageNow = time.Date(2026, 12, 18, 3, 0, 0, 0, time.UTC)

// scriptedModel answers each turn with the next scripted turn or failure.
type scriptedModel struct {
	script   []scriptedTurn
	requests []AgentModelRequest
}

type scriptedTurn struct {
	turn AgentModelTurn
	err  error
}

func (m *scriptedModel) Turn(_ context.Context, request AgentModelRequest) (AgentModelTurn, error) {
	request.Rounds = slices.Clone(request.Rounds)
	m.requests = append(m.requests, request)
	if len(m.script) == 0 {
		return AgentModelTurn{}, errors.New("the script has no more turns")
	}
	next := m.script[0]
	m.script = m.script[1:]
	return next.turn, next.err
}

type recordedCommit struct {
	data     *AgentStageData
	progress AgentProgress
}

// recordingStageStore accounts with the real allowance rules and keeps every
// commit.
type recordingStageStore struct {
	input   AgentStageInput
	commits []recordedCommit
	events  int64
}

func (s *recordingStageStore) Claim(context.Context, int, time.Duration) (AgentClaim, bool, error) {
	return AgentClaim{RunID: "run-1", SessionID: "session-1", ActorID: "account-1", Stage: "proposal",
		StageRevision: 1, ProfileVersion: "fixture", ExpiresAt: proposalStageNow.Add(time.Hour)}, true, nil
}

func (s *recordingStageStore) BeginAgentStage(context.Context, AgentClaim) error { return nil }

func (s *recordingStageStore) LoadAgentStage(context.Context, AgentClaim) (AgentStageInput, error) {
	return s.input, nil
}

func (s *recordingStageStore) CommitAgentStage(_ context.Context, _ AgentClaim, data *AgentStageData, progress AgentProgress) error {
	s.commits = append(s.commits, recordedCommit{data, progress})
	return nil
}

func (s *recordingStageStore) ReserveDispatch(_ context.Context, _ AgentClaim, request AgentDispatchRequest) (AgentDispatchReservation, error) {
	allowance, err := s.input.Usage.Allow(request.Operation, request.BatchSize)
	if err != nil {
		return AgentDispatchReservation{}, err
	}
	s.input.Usage.ToolAttempts += allowance.ToolAttempts
	s.events++
	return AgentDispatchReservation{RunID: "run-1", FirstEventNo: s.events,
		AttemptCount: max(1, allowance.ToolAttempts), Deadline: proposalStageNow.Add(request.Window)}, nil
}

func (s *recordingStageStore) SettleDispatch(context.Context, AgentClaim, AgentDispatchReservation, AgentDispatchSettlement) error {
	return nil
}

func (s *recordingStageStore) outcome(t *testing.T) recordedCommit {
	t.Helper()
	if len(s.commits) == 0 {
		t.Fatal("the stage committed nothing")
	}
	return s.commits[len(s.commits)-1]
}

// stageRelease is proposalRelease with the price level a search result needs.
type stageRelease []AgentPlace

func newStageRelease(without ...string) stageRelease {
	release := slices.DeleteFunc(proposalRelease(), func(place AgentPlace) bool {
		return slices.Contains(without, place.Facts.ID)
	})
	for i := range release {
		release[i].Type, release[i].District, release[i].PriceLevel = "cafe", "d1", 1
	}
	return release
}

func (r stageRelease) Places(context.Context, string) ([]AgentPlace, error) { return r, nil }

func (r stageRelease) TravelMinutes(context.Context, string, []string) (map[Leg]int, error) {
	return nil, nil
}

type proposalStageRun struct {
	stage AgentProposalStage
	model *scriptedModel
	store *recordingStageStore
	waits []time.Duration
}

func newProposalStageRun(release stageRelease, script ...scriptedTurn) *proposalStageRun {
	run := &proposalStageRun{
		model: &scriptedModel{script: script},
		store: &recordingStageStore{input: AgentStageInput{
			CheckedReleaseID: "release-1", Language: Vietnamese, StartingPlaceID: "p01",
			ParticipantRefs: []string{"m1", "m2"}, Days: proposalEvidence().Days,
		}},
	}
	evidence := AgentPlaces{Catalog: release}
	run.stage = AgentProposalStage{
		Model: run.model, Catalog: release, ModelWindow: 30 * time.Second,
		Now: func() time.Time { return proposalStageNow },
		Pause: func(_ context.Context, wait time.Duration) error {
			run.waits = append(run.waits, wait)
			return nil
		},
		Tools: AgentToolGateway{Window: 10 * time.Second, Handlers: map[string]AgentToolHandler{
			"search_places": evidence.SearchPlaces,
			"get_menu":      evidence.Menu,
			"get_profile": func(context.Context, AgentToolScope, json.RawMessage) (json.RawMessage, AgentToolRejection, error) {
				return json.RawMessage(`{"profiles":[{"member":"m1","interests":["coffee"],"visitedPlaceIds":[]}]}`), "", nil
			},
		}},
	}
	return run
}

func (r *proposalStageRun) run(t *testing.T) error {
	t.Helper()
	runner := AgentStageRunner{
		Store: r.store, Now: r.stage.Now, Execute: r.stage.Execute,
		ResolveProfile: func(_ context.Context, version string) (AgentExecutionProfile, error) {
			return AgentExecutionProfile{Version: version, Provider: "fake", Model: "fake",
				PromptRevision: AgentProposalPromptRevision, ToolSchemaRevision: "tools"}, nil
		},
	}
	_, err := runner.RunOne(t.Context(), 1, time.Minute)
	return err
}

func asks(calls ...AgentToolCall) scriptedTurn {
	return scriptedTurn{turn: AgentModelTurn{Calls: calls, Continuation: json.RawMessage(`{"secretContinuation":"thoughts"}`)}}
}

func call(ref, name, arguments string) AgentToolCall {
	return AgentToolCall{Ref: ref, Name: name, Arguments: json.RawMessage(arguments)}
}

func answers(t *testing.T, output any) scriptedTurn {
	t.Helper()
	raw, err := json.Marshal(output)
	if err != nil {
		t.Fatal(err)
	}
	return scriptedTurn{turn: AgentModelTurn{Output: raw}}
}

func fails(err error) scriptedTurn { return scriptedTurn{err: err} }

func stageSearch() scriptedTurn { return asks(call("s", "search_places", `{}`)) }

func stageMenu(places int) scriptedTurn {
	ids := make([]string, places)
	for i := range ids {
		ids[i] = fmt.Sprintf("%q", fmt.Sprintf("p%02d", i+1))
	}
	return asks(call("m", "get_menu", `{"places":[`+strings.Join(ids, ",")+`]}`))
}

func stagePlaceIDs(count int) []string {
	ids := make([]string, count)
	for i := range ids {
		ids[i] = fmt.Sprintf("p%02d", i+1)
	}
	return ids
}

// sevenPlaces proposes p01 to p07, the only eligible places of its release.
func sevenPlaces() proposalOutput {
	out := tenPlaces()
	out.Candidates, out.DayFrame = out.Candidates[:7], out.DayFrame[:2]
	return out
}

func TestAgentProposalStageSendsOnlyScopedTripInputs(t *testing.T) {
	run := newProposalStageRun(newStageRelease(), answers(t, proposalOutput{Candidates: []AgentProposalCandidate{}, DayFrame: []AgentDayFrameEntry{}}))
	run.store.input.Language = English
	run.store.input.Days = []DayDocument{{Date: "2026-12-20", OpensAtMinute: 480, ClosesAtMinute: 1560}}
	if err := run.run(t); err != nil {
		t.Fatal(err)
	}
	request := run.model.requests[0]
	var input map[string]any
	if err := json.Unmarshal([]byte(request.Input), &input); err != nil {
		t.Fatalf("input %q: %v", request.Input, err)
	}
	want := `{"language":"en","travelers":["m1","m2"],"startingPlace":"p01",` +
		`"days":[{"date":"2026-12-20","opensAt":"08:00","closesAt":"02:00","closesNextDay":true}]}`
	var expected map[string]any
	if err := json.Unmarshal([]byte(want), &expected); err != nil {
		t.Fatal(err)
	}
	got, _ := json.Marshal(input)
	wanted, _ := json.Marshal(expected)
	if string(got) != string(wanted) {
		t.Errorf("input = %s, want %s", got, wanted)
	}
	if request.Stage != "proposal" || request.AdvertisesChecks || request.Profile.PromptRevision != "proposal-3" ||
		request.Instructions != agentProposalInstructions {
		t.Errorf("request = %+v", request)
	}
}

// Changing the instructions without a new revision would let a run resume on
// other instructions under the same pinned profile.
func TestAgentProposalPromptRevisionPinsItsInstructions(t *testing.T) {
	digest := sha256.Sum256([]byte(agentProposalInstructions))
	const pinned = "4bba64b1feda19980749afb020e81218927b7302c24ecf879e481912fc4dde62"
	if got := hex.EncodeToString(digest[:]); AgentProposalPromptRevision != "proposal-3" || got != pinned {
		t.Errorf("instructions of %s have digest %s, pinned %s", AgentProposalPromptRevision, got, pinned)
	}
}

// FEAT-006-T13.6-AC-02: one search usually returns enough eligible places, so
// the instructions no longer send the model through the filters page by page.
func TestAgentProposalInstructionsLimitSearching(t *testing.T) {
	for _, want := range []string{
		"One search_places call usually returns enough eligible places.",
		"Search again only when a search returned fewer than 8 eligible places,",
		"or when a traveler's interests need another kind of place.",
		"Stop searching once you have 12 candidates.",
		"Propose 8 to 12 different places.",
		"Give each score a rationale of exactly one plain-text sentence",
	} {
		if !strings.Contains(agentProposalInstructions, want) {
			t.Errorf("instructions lack %q", want)
		}
	}
	if strings.Contains(agentProposalInstructions, "Change the filters to see other places") {
		t.Error("instructions still ask the model to change the filters to see other places")
	}
}

func TestAgentProposalStageAdvertisesOnlyProposalToolsAndKeepsCallOrder(t *testing.T) {
	run := newProposalStageRun(newStageRelease(),
		asks(call("b", "search_places", `{}`), call("a", "get_profile", `{"members":["m1","m2"]}`),
			call("c", "get_travel_time", `{"from":"p01","to":"p02"}`)),
		stageMenu(10), answers(t, tenPlaces()))
	if err := run.run(t); err != nil {
		t.Fatal(err)
	}
	if len(run.model.requests) != 3 {
		t.Fatalf("model turns = %d, want 3", len(run.model.requests))
	}
	declared, err := AgentToolDeclarations(run.model.requests[0].Stage, run.model.requests[0].AdvertisesChecks)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, len(declared))
	for i, tool := range declared {
		names[i] = tool.Name
	}
	if !slices.Equal(names, []string{"get_profile", "search_places", "get_menu"}) {
		t.Errorf("advertised tools = %v", names)
	}
	rounds := run.model.requests[2].Rounds
	if len(rounds) != 2 || len(rounds[0].Replies) != 3 {
		t.Fatalf("rounds = %+v", rounds)
	}
	replies := rounds[0].Replies
	if replies[0].Ref != "b" || replies[1].Ref != "a" || replies[2].Ref != "c" ||
		replies[0].Rejection != "" || replies[1].Rejection != "" || replies[2].Rejection != AgentToolNotAllowed {
		t.Errorf("replies = %+v", replies)
	}
}

func TestAgentProposalStageVerifiesTheFinalOutput(t *testing.T) {
	missingScore := tenPlaces()
	missingScore.Candidates[0].Scores = missingScore.Candidates[0].Scores[:1]
	outOfRange := tenPlaces()
	outOfRange.Candidates[0].Scores[0].Score = 11
	invented := tenPlaces()
	invented.Candidates[0].Scores[0].Rationale = "Vé vào cửa 70.000 đồng."

	complete := AgentProgress{Milestone: "findingCandidates", State: "awaiting_confirmation"}
	broken := AgentProgress{Milestone: "finished", State: "failed", Outcome: "invalidModelOutput"}
	shortfall := AgentProgress{Milestone: "finished", State: "failed", Outcome: "candidateShortfall"}
	for _, tc := range []struct {
		name       string
		release    stageRelease
		script     []scriptedTurn
		progress   AgentProgress
		kind       AgentProposalKind
		candidates int
		reason     AgentProposalReason
	}{
		{"ten scored places", newStageRelease(), []scriptedTurn{stageSearch(), stageMenu(10), answers(t, tenPlaces())},
			complete, AgentProposalComplete, 10, ""},
		{"seven eligible places", newStageRelease("p08", "p09", "p10"), []scriptedTurn{stageSearch(), stageMenu(7), answers(t, sevenPlaces())},
			shortfall, AgentProposalPartial, 7, AgentProposalInsufficientCandidates},
		// Ten places qualify, so proposing seven is not a shortfall of the release.
		{"seven proposed of ten eligible", newStageRelease(), []scriptedTurn{stageSearch(), stageMenu(10), answers(t, sevenPlaces())},
			broken, AgentProposalInvalid, 7, AgentProposalInsufficientCandidates},
		{"a missing score", newStageRelease(), []scriptedTurn{stageSearch(), stageMenu(10), answers(t, missingScore)},
			broken, AgentProposalInvalid, 10, AgentProposalMissingScore},
		{"an invented price", newStageRelease(), []scriptedTurn{stageSearch(), stageMenu(10), answers(t, invented)},
			broken, AgentProposalInvalid, 10, AgentProposalUngroundedRationale},
		// The release holds the price, but the run never retrieved it.
		{"a price never retrieved", newStageRelease(), []scriptedTurn{stageSearch(), answers(t, tenPlaces())},
			broken, AgentProposalInvalid, 10, AgentProposalUngroundedRationale},
		// Malformed output never reaches verification, so nothing is kept.
		{"a score out of range", newStageRelease(), []scriptedTurn{stageSearch(), stageMenu(10), answers(t, outOfRange)},
			broken, "", 0, ""},
		{"a missing day frame field", newStageRelease(), []scriptedTurn{answers(t, map[string]any{"candidates": []any{}})},
			broken, "", 0, ""},
		{"an unusable response", newStageRelease(), []scriptedTurn{{turn: AgentModelTurn{InvalidOutput: true}}},
			broken, "", 0, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			run := newProposalStageRun(tc.release, tc.script...)
			if err := run.run(t); err != nil {
				t.Fatal(err)
			}
			got := run.store.outcome(t)
			if got.progress != tc.progress || got.data == nil {
				t.Fatalf("outcome = %+v with %+v, want %+v", got.progress, got.data, tc.progress)
			}
			proposal := got.data.Proposal
			if tc.kind == "" {
				if proposal != nil {
					t.Fatalf("malformed output kept a proposal: %+v", proposal)
				}
				return
			}
			if proposal == nil || proposal.Kind != tc.kind || len(proposal.Candidates) != tc.candidates ||
				(tc.reason != "" && !slices.Contains(proposal.Reasons, tc.reason)) {
				t.Errorf("proposal = %+v", proposal)
			}
		})
	}
}

func TestAgentProposalStageCheckpointsOnlyCheckedPlaces(t *testing.T) {
	run := newProposalStageRun(newStageRelease(),
		asks(call("m", "get_menu", `{"places":["p02","p01"]}`)),
		asks(call("x", "get_menu", `{"places":["x2"]}`), call("s", "search_places", `{}`)),
		stageMenu(10), answers(t, tenPlaces()))
	// An earlier attempt of this stage had checked a place.
	run.store.input.Checkpoint = AgentStageData{CheckedPlaceIDs: []string{"p09"}}
	if err := run.run(t); err != nil {
		t.Fatal(err)
	}
	if len(run.store.commits) != 4 {
		t.Fatalf("commits = %d, want one per round and the outcome", len(run.store.commits))
	}
	// The rejected call names x2, which is never a checked place.
	all := []string{"p09", "p02", "p01", "p03", "p04", "p05", "p06", "p07", "p08", "p10"}
	for i, want := range [][]string{{"p09", "p02", "p01"}, all, all, all} {
		got := run.store.commits[i]
		if got.data == nil || !slices.Equal(got.data.CheckedPlaceIDs, want) {
			t.Fatalf("commit %d = %+v, want places %v", i, got.data, want)
		}
		if i < 3 && got.progress != (AgentProgress{Milestone: "findingCandidates"}) {
			t.Errorf("commit %d progress = %+v", i, got.progress)
		}
		saved, err := json.Marshal(got.data)
		if err != nil || strings.Contains(string(saved), "secretContinuation") {
			t.Errorf("commit %d keeps provider state: %s, %v", i, saved, err)
		}
	}
}

func TestAgentProposalStageStopsAtTheRunLimit(t *testing.T) {
	run := newProposalStageRun(newStageRelease(), stageSearch(),
		asks(call("a", "search_places", `{}`), call("b", "search_places", `{}`)))
	run.store.input.Usage.ToolAttempts = 8
	if err := run.run(t); err != nil {
		t.Fatal(err)
	}
	got := run.store.outcome(t)
	if got.progress != AgentToolLimitReached.Progress() || got.data == nil || !slices.Equal(got.data.CheckedPlaceIDs, stagePlaceIDs(10)) {
		t.Errorf("outcome = %+v with %+v", got.progress, got.data)
	}
}

func TestAgentProposalStageEndsOnProviderFailures(t *testing.T) {
	throttled := &AgentModelError{Failure: AgentProviderThrottled, RetryAfter: 5 * time.Second}
	for _, tc := range []struct {
		name     string
		script   []scriptedTurn
		progress AgentProgress
		waits    []time.Duration
	}{
		{"quota", []scriptedTurn{stageSearch(), fails(&AgentModelError{Failure: AgentProviderQuotaExhausted})},
			AgentProviderLimitReached.Progress(), nil},
		{"spending cap", []scriptedTurn{fails(&AgentModelError{Failure: AgentProviderSpendCapReached})},
			AgentProviderLimitReached.Progress(), nil},
		{"unavailable", []scriptedTurn{fails(&AgentModelError{Failure: AgentProviderUnavailable})},
			AgentProgress{Milestone: "finished", State: "failed", Outcome: "providerUnavailable"}, nil},
		{"throttled then answered", []scriptedTurn{fails(throttled), stageSearch(), stageMenu(10), answers(t, tenPlaces())},
			AgentProgress{Milestone: "findingCandidates", State: "awaiting_confirmation"}, []time.Duration{5 * time.Second}},
		{"throttled without a wait", []scriptedTurn{fails(&AgentModelError{Failure: AgentProviderThrottled}), fails(&AgentModelError{Failure: AgentProviderUnavailable})},
			AgentProgress{Milestone: "finished", State: "failed", Outcome: "providerUnavailable"}, []time.Duration{time.Second}},
		{"throttled past the processing limit", []scriptedTurn{fails(&AgentModelError{Failure: AgentProviderThrottled, RetryAfter: time.Hour})},
			AgentProcessingLimitReached.Progress(), nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			run := newProposalStageRun(newStageRelease(), tc.script...)
			if err := run.run(t); err != nil {
				t.Fatal(err)
			}
			if got := run.store.outcome(t).progress; got != tc.progress || !slices.Equal(run.waits, tc.waits) {
				t.Errorf("outcome = %+v after waits %v, want %+v after %v", got, run.waits, tc.progress, tc.waits)
			}
		})
	}
}

func TestAgentProposalStageLeavesOtherFailuresToTheExecutor(t *testing.T) {
	lost := errors.New("the model request is lost")
	for name, failure := range map[string]error{"a canceled request": context.Canceled, "another error": lost} {
		t.Run(name, func(t *testing.T) {
			run := newProposalStageRun(newStageRelease(), fails(failure))
			if err := run.run(t); !errors.Is(err, failure) {
				t.Errorf("run = %v, want %v", err, failure)
			}
			if len(run.store.commits) != 0 {
				t.Errorf("committed %+v", run.store.commits)
			}
		})
	}
}

func TestAgentProposalStageRefusesAnIncompleteCompositionOrAnotherStage(t *testing.T) {
	stage := func() AgentStage {
		return AgentStage{Claim: AgentClaim{Stage: "proposal"},
			DispatchObserved: func(context.Context, AgentDispatchRequest, func(context.Context) ([]AgentAttemptReport, error)) error {
				return errors.New("dispatched")
			}}
	}
	for name, change := range map[string]func(*AgentProposalStage, *AgentStage){
		"no model":           func(s *AgentProposalStage, _ *AgentStage) { s.Model = nil },
		"no catalog":         func(s *AgentProposalStage, _ *AgentStage) { s.Catalog = nil },
		"no clock":           func(s *AgentProposalStage, _ *AgentStage) { s.Now = nil },
		"no model window":    func(s *AgentProposalStage, _ *AgentStage) { s.ModelWindow = 0 },
		"a generation claim": func(_ *AgentProposalStage, a *AgentStage) { a.Claim.Stage = "generation" },
	} {
		t.Run(name, func(t *testing.T) {
			run, claimed := newProposalStageRun(newStageRelease()), stage()
			change(&run.stage, &claimed)
			defer func() {
				if recovered := recover(); recovered != nil {
					t.Errorf("the stage panicked: %v", recovered)
				}
			}()
			if _, err := run.stage.Execute(t.Context(), claimed); !errors.Is(err, errAgentProposalStage) {
				t.Errorf("Execute() = %v, want %v", err, errAgentProposalStage)
			}
		})
	}
}
