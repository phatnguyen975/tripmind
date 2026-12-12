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
	reloaded := s.send(t, http.MethodGet, path, linhID)
	s.documentedAs(t, sessionItem, "get", "200", reloaded)
	for _, response := range [][]byte{opened.Body.Bytes(), reloaded.Body.Bytes()} {
		var workspace map[string]json.RawMessage
		if err := json.Unmarshal(response, &workspace); err != nil {
			t.Fatal(err)
		}
		if string(workspace["mode"]) != `"agent"` || string(workspace["currentRunId"]) != "null" ||
			string(workspace["draftRunId"]) != "null" {
			t.Fatalf("Agent Mode workspace = %s", response)
		}
	}
	inputs := decode(t, reloaded)["inputs"].(map[string]any)
	participants := inputs["participants"].([]any)
	if inputs["individualBudgetVnd"] != float64(1_000_000) || len(participants) != 1 ||
		participants[0].(map[string]any)["participantId"] != linhID {
		t.Fatalf("individual workspace defaults = %#v", inputs)
	}
	page := s.send(t, http.MethodGet, "/planning-sessions", linhID)
	s.documentedAs(t, listItem, "get", "200", page)
	items := decode(t, page)["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["mode"] != "agent" {
		t.Fatalf("Agent Mode workspace missing from list: %s", page.Body.String())
	}
	s.documentedAs(t, sessionItem, "get", "404", s.send(t, http.MethodGet, path, minhID))
	s.documentedAs(t, sessionItem, "get", "401", s.send(t, http.MethodGet, path, ""))
	s.documentedAs(t, sessionItem, "get", "403", s.send(t, http.MethodGet, path, suspendedID))
	if got := s.count("agent_runs"); got != 0 {
		t.Fatalf("opening and reading a workspace admitted %d runs", got)
	}
}

func TestAgentWorkspaceUsesGroupDefaults(t *testing.T) {
	s := newConfiguredServer(t, serverConfig{
		published: true,
		now:       at(2026, time.December, 7, 10, 0),
		agentMode: true,
	})
	response := s.post(t, minhID, "application/json", groupStartBody(groupID, `,"mode":"agent"`))
	s.documented(t, "201", response)
	workspace := decode(t, response)
	inputs := workspace["inputs"].(map[string]any)
	participants := inputs["participants"].([]any)
	budget := workspace["evaluation"].(map[string]any)["budget"].(map[string]any)
	if workspace["mode"] != "agent" || len(participants) != 2 || inputs["individualBudgetVnd"] != nil ||
		budget["kind"] != "group" || budget["amountVnd"] != float64(3_000_000) {
		t.Fatalf("unexpected group defaults: %s", response.Body.String())
	}
	s.documentedAs(t, sessionItem, "get", "404",
		s.send(t, http.MethodGet, response.Header().Get("Location"), linhID))
}

func TestAgentWorkspaceDisabledPreservesManualMode(t *testing.T) {
	s := newStartServer(t)
	for _, mode := range []string{`"agent"`, `"other"`, `""`, `null`} {
		response := s.post(t, linhID, "application/json", startBody(twoDays, budget+`,"mode":`+mode))
		s.documented(t, "422", response)
	}
	if got := s.count("planning_sessions"); got != 0 {
		t.Fatalf("rejected requests created %d sessions", got)
	}
	s.insert(sessionRow{id: readOne, updated: "2026-12-07T03:00:00Z"})
	s.exec(`UPDATE planning_sessions SET mode = 'agent' WHERE id = $1`, readOne)
	s.documentedAs(t, sessionItem, "get", "404", s.send(t, http.MethodGet, "/planning-sessions/"+readOne, linhID))
	for _, extra := range []string{"", `,"mode":"manual"`} {
		response := s.post(t, linhID, "application/json", startBody(twoDays, budget+extra))
		s.documented(t, "201", response)
		body := decode(t, response)
		if _, ok := body["currentRunId"]; ok || body["mode"] != "manual" {
			t.Fatalf("Manual Mode response changed: %s", response.Body.String())
		}
	}
	page := s.send(t, http.MethodGet, "/planning-sessions", linhID)
	s.documentedAs(t, listItem, "get", "200", page)
	if got := len(decode(t, page)["items"].([]any)); got != 2 {
		t.Fatalf("expected only the two Manual Mode workspaces: %s", page.Body.String())
	}
}
