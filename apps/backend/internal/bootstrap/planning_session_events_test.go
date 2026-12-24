package bootstrap

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/adapters/telemetry"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

func TestPlanningSessionEventsLogOneLinePerEvent(t *testing.T) {
	const session = "0c3f2f5e-6a0e-4f0e-9b57-0a1b2c3d4e5f"
	stdout := &syncBuffer{}
	tel, memory := telemetry.NewInMemory(stdout, "dev")

	planningSessionEvents(tel.Logger)(t.Context(), planning.SessionEvent{
		SessionID: session, Mode: planning.AgentMode, Kind: "save_rejected", At: telemetryNow,
		InputRevision: 1, DraftRevision: 4, Reason: "schedule-invalid", Codes: []string{"travelGap", "visitClosed"},
	})

	var line map[string]any
	if err := json.Unmarshal([]byte(stdout.String()), &line); err != nil {
		t.Fatalf("log line %q: %v", stdout.String(), err)
	}
	if at, err := time.Parse(time.RFC3339Nano, line["time"].(string)); err != nil || !at.Equal(telemetryNow) {
		t.Errorf("time = %v, want the time of the event", line["time"])
	}
	delete(line, "time")
	want := map[string]any{
		"level": "INFO", "msg": "Planning session event", "service": telemetry.ServiceName,
		"session_id": session, "mode": "agent", "kind": "save_rejected",
		"input_revision": 1.0, "draft_revision": 4.0, "reason": "schedule-invalid", "violation_codes": "travelGap,visitClosed",
	}
	if !reflect.DeepEqual(line, want) {
		t.Errorf("log line = %v, want %v", line, want)
	}
	if logs := memory.Logs(); len(logs) != 1 || !logs[0].Timestamp().Equal(telemetryNow) {
		t.Errorf("exported logs = %v, want one at the time of the event", logs)
	}
	if spans := memory.Spans(); len(spans) != 0 {
		t.Errorf("spans = %d, want none", len(spans))
	}
}

func TestPlanningRunLogCountsBlockedViolations(t *testing.T) {
	stdout := &syncBuffer{}
	tel, _ := telemetry.NewInMemory(stdout, "dev")
	emit := planningRunEvidence(tel.Logger, nil, nil)
	emit(t.Context(), planning.AgentRunEvidence{
		RunID: telemetryRunID, Kind: "dispatch", Operation: "validation", Outcome: "succeeded", At: telemetryNow,
		Attempt: planning.AgentAttemptEvidence{Tool: "validate_plan", Origin: "backend", Violations: []planning.AgentEvidenceViolation{
			{Code: "travelGap"}, {Code: "openingHours"},
		}},
	})

	var line map[string]any
	if err := json.Unmarshal([]byte(stdout.String()), &line); err != nil {
		t.Fatalf("log line %q: %v", stdout.String(), err)
	}
	if line["violations"] != 2.0 || line["run_id"] != telemetryRunID {
		t.Errorf("log line = %v, want 2 violations of the run", line)
	}
}
