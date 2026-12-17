package model

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

func TestCompactProposalPreservesTravelerScores(t *testing.T) {
	for _, count := range []int{1, 2, 5, 20} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			members := make([]string, count)
			scores := make([]float64, count)
			const reason = "The museum suits your interest in history."
			for i := range members {
				members[i] = fmt.Sprintf("m%d", i+1)
				scores[i] = float64(i % 11)
			}
			wire, err := json.Marshal(map[string]any{
				"candidates": []map[string]any{{"place": "p001", "scores": scores, "rationales": []string{reason}, "reasonIndexes": make([]int, count)}},
				"dayFrame":   []any{},
			})
			if err != nil {
				t.Fatal(err)
			}
			expanded := expandProposal(wire, members)
			if _, err := planning.CheckAgentStageOutput("proposal", expanded); err != nil {
				t.Fatal(err)
			}
			var result struct {
				Candidates []planning.AgentProposalCandidate
			}
			if err := json.Unmarshal(expanded, &result); err != nil {
				t.Fatal(err)
			}
			for i, got := range result.Candidates[0].Scores {
				if got.Member != members[i] || got.Score != scores[i] || got.Rationale != reason {
					t.Errorf("score %d did not survive expansion", i)
				}
			}
		})
	}
}

func TestCompactProposalRejectsIncompleteScores(t *testing.T) {
	for _, raw := range []string{
		`{"candidates":[{"place":"p001","scores":[null],"rationales":["Example."],"reasonIndexes":[0]}],"dayFrame":[]}`,
		`{"candidates":[{"place":"p001","scores":[0],"rationales":["Example."],"reasonIndexes":[1]}],"dayFrame":[]}`,
		`{"candidates":[{"place":"p001","scores":[0],"rationales":["Example."],"reasonIndexes":[0],"extra":true}],"dayFrame":[]}`,
	} {
		if got := expandProposal(json.RawMessage(raw), []string{"me"}); got != nil {
			t.Error("accepted an invalid compact proposal")
		}
	}
}
