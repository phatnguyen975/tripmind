package bootstrap

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/adapters/telemetry"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
	"go.opentelemetry.io/otel/attribute"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

const telemetryRunID = "8f1c2a4b-1122-439d-9e0f-102030405060"

var (
	telemetryNow     = time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
	telemetryProfile = planning.AgentExecutionProfile{Version: "bundle-1", Provider: "fake", Model: "fixture-model",
		PromptRevision: "prompt-1", ToolSchemaRevision: "tools-1"}
	errClaimLost = errors.New("the claim ended before the stage did")
)

// scriptedRunStore holds one run across claims with fixed timings.
type scriptedRunStore struct {
	claim     planning.AgentClaim
	input     planning.AgentStageInput
	committed planning.AgentUsage
	events    int64
}

func (s *scriptedRunStore) Claim(context.Context, int, time.Duration) (planning.AgentClaim, bool, error) {
	return s.claim, true, nil
}
func (s *scriptedRunStore) BeginAgentStage(context.Context, planning.AgentClaim) error { return nil }
func (s *scriptedRunStore) LoadAgentStage(context.Context, planning.AgentClaim) (planning.AgentStageInput, error) {
	return s.input, nil
}
func (s *scriptedRunStore) CommitAgentStage(context.Context, planning.AgentClaim, *planning.AgentStageData, planning.AgentProgress) (planning.AgentUsage, error) {
	return s.committed, nil
}
func (s *scriptedRunStore) ReserveDispatch(_ context.Context, _ planning.AgentClaim, request planning.AgentDispatchRequest) (planning.AgentDispatchReservation, error) {
	first := s.events + 1
	s.events += int64(max(1, request.BatchSize))
	return planning.AgentDispatchReservation{RunID: s.claim.RunID, FirstEventNo: first, AttemptCount: max(1, request.BatchSize),
		Deadline: telemetryNow.Add(time.Hour)}, nil
}
func (s *scriptedRunStore) SettleDispatch(context.Context, planning.AgentClaim, planning.AgentDispatchReservation, planning.AgentDispatchSettlement) error {
	return nil
}

type scriptedAttempt struct {
	operation planning.AgentOperation
	outcome   planning.AgentAttemptOutcome
	evidence  planning.AgentAttemptEvidence
}

func int64Ref(v int64) *int64 { return &v }
func boolRef(v bool) *bool    { return &v }

// runScriptedClaim runs one claim in a process of its own.
func runScriptedClaim(t *testing.T, store *scriptedRunStore, attempts []scriptedAttempt, end error) (*telemetry.Memory, string) {
	t.Helper()
	stdout := &syncBuffer{}
	tel, memory := telemetry.NewInMemory(stdout, "dev")
	runner := planning.AgentStageRunner{
		Store: store, Now: func() time.Time { return telemetryNow },
		ResolveProfile: func(context.Context, string) (planning.AgentExecutionProfile, error) { return telemetryProfile, nil },
		Evidence:       planningRunEvidence(tel.Logger, tel.TracerProvider.Tracer("tripmind/planning"), nil),
		Execute: func(ctx context.Context, stage planning.AgentStage) (planning.AgentStageOutput, error) {
			for _, attempt := range attempts {
				request := planning.AgentDispatchRequest{Operation: attempt.operation, Window: time.Second}
				if attempt.operation == planning.AgentOptionalToolBatch {
					request.BatchSize = 1
				}
				if err := stage.DispatchObserved(ctx, request, func(context.Context) ([]planning.AgentAttemptReport, error) {
					return []planning.AgentAttemptReport{{Outcome: attempt.outcome, Evidence: attempt.evidence}}, nil
				}); err != nil {
					return planning.AgentStageOutput{}, err
				}
			}
			return planning.AgentStageOutput{Progress: planning.AgentRepairLimitReached.Progress()}, end
		},
	}
	if _, err := runner.RunOne(t.Context(), 1, time.Minute); err != nil && !errors.Is(err, errClaimLost) {
		t.Fatalf("run the claim: %v", err)
	}
	return memory, stdout.String()
}

// scriptedRun is one run with a repair round, two claims and a restart in
// between: each claim runs in its own process.
func scriptedRun(t *testing.T) ([]*telemetry.Memory, []string) {
	t.Helper()
	store := &scriptedRunStore{
		claim: planning.AgentClaim{RunID: telemetryRunID, Stage: "generation", StageRevision: 3, ProfileVersion: telemetryProfile.Version,
			QueueWait: 4 * time.Second, ExpiresAt: telemetryNow.Add(time.Hour)},
		input:     planning.AgentStageInput{ConfirmationWait: 95 * time.Second},
		committed: planning.AgentUsage{Processing: 41500 * time.Millisecond},
	}
	first, firstOut := runScriptedClaim(t, store, []scriptedAttempt{
		{planning.AgentModelAttempt, planning.AgentAttemptSucceeded, planning.AgentAttemptEvidence{
			InputTokens: int64Ref(900), OutputTokens: int64Ref(120), CacheReadTokens: int64Ref(300), CostMicros: int64Ref(410)}},
		{planning.AgentOptionalToolBatch, planning.AgentAttemptSucceeded, planning.AgentAttemptEvidence{
			Tool: "search_places", Origin: "model", ArgumentsValid: boolRef(true)}},
		{planning.AgentValidationCheck, planning.AgentAttemptRejected, planning.AgentAttemptEvidence{
			Tool: "validate_plan", Origin: "backend", ArgumentsValid: boolRef(false)}},
	}, errClaimLost)
	store.claim.StageRevision, store.claim.QueueWait = 4, 2*time.Second
	second, secondOut := runScriptedClaim(t, store, []scriptedAttempt{
		{planning.AgentRepairRound, planning.AgentAttemptSucceeded, planning.AgentAttemptEvidence{}},
		{planning.AgentModelAttempt, planning.AgentAttemptSucceeded, planning.AgentAttemptEvidence{
			InputTokens: int64Ref(1100), OutputTokens: int64Ref(80)}},
		{planning.AgentValidationCheck, planning.AgentAttemptSucceeded, planning.AgentAttemptEvidence{
			Tool: "validate_plan", Origin: "backend", ArgumentsValid: boolRef(true)}},
		{planning.AgentCostCheck, planning.AgentAttemptSucceeded, planning.AgentAttemptEvidence{
			Tool: "compute_cost", Origin: "backend", ArgumentsValid: boolRef(true)}},
	}, nil)
	return []*telemetry.Memory{first, second}, []string{firstOut, secondOut}
}

func spanAttributes(span tracetest.SpanStub) map[attribute.Key]attribute.Value {
	values := map[attribute.Key]attribute.Value{}
	for _, kv := range span.Attributes {
		values[kv.Key] = kv.Value
	}
	return values
}

func has(attributes map[attribute.Key]attribute.Value, key attribute.Key) bool {
	_, ok := attributes[key]
	return ok
}

func logAttributes(record sdklog.Record) map[string]attribute.Value {
	values := map[string]attribute.Value{}
	record.WalkAttributes(func(kv attribute.KeyValue) bool {
		values[string(kv.Key)] = kv.Value
		return true
	})
	return values
}

// FEAT-013-T02.2-AC-1
func TestPlanningRunTelemetryJoinsOneTraceAcrossClaimsAndRestart(t *testing.T) {
	memories, outputs := scriptedRun(t)
	wantTrace := strings.ReplaceAll(telemetryRunID, "-", "")
	for process, memory := range memories {
		spans := memory.Spans()
		if len(spans) == 0 {
			t.Fatalf("process %d recorded no spans", process)
		}
		for _, span := range spans {
			if got := span.SpanContext.TraceID().String(); got != wantTrace {
				t.Errorf("process %d span %s trace = %s, want %s", process, span.Name, got, wantTrace)
			}
		}
		logs := memory.Logs()
		if len(logs) == 0 {
			t.Fatalf("process %d recorded no logs", process)
		}
		for _, record := range logs {
			attributes := logAttributes(record)
			if attributes["run_id"].AsString() != telemetryRunID || attributes["trace_id"].AsString() != wantTrace ||
				record.TraceID().String() != wantTrace {
				t.Errorf("process %d log %q lacks the run correlation: %v", process, record.Body().AsString(), attributes)
			}
		}
	}
	for _, output := range outputs {
		for scanner := bufio.NewScanner(strings.NewReader(output)); scanner.Scan(); {
			line := scanner.Text()
			if strings.Count(line, `"service":`) != 1 || !strings.Contains(line, `"trace_id":"`+wantTrace+`"`) {
				t.Errorf("stdout line %s must name the service once and carry the trace", line)
			}
		}
	}
}

// FEAT-013-T02.2-AC-2
func TestPlanningDispatchSpansDescribeModelCallsToolsAndRepair(t *testing.T) {
	memories, _ := scriptedRun(t)
	var models, tools, repairs, validations []map[attribute.Key]attribute.Value
	for _, memory := range memories {
		for _, span := range memory.Spans() {
			attributes := spanAttributes(span)
			switch attributes["operation"].AsString() {
			case "model":
				models = append(models, attributes)
			case "repair":
				repairs = append(repairs, attributes)
			case "tools", "validation", "cost_check":
				tools = append(tools, attributes)
				if attributes["tool"].AsString() == "validate_plan" {
					validations = append(validations, attributes)
				}
			}
		}
	}
	if len(models) != 2 || len(repairs) != 1 || len(tools) != 4 || len(validations) != 2 {
		t.Fatalf("spans: %d model, %d repair, %d tool, %d validate_plan; want 2, 1, 4, 2",
			len(models), len(repairs), len(tools), len(validations))
	}
	priced, unpriced := models[0], models[1]
	if priced["model"].AsString() != "fixture-model" || priced["input_tokens"].AsInt64() != 900 || priced["output_tokens"].AsInt64() != 120 ||
		priced["cache_read_tokens"].AsInt64() != 300 || priced["cost_micros"].AsInt64() != 410 || has(priced, "cost_unknown") {
		t.Errorf("priced model span = %v", priced)
	}
	if unpriced["model"].AsString() != "fixture-model" || unpriced["cost_unknown"].AsBool() != true ||
		has(unpriced, "cost_micros") || has(unpriced, "cache_read_tokens") {
		t.Errorf("unpriced model span = %v", unpriced)
	}
	for _, attributes := range tools {
		if attributes["tool"].AsString() == "" || attributes["duration_ms"].Type() != attribute.INT64 || !has(attributes, "arguments_valid") ||
			has(attributes, "model") {
			t.Errorf("tool span = %v", attributes)
		}
	}
	if !tools[0]["arguments_valid"].AsBool() || validations[0]["arguments_valid"].AsBool() {
		t.Errorf("arguments_valid = %v on search_places, %v on the rejected validate_plan",
			tools[0]["arguments_valid"], validations[0]["arguments_valid"])
	}
	if validations[0]["outcome"].AsString() != "rejected" || validations[1]["outcome"].AsString() != "succeeded" {
		t.Errorf("validate_plan outcomes = %v, %v", validations[0]["outcome"], validations[1]["outcome"])
	}
}

// FEAT-013-T02.2-AC-3
func TestPlanningTerminalLogCarriesOutcomeAndTimings(t *testing.T) {
	memories, outputs := scriptedRun(t)
	var finished []sdklog.Record
	for _, memory := range memories {
		for _, record := range memory.Logs() {
			if record.Body().AsString() == "Agent run finished" {
				finished = append(finished, record)
			}
		}
	}
	if len(finished) != 1 {
		t.Fatalf("terminal log records = %d, want 1", len(finished))
	}
	attributes := logAttributes(finished[0])
	if attributes["outcome"].AsString() != "repairLimit" || attributes["limit"].AsString() != "repairLimit" ||
		attributes["active_processing_ms"].AsInt64() != 41500 || attributes["queue_wait_ms"].AsInt64() != 2000 ||
		attributes["confirmation_wait_ms"].AsInt64() != 95000 {
		t.Fatalf("terminal log = %v", attributes)
	}
	var stdout map[string]any
	for scanner := bufio.NewScanner(strings.NewReader(outputs[1])); scanner.Scan(); {
		var record map[string]any
		if json.Unmarshal(scanner.Bytes(), &record) == nil && record["msg"] == "Agent run finished" {
			stdout = record
		}
	}
	if stdout["active_processing_ms"] != float64(41500) {
		t.Fatalf("stdout terminal record = %v", stdout)
	}
}

func TestPlanningTerminalLogOmitsLimitWithoutOne(t *testing.T) {
	tel, memory := telemetry.NewInMemory(nil, "dev")
	emit := planningRunEvidence(tel.Logger, tel.TracerProvider.Tracer("tripmind/planning"), nil)
	emit(t.Context(), planning.AgentRunEvidence{RunID: telemetryRunID, Stage: "generation", Kind: "terminal", State: "failed",
		Outcome: "invalidModelOutput", At: telemetryNow, ActiveProcessing: time.Second})
	logs := memory.Logs()
	if len(logs) != 1 {
		t.Fatalf("logs = %d, want 1", len(logs))
	}
	attributes := logAttributes(logs[0])
	if _, limited := attributes["limit"]; limited || attributes["outcome"].AsString() != "invalidModelOutput" {
		t.Fatalf("failed terminal log = %v", attributes)
	}
}

// FEAT-013-T02.2-AC-4
func TestPlanningQuotaEventsReachTheProviders(t *testing.T) {
	tel, memory := telemetry.NewInMemory(nil, "dev")
	tracer := tel.TracerProvider.Tracer("tripmind/planning")
	ctx := context.Background()
	planningQuotaLimitChanged(tel.Logger, tracer, nil)(ctx, planning.AgentUsageLimitChangedEvent{
		Scope: planning.AgentUsageScopeIndividual, PreviousLimit: 5, NewLimit: 8, ChangedAt: telemetryNow})
	planningQuotaRejection(tel.Logger, tracer, nil)(ctx, planning.DailyAllowanceRejectedError{
		Scope: planning.AgentUsageScopeIndividual, DailyLimit: 8, AccountingDate: "2026-12-20", ResetAt: telemetryNow.Add(time.Hour)})

	spans, logs := memory.Spans(), memory.Logs()
	if len(spans) != 2 || len(logs) != 2 {
		t.Fatalf("quota telemetry = %d spans, %d logs; want 2 and 2", len(spans), len(logs))
	}
	wantTypes := []string{"limit_changed", "quota_rejected"}
	for i := range 2 {
		span, record := spanAttributes(spans[i]), logAttributes(logs[i])
		if span["event_type"].AsString() != wantTypes[i] || record["event_type"].AsString() != wantTypes[i] ||
			span["scope"].AsString() != "individual" || record["scope"].AsString() != "individual" ||
			spans[i].StartTime.IsZero() || logs[i].Timestamp().IsZero() {
			t.Errorf("quota event %d: span %v, log %v", i, span, record)
		}
		identifying := func(key string) bool {
			return strings.Contains(key, "account_id") || strings.Contains(key, "actor") || strings.Contains(key, "name") ||
				strings.Contains(key, "email")
		}
		for key, value := range record {
			if identifying(key) || strings.Contains(value.String(), "@") {
				t.Errorf("quota log %d carries %s", i, key)
			}
		}
		for key, value := range span {
			if identifying(string(key)) || strings.Contains(value.String(), "@") {
				t.Errorf("quota span %d carries %s", i, key)
			}
		}
	}
}
