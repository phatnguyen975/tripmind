package main

import (
	"os/exec"
	"strings"
	"testing"
)

func TestEvaluationCLIHelp(t *testing.T) {
	command := exec.Command("go", "run", ".", "-help")
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("evaluation CLI help failed: %v", err)
	}
	if !strings.Contains(string(output), "Usage of") {
		t.Fatal("evaluation CLI help did not print usage")
	}
}
