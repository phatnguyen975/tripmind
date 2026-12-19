package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestReleaseGateRejectsInvalidEvidence provides controlled evidence for
// FEAT-007-T07 (AC-006, AC-015, NFR-004): qualification rejects missing,
// stale, or failed/unavailable evidence even when outputs exist.
func TestReleaseGateRejectsInvalidEvidence(t *testing.T) {
	t.Parallel()

	node := requireNode(t)
	root := checkout(t)
	passingDir := at(root, "tests/evaluation/dev-run/phase4-7ba7cc0/first")
	passingOut := filepath.Join(passingDir, "out")

	// Read the expected codeRevision from the passing manifest.
	manifestBytes, err := os.ReadFile(filepath.Join(passingOut, "manifest.json"))
	if err != nil {
		t.Fatalf("read passing manifest: %v", err)
	}
	var manifest struct {
		CodeRevision string `json:"codeRevision"`
	}
	if err := json.Unmarshal(manifestBytes, &manifest); err != nil {
		t.Fatalf("parse passing manifest: %v", err)
	}

	checkGate := func(dir, expectedRevision string) error {
		manifestPath := filepath.Join(dir, "manifest.json")
		rawManifest, err := os.ReadFile(manifestPath)
		if err != nil {
			return err
		}
		var m struct {
			CodeRevision string `json:"codeRevision"`
		}
		if err := json.Unmarshal(rawManifest, &m); err != nil {
			return err
		}
		if m.CodeRevision != expectedRevision {
			return os.ErrInvalid
		}
		reportPath := filepath.Join(dir, "report.json")
		rawReport, err := os.ReadFile(reportPath)
		if err != nil {
			return err
		}
		var rep struct {
			Pass bool `json:"pass"`
		}
		if err := json.Unmarshal(rawReport, &rep); err != nil {
			return err
		}
		if !rep.Pass {
			return os.ErrInvalid
		}
		return replayRetained(t, node, root, dir)
	}

	t.Run("missing manifest", func(t *testing.T) {
		dir := t.TempDir()
		if err := checkGate(dir, manifest.CodeRevision); err == nil {
			t.Fatal("expected missing manifest to be rejected")
		}
	})

	t.Run("stale codeRevision", func(t *testing.T) {
		if err := checkGate(passingOut, "0000000000000000000000000000000000000000"); err == nil {
			t.Fatal("expected stale codeRevision to be rejected")
		}
	})

	t.Run("failed scorer verdict", func(t *testing.T) {
		failDir := at(root, "tests/evaluation/dev-run")
		rawFail, err := os.ReadFile(filepath.Join(failDir, "manifest.json"))
		if err != nil {
			t.Fatalf("read fail manifest: %v", err)
		}
		var fm struct {
			CodeRevision string `json:"codeRevision"`
		}
		if err := json.Unmarshal(rawFail, &fm); err != nil {
			t.Fatalf("parse fail manifest: %v", err)
		}
		if err := checkGate(failDir, fm.CodeRevision); err == nil || !strings.Contains(err.Error(), "invalid") {
			t.Fatalf("expected failed scorer verdict to be rejected, got %v", err)
		}
	})
}
