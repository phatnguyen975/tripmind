package planning

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"
)

// keptProposal is the complete proposal of tenPlaces in its stored layout.
func keptProposal(t *testing.T) *AgentStoredProposal {
	t.Helper()
	checked := checkProposal(t, tenPlaces(), proposalEvidence())
	return &AgentStoredProposal{Version: 1, Kind: checked.Kind, Candidates: checked.Candidates, DayFrame: checked.DayFrame}
}

func TestCheckedProposalStageOutput(t *testing.T) {
	short := tenPlaces()
	short.Candidates, short.DayFrame = short.Candidates[:7], short.DayFrame[:2]
	defect := tenPlaces()
	defect.Candidates[0].Scores[0].Score = 11
	raw, err := json.Marshal(defect)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name       string
		checked    AgentCheckedProposal
		progress   AgentProgress
		kind       AgentProposalKind
		candidates int
		reasons    []AgentProposalReason
	}{
		{"complete waits for confirmation", checkProposal(t, tenPlaces(), proposalEvidence()),
			AgentProgress{Milestone: "findingCandidates", State: "awaiting_confirmation"}, AgentProposalComplete, 10, nil},
		{"shortfall fails the run", checkProposal(t, short, proposalEvidence()),
			AgentProgress{Milestone: "finished", State: "failed", Outcome: "candidateShortfall"}, AgentProposalPartial, 7,
			[]AgentProposalReason{AgentProposalInsufficientCandidates}},
		{"scoring defect fails the run", checkRawProposal(t, raw, proposalEvidence()),
			AgentProgress{Milestone: "finished", State: "failed", Outcome: "invalidModelOutput"}, AgentProposalInvalid, 10,
			[]AgentProposalReason{AgentProposalScoreRange}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			output := tc.checked.StageOutput()
			if output.Progress != tc.progress {
				t.Fatalf("progress = %+v, want %+v", output.Progress, tc.progress)
			}
			if err := output.Progress.ValidateFor("proposal"); err != nil {
				t.Fatalf("progress is not durable: %v", err)
			}
			if output.Data == nil || output.Data.Proposal == nil {
				t.Fatalf("data = %+v, want the checked proposal", output.Data)
			}
			kept := output.Data.Proposal
			if kept.Version != 1 || kept.Kind != tc.kind || len(kept.Candidates) != tc.candidates ||
				!slices.Equal(kept.Reasons, tc.reasons) || !reflect.DeepEqual(kept.DayFrame, tc.checked.DayFrame) {
				t.Errorf("kept proposal = %+v", kept)
			}
			if err := output.Data.Validate(); err != nil {
				t.Errorf("kept proposal cannot be stored: %v", err)
			}
		})
	}
}

func TestAgentShortfallFailsOnlyTheProposalStage(t *testing.T) {
	shortfall := AgentProgress{Milestone: "finished", State: "failed", Outcome: "candidateShortfall"}
	if err := shortfall.ValidateFor("proposal"); err != nil {
		t.Errorf("proposal shortfall: %v", err)
	}
	for _, stage := range []string{"generation", "repair"} {
		if err := shortfall.ValidateFor(stage); err == nil {
			t.Errorf("%s accepted a candidate shortfall failure", stage)
		}
	}
}

func TestAgentStageDataKeepsTheProposalForTheProposalStageOnly(t *testing.T) {
	data := AgentStageData{Proposal: keptProposal(t)}
	data.Proposal.Reasons = []AgentProposalReason{AgentProposalMissingScore}

	scoped := data.ForSelection(nil)
	if scoped.Proposal == nil || !reflect.DeepEqual(scoped.Proposal, data.Proposal) {
		t.Fatalf("proposal stage lost its proposal: %+v", scoped.Proposal)
	}
	scoped.Proposal.Candidates[0].Scores[0].Score = 0
	scoped.Proposal.DayFrame[0].PlaceIDs[0] = "changed"
	scoped.Proposal.Reasons[0] = AgentProposalDuplicatePlace
	if data.Proposal.Candidates[0].Scores[0].Score == 0 || data.Proposal.DayFrame[0].PlaceIDs[0] == "changed" ||
		data.Proposal.Reasons[0] != AgentProposalMissingScore {
		t.Errorf("a scoped copy changed the original: %+v", data.Proposal)
	}

	revision := int64(1)
	if got := data.ForSelection(&revision).Proposal; got != nil {
		t.Errorf("a selection revision carries the checkpoint proposal: %+v", got)
	}
}

func TestAgentStageDataRejectsAnUnusableProposal(t *testing.T) {
	if err := (AgentStageData{Proposal: keptProposal(t)}).Validate(); err != nil {
		t.Fatalf("a complete proposal is unusable: %v", err)
	}
	for name, break_ := range map[string]func(*AgentStoredProposal){
		"unknown version":           func(p *AgentStoredProposal) { p.Version = 2 },
		"unknown kind":              func(p *AgentStoredProposal) { p.Kind = "confirmed" },
		"bad candidate place":       func(p *AgentStoredProposal) { p.Candidates[0].Place = "not a place" },
		"bad day frame place":       func(p *AgentStoredProposal) { p.DayFrame[0].PlaceIDs[0] = "not a place" },
		"complete with a reason":    func(p *AgentStoredProposal) { p.Reasons = []AgentProposalReason{AgentProposalMissingScore} },
		"complete with seven":       func(p *AgentStoredProposal) { p.Candidates = p.Candidates[:7] },
		"complete without a frame":  func(p *AgentStoredProposal) { p.DayFrame = nil },
		"complete without a scorer": func(p *AgentStoredProposal) { p.Candidates[0].Scores = nil },
	} {
		t.Run(name, func(t *testing.T) {
			proposal := keptProposal(t)
			break_(proposal)
			if err := (AgentStageData{Proposal: proposal}).Validate(); !errors.Is(err, ErrAgentCheckpointInvalid) {
				t.Errorf("Validate() = %v, want %v", err, ErrAgentCheckpointInvalid)
			}
		})
	}
}

func TestAgentCheckpointResumesOnlyAReadableProposal(t *testing.T) {
	claim := AgentClaim{Stage: "proposal", StageRevision: 1}
	checkpoint := AgentStageCheckpoint{Version: 1, Stage: "proposal", StageRevision: 1,
		Data: AgentStageData{Proposal: keptProposal(t)}}
	resumed, err := checkpoint.Resume(claim)
	if err != nil || !reflect.DeepEqual(resumed.Proposal, checkpoint.Data.Proposal) {
		t.Fatalf("resumed proposal = %+v, %v", resumed.Proposal, err)
	}
	checkpoint.Data.Proposal.Version = 2
	if _, err := checkpoint.Resume(claim); !errors.Is(err, ErrAgentCheckpointInvalid) {
		t.Errorf("another proposal version resumed: %v", err)
	}
	placeholder := AgentStageCheckpoint{Version: 1, Data: AgentStageData{Proposal: keptProposal(t)}}
	if _, err := placeholder.Resume(claim); !errors.Is(err, ErrAgentCheckpointInvalid) {
		t.Errorf("an empty placeholder carried a proposal: %v", err)
	}
}

func TestDecodeAgentSelectionProposal(t *testing.T) {
	kept := keptProposal(t)
	raw, err := json.Marshal(kept)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := DecodeAgentSelectionProposal(raw)
	if err != nil || !reflect.DeepEqual(decoded, *kept) {
		t.Fatalf("decoded = %+v, %v", decoded, err)
	}

	with := func(change func(map[string]any)) []byte {
		var document map[string]any
		if err := json.Unmarshal(raw, &document); err != nil {
			t.Fatal(err)
		}
		change(document)
		changed, err := json.Marshal(document)
		if err != nil {
			t.Fatal(err)
		}
		return changed
	}
	for name, unreadable := range map[string][]byte{
		"empty object":    []byte(`{}`),
		"not JSON":        []byte(`{`),
		"trailing data":   append(slices.Clone(raw), []byte(`{}`)...),
		"another version": with(func(d map[string]any) { d["v"] = 2 }),
		"unknown field":   with(func(d map[string]any) { d["confirmed"] = true }),
		"partial": with(func(d map[string]any) {
			d["kind"], d["reasons"] = "partial", []string{"insufficientCandidates"}
		}),
	} {
		if _, err := DecodeAgentSelectionProposal(unreadable); !errors.Is(err, ErrAgentCheckpointInvalid) {
			t.Errorf("%s: decode = %v, want %v", name, err, ErrAgentCheckpointInvalid)
		}
	}
}

func TestAgentStageRunnerAwaitsOnlyACompleteProposal(t *testing.T) {
	now := time.Date(2026, 12, 7, 4, 0, 0, 0, time.UTC)
	partial := keptProposal(t)
	partial.Kind, partial.Candidates = AgentProposalPartial, partial.Candidates[:7]
	partial.Reasons = []AgentProposalReason{AgentProposalInsufficientCandidates}
	for _, tc := range []struct {
		name string
		data *AgentStageData
		want bool
	}{
		{"no data", nil, false},
		{"no proposal", &AgentStageData{}, false},
		{"partial proposal", &AgentStageData{Proposal: partial}, false},
		{"complete proposal", &AgentStageData{Proposal: keptProposal(t)}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := &isolatedAgentStageStore{claim: AgentClaim{Stage: "proposal", StageRevision: 1,
				ProfileVersion: "fixture", ExpiresAt: now.Add(time.Minute)}}
			runner := AgentStageRunner{Store: store, Now: func() time.Time { return now },
				ResolveProfile: func(_ context.Context, version string) (AgentExecutionProfile, error) {
					return AgentExecutionProfile{Version: version, Provider: "fake", Model: "fake",
						PromptRevision: "p1", ToolSchemaRevision: "t1"}, nil
				},
				Execute: func(context.Context, AgentStage) (AgentStageOutput, error) {
					return AgentStageOutput{Data: tc.data,
						Progress: AgentProgress{Milestone: "findingCandidates", State: "awaiting_confirmation"}}, nil
				},
			}
			_, err := runner.RunOne(t.Context(), 1, time.Minute)
			committed := store.progress.State == "awaiting_confirmation"
			if (err == nil) != tc.want || committed != tc.want {
				t.Errorf("run = %v, committed %t, want committed %t", err, committed, tc.want)
			}
		})
	}
}
