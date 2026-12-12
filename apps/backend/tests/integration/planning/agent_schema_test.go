//go:build integration

package planningintegration

import "testing"

const preAgentVersion = 12

func requireAgentTables(t *testing.T, s *store) {
	t.Helper()
	for _, name := range []string{"agent_runs", "agent_candidate_selections", "agent_run_events"} {
		if !s.tableExists(name) {
			t.Errorf("Agent Mode table %s is missing", name)
		}
	}
}

func TestAgentSchemaFresh(t *testing.T) {
	requireAgentTables(t, newStore(t))
}

func TestAgentSchemaPopulatedUpgrade(t *testing.T) {
	s := newStoreAt(t, preAgentVersion)
	s.seedGroup(3_000_000)
	s.publishRelease(release1())
	s.publishCalendars()
	s.fullGraph()

	before := make(map[string]int, len(planningTables))
	for _, name := range planningTables {
		before[name] = s.count(name)
		if before[name] == 0 {
			t.Fatalf("upgrade fixture is missing rows in %s", name)
		}
	}
	if _, err := s.migrations.Up(s.ctx); err != nil {
		t.Fatal(err)
	}
	requireAgentTables(t, s)
	for _, name := range planningTables {
		if got := s.count(name); got != before[name] {
			t.Errorf("%s count after upgrade = %d, want %d", name, got, before[name])
		}
	}
}
