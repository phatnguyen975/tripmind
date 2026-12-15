package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// devData is the committed folder of the published development inputs.
const devData = "../../../../tests/evaluation/dev-data"

// FEAT-007-T03.1.AC1: the committed inputs are the published bytes. The dataset
// files come from DuyITLOR/ai-travel-planner at 50d277c, and the weather from
// travel-eval/dev-set.
func TestDevelopmentInputsHoldThePublishedBytes(t *testing.T) {
	for name, want := range map[string]string{
		"places.json":             "c74c2d8543827468af44302c95888900240e30e171746a4960c4184cdcd0434b",
		"menu_items.json":         "a230b0e51f1d59d7be6ec67123cc74960dff837198d6bcb8d4050b6937eb2e95",
		"travel_time_matrix.json": "98d14d6369938a35e51482ca44207a649cb75052dfa5ca80a9ed8d59e751f535",
		"weather.json":            "cc53fbc7231e155473d54e9ebecdb3c8b510e378043b3aa8d8774d365ea559b9",
	} {
		content, err := os.ReadFile(filepath.Join(devData, name))
		if err != nil {
			t.Errorf("%s: want sha256 %s: %v", name, want, err)
			continue
		}
		if got := fmt.Sprintf("%x", sha256.Sum256(content)); got != want {
			t.Errorf("%s: sha256 = %s, want %s", name, got, want)
		}
	}
}

// FEAT-007-T03.1.AC2: the unchanged scorer accepts the folder as --data.
func TestUnchangedScorerAcceptsTheDevelopmentInputs(t *testing.T) {
	command := exec.CommandContext(t.Context(), requireNode(t), publishedScorer(t), "--data", devData, "--check-data")
	if output, err := command.CombinedOutput(); err != nil {
		t.Errorf("--check-data: %v\n%s", err, output)
	}
}
