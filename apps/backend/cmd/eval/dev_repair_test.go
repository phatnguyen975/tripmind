package main

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/evaluation"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

func TestRetainedDevDraftsSupplyBudgetAndTravelRepairEvidence(t *testing.T) {
	const repo = "../../../../"
	batch, err := evaluation.LoadBatch(evaluation.Inputs{
		DataDir:       repo + "tests/evaluation/dev-data",
		RequestsFile:  repo + "tests/evaluation/travel-eval/dev-set/requests.jsonl",
		CalendarFiles: []string{repo + "data/vn-public-holidays/2026/holidays-VN-2026-r1.json"},
	})
	if err != nil {
		t.Fatal(err)
	}
	log, err := os.Open(repo + "tests/evaluation/dev-run/tool-log.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := log.Close(); err != nil {
			t.Errorf("close retained tool log: %v", err)
		}
	}()
	drafts := map[string][]json.RawMessage{}
	scan := bufio.NewScanner(log)
	for scan.Scan() {
		var row struct {
			RequestID, Tool string
			Args            json.RawMessage
		}
		if err := json.Unmarshal(scan.Bytes(), &row); err != nil {
			t.Fatal(err)
		}
		if row.Tool == "validate_plan" {
			drafts[row.RequestID] = append(drafts[row.RequestID], row.Args)
		}
	}
	if err := scan.Err(); err != nil {
		t.Fatal(err)
	}
	for _, request := range batch.Requests {
		if request.ID != "d05" && request.ID != "d12" {
			continue
		}
		t.Run(request.ID, func(t *testing.T) {
			answers := slices.Clone(drafts[request.ID])
			wantCodes := []string{"travelGap", "individualBudgetExceeded"}
			wantBudget := int64(600000)
			if request.ID == "d12" {
				if len(answers) != 1 {
					t.Fatal("expected one retained draft")
				}
				answers = append(answers, json.RawMessage(strings.Replace(string(answers[0]), `"start":"07:30"`, `"start":"07:43"`, 1)))
				wantCodes = []string{"travelGap"}
				wantBudget = 100000
			}
			if len(answers) != 2 {
				t.Fatal("expected an original draft and a repair")
			}
			var required struct{ Stops []struct{ Place string } }
			if err := json.Unmarshal(answers[0], &required); err != nil {
				t.Fatal(err)
			}
			gen := 0
			model := modelFunc(func(_ context.Context, input planning.AgentModelRequest) (planning.AgentModelTurn, error) {
				if input.Stage == "proposal" {
					if len(input.Rounds) != 2 || len(input.Rounds[0].Replies) != 2 {
						t.Fatalf("proposal evidence rounds = %+v", input.Rounds)
					}
					var search struct{ Candidates []struct{ Place string } }
					if err := json.Unmarshal(input.Rounds[0].Replies[1].Content, &search); err != nil {
						t.Fatal(err)
					}
					var ids []string
					for _, stop := range append(required.Stops, search.Candidates...) {
						if !slices.Contains(ids, stop.Place) && len(ids) < 8 {
							ids = append(ids, stop.Place)
						}
					}
					var candidates []planning.AgentProposalCandidate
					for _, id := range ids {
						candidates = append(candidates, planning.AgentProposalCandidate{Place: id, Scores: []planning.AgentProposalScore{
							{Member: "me", Score: 8, Rationale: "A pleasant place to visit."},
						}})
					}
					return planning.AgentModelTurn{Output: json.RawMessage(asJSON(t, map[string]any{
						"candidates": candidates, "dayFrame": []planning.AgentDayFrameEntry{
							{Date: request.Dates[0].String(), Period: "morning", PlaceIDs: ids},
						},
					}))}, nil
				}
				if gen == 1 {
					var prompt struct {
						StartingPlace string
						BudgetVnd     int64
						Repair        struct {
							Draft      json.RawMessage
							Violations []struct{ Code string }
						}
					}
					if err := json.Unmarshal([]byte(input.Input), &prompt); err != nil {
						t.Fatal(err)
					}
					var codes []string
					for _, violation := range prompt.Repair.Violations {
						codes = append(codes, violation.Code)
					}
					if !slices.Equal(codes, wantCodes) || prompt.BudgetVnd != wantBudget ||
						prompt.StartingPlace != string(request.StartingPoint) || len(prompt.Repair.Draft) == 0 {
						t.Fatalf("repair codes = %v, budget = %d, origin = %s", codes, prompt.BudgetVnd, prompt.StartingPlace)
					}
				}
				if gen >= len(answers) {
					t.Fatal("unexpected additional repair")
				}
				answer := answers[gen]
				gen++
				return planning.AgentModelTurn{Output: answer}, nil
			})
			single := batch
			single.Requests = []evaluation.Request{request}
			planner := evaluation.Planner{Model: model, Profile: planning.AgentExecutionProfile{
				Version: "evaluation-test", Provider: "fake", Model: "fake", PromptRevision: planning.AgentPromptRevision, ToolSchemaRevision: "1",
			}}
			runs, err := planner.Run(t.Context(), single)
			if err != nil || len(runs) != 1 || runs[0].State != "completed" ||
				runs[0].Plan == nil || runs[0].Usage.RepairRounds != 1 || gen != 2 {
				t.Fatalf("run did not complete after one repair: %+v, %v", runs, err)
			}
			dir := t.TempDir()
			requestPath := filepath.Join(dir, "request.jsonl")
			planPath := filepath.Join(dir, "plans.jsonl")
			toolPath := filepath.Join(dir, "tool-log.jsonl")
			source, err := os.ReadFile(repo + "tests/evaluation/travel-eval/dev-set/requests.jsonl")
			if err != nil {
				t.Fatal(err)
			}
			row := strings.Split(string(source), "\n")[request.Line-1]
			if err := os.WriteFile(requestPath, []byte(row+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(planPath, []byte(asJSON(t, runs[0].Plan)+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			tools, err := os.Create(toolPath)
			if err != nil {
				t.Fatal(err)
			}
			writeErr := evaluation.WriteToolLog(tools, runs)
			if closeErr := tools.Close(); writeErr != nil || closeErr != nil {
				t.Fatalf("write tool log: %v, %v", writeErr, closeErr)
			}
			check := exec.CommandContext(t.Context(), requireNode(t), publishedScorer(t),
				"--data", repo+"tests/evaluation/dev-data", "--requests", requestPath,
				"--plans", planPath, "--tools", toolPath)
			if output, err := check.CombinedOutput(); err != nil {
				t.Fatalf("score repaired draft: %v\n%s", err, output)
			}
		})
	}
}
