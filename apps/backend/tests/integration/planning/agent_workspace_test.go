//go:build integration

package planningintegration

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

func TestAgentWorkspaceOpensAndReloadsWithoutRun(t *testing.T) {
	s := newConfiguredServer(t, serverConfig{
		published: true,
		now:       at(2026, time.December, 7, 10, 0),
		agentMode: true,
	})
	request := startBody(twoDays, budget+`,"mode":"agent"`)
	opened := s.post(t, linhID, "application/json", request)
	s.documented(t, "201", opened)
	path := opened.Header().Get("Location")
	for _, response := range [][]byte{opened.Body.Bytes(), s.send(t, http.MethodGet, path, linhID).Body.Bytes()} {
		var workspace map[string]json.RawMessage
		if err := json.Unmarshal(response, &workspace); err != nil {
			t.Fatal(err)
		}
		if string(workspace["mode"]) != `"agent"` || string(workspace["currentRunId"]) != "null" ||
			string(workspace["draftRunId"]) != "null" {
			t.Fatalf("Agent Mode workspace = %s", response)
		}
	}
	s.documentedAs(t, sessionItem, "get", "404", s.send(t, http.MethodGet, path, minhID))
	if got := s.count("agent_runs"); got != 0 {
		t.Fatalf("opening and reading a workspace admitted %d runs", got)
	}
}
