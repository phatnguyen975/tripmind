package planning

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

type isolatedAgentStageStore struct {
	claim       AgentClaim
	input       AgentStageInput
	progress    AgentProgress
	result      *AgentStageData
	reserved    int
	resolutions int
	began       int
}

func (s *isolatedAgentStageStore) BeginAgentStage(context.Context, AgentClaim) error {
	s.began++
	return nil
}

func (s *isolatedAgentStageStore) Claim(context.Context, int, time.Duration) (AgentClaim, bool, error) {
	return s.claim, true, nil
}

func (s *isolatedAgentStageStore) LoadAgentStage(context.Context, AgentClaim) (AgentStageInput, error) {
	return s.input, nil
}

func (s *isolatedAgentStageStore) CommitAgentStage(_ context.Context, _ AgentClaim, data *AgentStageData, progress AgentProgress) (AgentUsage, error) {
	s.progress, s.result = progress, data
	return s.input.Usage, nil
}

func (s *isolatedAgentStageStore) ReserveDispatch(_ context.Context, _ AgentClaim, request AgentDispatchRequest) (AgentDispatchReservation, error) {
	allowance, err := s.input.Usage.Allow(request.Operation, request.BatchSize)
	if err != nil {
		return AgentDispatchReservation{}, err
	}
	s.input.Usage.ToolAttempts += allowance.ToolAttempts
	s.reserved++
	return AgentDispatchReservation{RunID: s.claim.RunID, FirstEventNo: int64(s.reserved),
		AttemptCount: max(1, allowance.ToolAttempts), Deadline: s.claim.ExpiresAt}, nil
}

func (s *isolatedAgentStageStore) SettleDispatch(_ context.Context, _ AgentClaim, _ AgentDispatchReservation, report AgentDispatchSettlement) error {
	if len(report.Outcomes) != 1 || report.Outcomes[0] != AgentAttemptSucceeded {
		return errors.New("unexpected isolated settlement")
	}
	s.resolutions++
	return nil
}

func TestAgentStageRunnerUsesIsolatedAllowance(t *testing.T) {
	now := time.Date(2026, 12, 7, 4, 0, 0, 0, time.UTC)
	selection, oldSelection := int64(3), int64(2)
	profile := AgentExecutionProfile{Version: "pinned", Provider: "fake", Model: "fixture", PromptRevision: "prompt-1", ToolSchemaRevision: "tools-1"}
	for _, tc := range []struct {
		name           string
		started        int
		wantCalls      int
		wantState      string
		wantOutcome    string
		resultRevision *int64
	}{
		{"optional tool round exceeds allowance", 9, 0, "limited", "toolLimit", &selection},
		{"prior selection result stays outside the new result", 9, 0, "limited", "toolLimit", &oldSelection},
		{"last mandatory checks complete", 10, 2, "completed", "", &selection},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := &isolatedAgentStageStore{
				claim: AgentClaim{RunID: "run", Stage: "generation", StageRevision: 2, ProfileVersion: profile.Version,
					SelectionRevision: &selection, ExpiresAt: now.Add(time.Minute)},
				input: AgentStageInput{Usage: AgentUsage{ToolAttempts: tc.started}},
			}
			dispatched := 0
			var isolated int
			run := AgentStageRunner{
				Store: store, Now: func() time.Time { return now },
				IsolatedAttempts: func(event AgentRunEvidence, args json.RawMessage) {
					isolated++
					if event.EventNo != int64(isolated) || string(args) != `{"private":"fixture"}` {
						t.Errorf("isolated attempt = %+v, %s", event, args)
					}
				},
				ResolveProfile: func(_ context.Context, version string) (AgentExecutionProfile, error) {
					if version != profile.Version {
						t.Fatalf("requested profile %q, want %q", version, profile.Version)
					}
					return profile, nil
				},
				Execute: func(ctx context.Context, stage AgentStage) (AgentStageOutput, error) {
					if stage.Profile != profile {
						t.Fatalf("stage profile = %+v", stage.Profile)
					}
					call := func(ctx context.Context) ([]AgentAttemptReport, error) {
						if _, ok := ctx.Deadline(); !ok {
							t.Error("dispatch has no deadline")
						}
						dispatched++
						return []AgentAttemptReport{{Outcome: AgentAttemptSucceeded, OriginalArguments: json.RawMessage(`{"private":"fixture"}`)}}, nil
					}
					result := &AgentAvailableResult[AgentStageResult]{SelectionRevision: tc.resultRevision,
						Value: AgentStageResult{Validation: "unchecked", PlaceIDs: []string{"p001"}}}
					data := &AgentStageData{Result: result}
					if tc.started == 9 {
						err := stage.DispatchObserved(ctx, AgentDispatchRequest{Operation: AgentOptionalToolBatch, BatchSize: 2, Window: time.Second}, call)
						return AgentStageOutput{Data: data}, err
					}
					for _, operation := range []AgentOperation{AgentCostCheck, AgentValidationCheck} {
						if err := stage.DispatchObserved(ctx, AgentDispatchRequest{Operation: operation, Window: time.Second}, call); err != nil {
							return AgentStageOutput{}, err
						}
					}
					result.Value.Validation = "valid"
					return AgentStageOutput{Data: data, Progress: AgentProgress{State: "completed", Milestone: "finished"}}, nil
				},
			}
			found, err := run.RunOne(t.Context(), 1, time.Minute)
			if err != nil || !found || dispatched != tc.wantCalls || isolated != tc.wantCalls ||
				store.reserved != tc.wantCalls || store.resolutions != tc.wantCalls ||
				store.progress.State != tc.wantState || store.progress.Outcome != tc.wantOutcome {
				t.Fatalf("run = %t, %v, dispatched %d, store %+v", found, err, dispatched, store)
			}
			if (tc.resultRevision == &selection) != (store.result != nil && store.result.Result != nil) {
				t.Fatalf("selection-scoped result = %+v", store.result)
			}
			if tc.wantState == "completed" && (store.input.Usage.ToolAttempts != 12 || store.result.Result.Value.Validation != "valid") {
				t.Fatalf("last-check completion = %+v", store)
			}
		})
	}
}

func TestAgentStageRunnerKeepsCheckedResultOnLimit(t *testing.T) {
	now := time.Now()
	current, stale := int64(2), int64(1)
	checked := &AgentAvailableResult[AgentStageResult]{SelectionRevision: &current,
		Value: AgentStageResult{Validation: "valid", PlaceIDs: []string{"p001"}}}
	store := &isolatedAgentStageStore{
		claim: AgentClaim{Stage: "generation", StageRevision: 2, SelectionRevision: &current,
			ProfileVersion: "fixture", ExpiresAt: now.Add(time.Minute)},
		input: AgentStageInput{Checkpoint: AgentStageData{Result: checked}},
	}
	for _, revision := range []*int64{&current, &stale} {
		runner := AgentStageRunner{Store: store, Now: func() time.Time { return now },
			ResolveProfile: func(_ context.Context, version string) (AgentExecutionProfile, error) {
				return AgentExecutionProfile{Version: version, Provider: "fake", Model: "fake",
					PromptRevision: "p1", ToolSchemaRevision: "t1"}, nil
			},
			Execute: func(context.Context, AgentStage) (AgentStageOutput, error) {
				return AgentStageOutput{Data: &AgentStageData{Result: &AgentAvailableResult[AgentStageResult]{
					SelectionRevision: revision, Value: AgentStageResult{Validation: "unchecked", PlaceIDs: []string{"p002"}},
				}}}, AgentToolLimitReached
			},
		}
		if _, err := runner.RunOne(t.Context(), 1, time.Minute); err != nil {
			t.Fatal(err)
		}
		if store.result == nil || store.result.Result == nil || store.result.Result.Value.Validation != "valid" ||
			len(store.result.Result.Value.PlaceIDs) != 1 || store.result.Result.Value.PlaceIDs[0] != "p001" {
			t.Fatalf("limit replaced the checked result: %+v", store.result)
		}
	}
}

// FEAT-006-T03 review CMP-01: a version recorded under one bundle never names
// another, so a run cannot resume on changed prompts, schemas or model.
func TestPinnedProfileVersionNamesItsBundle(t *testing.T) {
	bundle := AgentExecutionProfile{Version: "bundle-1", Provider: "p", Model: "m", Endpoint: "e",
		PromptRevision: "r", ToolSchemaRevision: "s"}
	pinned := bundle.Pinned()
	if !strings.HasPrefix(pinned.Version, "bundle-1+") || len(pinned.Version) != len("bundle-1+")+16 {
		t.Fatalf("pinned version = %q, want the label and a digest", pinned.Version)
	}
	// The digest is stored with runs, so it must survive a restart.
	if again := bundle.Pinned(); again != pinned {
		t.Errorf("the same bundle is pinned as %q and %q", pinned.Version, again.Version)
	}
	rest := pinned
	rest.Version = bundle.Version
	if rest != bundle {
		t.Errorf("pinning changed the bundle: %+v", pinned)
	}
	for name, change := range map[string]func(*AgentExecutionProfile){
		"label":                func(p *AgentExecutionProfile) { p.Version = "bundle-2" },
		"provider":             func(p *AgentExecutionProfile) { p.Provider = "p2" },
		"model":                func(p *AgentExecutionProfile) { p.Model = "m2" },
		"endpoint":             func(p *AgentExecutionProfile) { p.Endpoint = "e2" },
		"prompt revision":      func(p *AgentExecutionProfile) { p.PromptRevision = "r2" },
		"tool schema revision": func(p *AgentExecutionProfile) { p.ToolSchemaRevision = "s2" },
		"moved field boundary": func(p *AgentExecutionProfile) { p.Model, p.Endpoint = "me", "" },
	} {
		other := bundle
		change(&other)
		if got := other.Pinned().Version; got == pinned.Version {
			t.Errorf("another %s is pinned under the same version %q", name, got)
		}
	}
	if got := (AgentExecutionProfile{Model: "m"}).Pinned().Version; got != "" {
		t.Errorf("a bundle without a label is pinned as %q", got)
	}
}

// FEAT-006-T06.5-AC-02: what a stage starts from is recorded before its work,
// and only for a run whose profile is available.
func TestAgentStageRunnerBeginsOnlyAResolvedStage(t *testing.T) {
	now := time.Date(2026, 12, 7, 4, 0, 0, 0, time.UTC)
	selection := int64(1)
	profile := AgentExecutionProfile{Version: "pinned", Provider: "fake", Model: "fixture", PromptRevision: "prompt-1", ToolSchemaRevision: "tools-1"}
	for name, resolved := range map[string]bool{"available profile": true, "unavailable profile": false} {
		t.Run(name, func(t *testing.T) {
			store := &isolatedAgentStageStore{claim: AgentClaim{RunID: "run", Stage: "generation", StageRevision: 2,
				ProfileVersion: profile.Version, SelectionRevision: &selection, ExpiresAt: now.Add(time.Minute)}}
			began := -1
			run := AgentStageRunner{Store: store, Now: func() time.Time { return now },
				ResolveProfile: func(context.Context, string) (AgentExecutionProfile, error) {
					if store.began != 0 {
						t.Error("the stage began before its profile resolved")
					}
					if !resolved {
						return AgentExecutionProfile{}, errors.New("no such profile")
					}
					return profile, nil
				},
				Execute: func(context.Context, AgentStage) (AgentStageOutput, error) {
					began = store.began
					return AgentStageOutput{Progress: AgentToolLimitReached.Progress()}, nil
				},
			}
			if _, err := run.RunOne(context.Background(), 1, time.Minute); err != nil {
				t.Fatal(err)
			}
			if resolved && (began != 1 || store.began != 1) {
				t.Errorf("began %d times before the work, %d in all", began, store.began)
			}
			if !resolved && store.began != 0 {
				t.Errorf("a stage without a profile began %d times", store.began)
			}
		})
	}
}
