package planning

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning/internal/toolschema"
)

const (
	menuResult    = `{"menus":[{"place":"p1","admissionRequired":false,"options":[{"item":"o1","name":"Tea","priceVnd":1000,"visitChargeRelation":"addOn"}]}]}`
	profileResult = `{"profiles":[{"member":"m1","interests":["coffee"],"visitedPlaceIds":[]}]}`
	searchResult  = `{"candidates":[],"eligibleTripCount":0}`
	travelResult  = `{"legs":[]}`
	costResult    = `{"perPersonCost":[{"member":"m1","costVnd":0,"complete":true}],"totalVnd":0}`
	checkResult   = `{"valid":true,"violations":[],"warnings":[]}`
)

var gatewayNow = time.Date(2026, 12, 13, 4, 0, 0, 0, time.UTC)

// gatewayStore accounts with the real allowance rules and refuses what the
// PostgreSQL store refuses at settlement.
type gatewayStore struct {
	claim       AgentClaim
	input       AgentStageInput
	now         time.Time
	requests    []AgentDispatchRequest
	settlements []AgentDispatchSettlement
	held        int
	events      int64
}

func newGatewayStore(stage string, used int) *gatewayStore {
	return &gatewayStore{
		now: gatewayNow,
		claim: AgentClaim{RunID: "run-1", SessionID: "session-1", ActorID: "actor-1", Stage: stage,
			StageRevision: 1, ProfileVersion: "fixture", ExpiresAt: gatewayNow.Add(time.Hour)},
		input: AgentStageInput{Usage: AgentUsage{ToolAttempts: used}, CheckedReleaseID: "release-1",
			CalendarPins:    []AgentCalendarPin{{Year: 2026, ReleaseID: "calendar-1"}},
			ParticipantRefs: []string{"m1", "m2"}, Days: []DayDocument{{Date: "2026-12-20"}},
			StartingPlaceID: "p9"},
	}
}

func (s *gatewayStore) Claim(context.Context, int, time.Duration) (AgentClaim, bool, error) {
	return s.claim, true, nil
}

func (s *gatewayStore) BeginAgentStage(context.Context, AgentClaim) error { return nil }

func (s *gatewayStore) LoadAgentStage(context.Context, AgentClaim) (AgentStageInput, error) {
	input := s.input
	input.CalendarPins = slices.Clone(input.CalendarPins)
	input.ParticipantRefs = slices.Clone(input.ParticipantRefs)
	input.Days = slices.Clone(input.Days)
	return input, nil
}

func (s *gatewayStore) CommitAgentStage(context.Context, AgentClaim, *AgentStageData, AgentProgress) (AgentUsage, error) {
	return s.input.Usage, nil
}

func (s *gatewayStore) ReserveDispatch(_ context.Context, _ AgentClaim, request AgentDispatchRequest) (AgentDispatchReservation, error) {
	if request.Window < time.Microsecond {
		return AgentDispatchReservation{}, errors.New("invalid Agent dispatch window")
	}
	allowance, err := s.input.Usage.Allow(request.Operation, request.BatchSize)
	if err != nil {
		return AgentDispatchReservation{}, err
	}
	s.requests = append(s.requests, request)
	s.input.Usage.ToolAttempts += allowance.ToolAttempts
	s.held = max(1, allowance.ToolAttempts)
	first := s.events + 1
	s.events += int64(s.held)
	return AgentDispatchReservation{RunID: s.claim.RunID, FirstEventNo: first, AttemptCount: s.held,
		Deadline: s.now.Add(request.Window)}, nil
}

func (s *gatewayStore) SettleDispatch(_ context.Context, _ AgentClaim, reservation AgentDispatchReservation, settlement AgentDispatchSettlement) error {
	if len(settlement.Outcomes) != reservation.AttemptCount || len(settlement.Evidence) != reservation.AttemptCount {
		return fmt.Errorf("settled %d outcomes for %d attempts", len(settlement.Outcomes), reservation.AttemptCount)
	}
	s.held = 0
	s.settlements = append(s.settlements, settlement)
	return nil
}

func (s *gatewayStore) outcomes() []AgentAttemptOutcome {
	var all []AgentAttemptOutcome
	for _, settlement := range s.settlements {
		all = append(all, settlement.Outcomes...)
	}
	return all
}

// inStage runs body as the stage of one claimed run.
func inStage(t *testing.T, store *gatewayStore, observe *AgentStageRunner, body func(context.Context, AgentStage)) {
	t.Helper()
	runner := AgentStageRunner{}
	if observe != nil {
		runner = *observe
	}
	runner.Store = store
	runner.Now = func() time.Time { return store.now }
	runner.ResolveProfile = func(_ context.Context, version string) (AgentExecutionProfile, error) {
		return AgentExecutionProfile{Version: version, Provider: "fake", Model: "fake",
			PromptRevision: "p1", ToolSchemaRevision: "t1"}, nil
	}
	runner.Execute = func(ctx context.Context, stage AgentStage) (AgentStageOutput, error) {
		body(ctx, stage)
		return AgentStageOutput{Progress: AgentProgress{Milestone: "finished", State: "failed", Outcome: "invalidModelOutput"}}, nil
	}
	if _, err := runner.RunOne(t.Context(), 1, time.Minute); err != nil {
		t.Fatalf("run the stage: %v", err)
	}
}

// toolSpy answers every tool with a fixed outcome and keeps what reached it.
type toolSpy struct {
	names  []string
	scopes []AgentToolScope
}

func (s *toolSpy) handler(name, result string, rejection AgentToolRejection, err error) AgentToolHandler {
	return func(_ context.Context, scope AgentToolScope, _ json.RawMessage) (json.RawMessage, AgentToolRejection, error) {
		s.names = append(s.names, name)
		s.scopes = append(s.scopes, scope)
		if result == "" {
			return nil, rejection, err
		}
		return json.RawMessage(result), rejection, err
	}
}

func (s *toolSpy) gateway() AgentToolGateway {
	answer := func(name, result string) AgentToolHandler { return s.handler(name, result, "", nil) }
	return AgentToolGateway{Window: 5 * time.Second, Handlers: map[string]AgentToolHandler{
		"get_profile":     answer("get_profile", profileResult),
		"search_places":   answer("search_places", searchResult),
		"get_menu":        answer("get_menu", menuResult),
		"get_travel_time": answer("get_travel_time", travelResult),
		"get_weather":     s.handler("get_weather", "", AgentToolEvidenceUnavailable, nil),
		"compute_cost":    answer("compute_cost", costResult),
		"validate_plan":   answer("validate_plan", checkResult),
	}}
}

func toolCall(ref, name, arguments string) AgentToolCall {
	return AgentToolCall{Ref: ref, Name: name, Arguments: json.RawMessage(arguments)}
}

func menuCalls(count int) []AgentToolCall {
	calls := make([]AgentToolCall, count)
	for i := range calls {
		calls[i] = toolCall(fmt.Sprintf("c%d", i+1), "get_menu", `{"place":"p1"}`)
	}
	return calls
}

// FEAT-006-T03.2-AC-03
func TestAgentToolRoundAnswersEveryCallInOrder(t *testing.T) {
	store, spy := newGatewayStore("generation", 0), &toolSpy{}
	gateway := spy.gateway()
	gateway.Handlers["get_travel_time"] = spy.handler("get_travel_time", "", AgentToolResourceNotAllowed, nil)
	calls := []AgentToolCall{
		toolCall("c1", "get_menu", `{"place":"p1"}`),
		toolCall("c2", "delete_group", `{}`),
		toolCall("c3", "get_profile", `{"member":"m1"}`),
		toolCall("c4", "get_menu", `{"place":"p1","accountId":"a1"}`),
		toolCall("c5", "get_travel_time", `{"from":"p1","to":"p2"}`),
		toolCall("c6", "get_weather", `{"date":"2026-12-20"}`),
	}
	var replies []AgentToolReply
	var err error
	inStage(t, store, nil, func(ctx context.Context, stage AgentStage) {
		replies, err = gateway.RunRound(ctx, stage, false, calls)
	})
	if err != nil {
		t.Fatal(err)
	}
	rejected := func(ref, name string, code AgentToolRejection, message string) AgentToolReply {
		return AgentToolReply{Ref: ref, Name: name, Rejection: code,
			Content: json.RawMessage(`{"code":"` + string(code) + `","message":"` + message + `"}`)}
	}
	want := []AgentToolReply{
		{Ref: "c1", Name: "get_menu", Content: json.RawMessage(menuResult)},
		rejected("c2", "delete_group", "unknownTool", "There is no such tool."),
		rejected("c3", "get_profile", "toolNotAllowed", "This tool is not available in this stage."),
		rejected("c4", "get_menu", "invalidArguments", "The arguments do not match the tool's schema."),
		rejected("c5", "get_travel_time", "resourceNotAllowed", "A requested item is not available to this trip."),
		rejected("c6", "get_weather", "evidenceUnavailable", "The required evidence is unavailable."),
	}
	if !reflect.DeepEqual(replies, want) {
		t.Fatalf("replies = %s", replies)
	}
	for _, reply := range replies[1:] {
		if broken := toolschema.Validate(toolschema.ToolResults, "rejection", reply.Content); broken != nil {
			t.Errorf("%s: rejection breaks its schema: %v", reply.Ref, broken)
		}
	}
	outcomes := []AgentAttemptOutcome{"succeeded", "rejected", "rejected", "rejected", "rejected", "failed"}
	if !slices.Equal(store.outcomes(), outcomes) || store.input.Usage.ToolAttempts != 6 {
		t.Errorf("outcomes = %v after %d attempts", store.outcomes(), store.input.Usage.ToolAttempts)
	}
}

// FEAT-006-T03.2-AC-01
func TestAgentToolRoundRunsUnderTheAdmittedRun(t *testing.T) {
	store, spy := newGatewayStore("generation", 0), &toolSpy{}
	gateway := spy.gateway()
	menu := gateway.Handlers["get_menu"]
	gateway.Handlers["get_menu"] = func(ctx context.Context, scope AgentToolScope, args json.RawMessage) (json.RawMessage, AgentToolRejection, error) {
		content, rejection, err := menu(ctx, scope, args)
		// A handler that edits its copy must not widen the next call.
		mine := spy.scopes[len(spy.scopes)-1]
		spy.scopes[len(spy.scopes)-1].ParticipantRefs = slices.Clone(mine.ParticipantRefs)
		spy.scopes[len(spy.scopes)-1].CalendarPins = slices.Clone(mine.CalendarPins)
		spy.scopes[len(spy.scopes)-1].Days = slices.Clone(mine.Days)
		scope.ParticipantRefs[0], scope.CalendarPins[0].ReleaseID, scope.Days[0].Date = "outsider", "other", "2000-01-01"
		return content, rejection, err
	}
	inStage(t, store, nil, func(ctx context.Context, stage AgentStage) {
		if _, err := gateway.RunRound(ctx, stage, false, []AgentToolCall{
			toolCall("c1", "get_menu", `{"place":"p1"}`),
			toolCall("c2", "get_menu", `{"place":"p2"}`),
			toolCall("c3", "get_menu", `{"place":"p3","actorId":"intruder"}`),
			toolCall("c4", "get_menu", `{"place":"p3","groupId":"other-group"}`),
			toolCall("c5", "search_places", `{}`),
			toolCall("c6", "drop_table", `{}`),
		}); err != nil {
			t.Error(err)
		}
	})
	want := AgentToolScope{RunID: "run-1", SessionID: "session-1", ActorID: "actor-1", Stage: "generation",
		CheckedReleaseID: "release-1", CalendarPins: []AgentCalendarPin{{Year: 2026, ReleaseID: "calendar-1"}},
		ParticipantRefs: []string{"m1", "m2"}, Days: []DayDocument{{Date: "2026-12-20"}}, StartingPlaceID: "p9"}
	if !slices.Equal(spy.names, []string{"get_menu", "get_menu"}) {
		t.Fatalf("handlers reached = %v, want only the two conforming calls", spy.names)
	}
	for i, scope := range spy.scopes {
		if !reflect.DeepEqual(scope, want) {
			t.Errorf("call %d ran under %+v", i+1, scope)
		}
	}
}

// FEAT-006-T03.2-AC-02
func TestAgentToolRoundIsReservedWhole(t *testing.T) {
	for _, tc := range []struct {
		used, calls int
		fits        bool
	}{
		{0, 10, true}, {0, 11, false}, {9, 1, true}, {9, 2, false},
	} {
		t.Run(fmt.Sprintf("%d used, %d calls", tc.used, tc.calls), func(t *testing.T) {
			store, spy := newGatewayStore("generation", tc.used), &toolSpy{}
			var replies []AgentToolReply
			var err error
			inStage(t, store, nil, func(ctx context.Context, stage AgentStage) {
				replies, err = spy.gateway().RunRound(ctx, stage, false, menuCalls(tc.calls))
			})
			if !tc.fits {
				if !errors.Is(err, AgentToolLimitReached) || replies != nil || len(spy.names) != 0 ||
					store.input.Usage.ToolAttempts != tc.used {
					t.Fatalf("error %v, %d replies, %d calls run, %d attempts",
						err, len(replies), len(spy.names), store.input.Usage.ToolAttempts)
				}
				return
			}
			want := []AgentDispatchRequest{{Operation: AgentOptionalToolBatch, BatchSize: tc.calls, Window: 5 * time.Second}}
			if err != nil || len(replies) != tc.calls || len(spy.names) != tc.calls || !slices.Equal(store.requests, want) {
				t.Fatalf("error %v, %d replies, requests %+v", err, len(replies), store.requests)
			}
		})
	}
}

// FEAT-006-T03.2-AC-02, AC-04: a full optional round leaves both checks, and
// the backend runs them although the profile advertises neither.
func TestAgentBackendChecksUseTheHeldAllowance(t *testing.T) {
	store, spy := newGatewayStore("generation", 0), &toolSpy{}
	gateway := spy.gateway()
	var events []AgentRunEvidence
	observe := &AgentStageRunner{Evidence: func(_ context.Context, event AgentRunEvidence) {
		if event.Kind == "dispatch" {
			events = append(events, event)
		}
	}}
	var checks []AgentToolReply
	inStage(t, store, observe, func(ctx context.Context, stage AgentStage) {
		if _, err := gateway.RunRound(ctx, stage, false, menuCalls(10)); err != nil {
			t.Error(err)
		}
		for _, name := range []string{"compute_cost", "validate_plan"} {
			reply, err := gateway.RunCheck(ctx, stage, name, json.RawMessage(validDraft))
			if err != nil {
				t.Error(err)
			}
			checks = append(checks, reply)
		}
	})
	want := []AgentToolReply{
		{Name: "compute_cost", Content: json.RawMessage(costResult)},
		{Name: "validate_plan", Content: json.RawMessage(checkResult)},
	}
	if !reflect.DeepEqual(checks, want) || store.input.Usage.ToolAttempts != AgentToolAttemptLimit {
		t.Fatalf("checks = %s after %d attempts", checks, store.input.Usage.ToolAttempts)
	}
	var operations []AgentOperation
	for _, request := range store.requests {
		operations = append(operations, request.Operation)
	}
	if !slices.Equal(operations, []AgentOperation{AgentOptionalToolBatch, AgentCostCheck, AgentValidationCheck}) {
		t.Errorf("operations = %v", operations)
	}
	if len(events) != 12 || events[9].Attempt.Origin != "model" ||
		events[10].Attempt.Origin != "backend" || events[10].Attempt.Tool != "compute_cost" ||
		events[11].Attempt.Origin != "backend" || events[11].Attempt.Tool != "validate_plan" {
		t.Errorf("attempt events = %+v", events)
	}
}

// FEAT-011-T02.1-AC-02: validate_plan settlement records sanitized violations with placeId and omits PII.
func TestAgentValidationCheckRecordsSanitizedViolations(t *testing.T) {
	store := newGatewayStore("generation", 0)
	var events []AgentRunEvidence
	observe := &AgentStageRunner{Evidence: func(_ context.Context, event AgentRunEvidence) {
		if event.Kind == "dispatch" {
			events = append(events, event)
		}
	}}
	invalidResult := `{"valid":false,"violations":[{"code":"outdoorRain","date":"2027-01-01","stopIndex":0,"member":"Linh (linh@example.test)","item":"m01"}],"warnings":[]}`
	gateway := AgentToolGateway{Window: 5 * time.Second, Handlers: map[string]AgentToolHandler{
		"validate_plan": func(context.Context, AgentToolScope, json.RawMessage) (json.RawMessage, AgentToolRejection, error) {
			return json.RawMessage(invalidResult), "", nil
		},
	}}
	inStage(t, store, observe, func(ctx context.Context, stage AgentStage) {
		if _, err := gateway.RunCheck(ctx, stage, "validate_plan", json.RawMessage(validDraft)); err != nil {
			t.Fatal(err)
		}
	})
	if len(events) != 1 || len(events[0].Attempt.Violations) != 1 {
		t.Fatalf("events = %+v, want 1 event with 1 violation", events)
	}
	v := events[0].Attempt.Violations[0]
	if v.Code != "outdoorRain" || v.Date != "2027-01-01" || v.PlaceID != "p1" || v.StopID != "" {
		t.Fatalf("violation = %+v, want outdoorRain on 2027-01-01 for p1", v)
	}
}

// FEAT-006-T03.2-AC-02: only the two checks of a drafting stage are mandatory.
func TestAgentBackendChecksRefuseOtherWork(t *testing.T) {
	for _, tc := range []struct{ stage, name string }{
		{"generation", "get_menu"},
		{"proposal", "compute_cost"},
		{"repair", "delete_group"},
	} {
		store, spy := newGatewayStore(tc.stage, 0), &toolSpy{}
		var reply AgentToolReply
		var err error
		inStage(t, store, nil, func(ctx context.Context, stage AgentStage) {
			reply, err = spy.gateway().RunCheck(ctx, stage, tc.name, json.RawMessage(validDraft))
		})
		if err == nil || !reflect.DeepEqual(reply, AgentToolReply{}) || len(store.requests) != 0 || len(spy.names) != 0 {
			t.Errorf("%s in %s: reply %v, error %v, %d reservations", tc.name, tc.stage, reply, err, len(store.requests))
		}
	}
}

// FEAT-006-T03.2-AC-04
func TestAgentToolRoundReportsEveryAttempt(t *testing.T) {
	const secret = "PRIVATE-ARGUMENT"
	store, spy := newGatewayStore("proposal", 0), &toolSpy{}
	var events []AgentRunEvidence
	var originals, isolatedTools []string
	observe := &AgentStageRunner{
		Evidence: func(_ context.Context, event AgentRunEvidence) {
			if event.Kind == "dispatch" {
				events = append(events, event)
			}
		},
		IsolatedAttempts: func(event AgentRunEvidence, args json.RawMessage) {
			originals, isolatedTools = append(originals, string(args)), append(isolatedTools, event.Attempt.Tool)
		},
	}
	calls := []AgentToolCall{
		toolCall("c1", "get_profile", `{"member":"m1"}`),
		toolCall("c2", "search_places", `{"district":"`+secret+`"}`),
		toolCall("c3", "get_weather", `{"date":"2026-12-20"}`),
		toolCall("c4", "get_menu", `{"place":"`+secret+`"}`),
		toolCall("c5", secret, `{"note":"`+secret+`"}`),
		toolCall("c6", "get_menu", secret+" is not JSON"),
	}
	inStage(t, store, observe, func(ctx context.Context, stage AgentStage) {
		if _, err := spy.gateway().RunRound(ctx, stage, false, calls); err != nil {
			t.Error(err)
		}
	})
	type attempt struct {
		tool, origin string
		valid        bool
		outcome      string
	}
	var got []attempt
	for _, event := range events {
		valid := event.Attempt.ArgumentsValid
		got = append(got, attempt{event.Attempt.Tool, event.Attempt.Origin, valid != nil && *valid, event.Outcome})
		if valid == nil {
			t.Errorf("attempt %d does not say whether its arguments were valid", event.EventNo)
		}
	}
	want := []attempt{
		{"get_profile", "model", true, "succeeded"},
		{"search_places", "model", true, "succeeded"},
		{"get_weather", "model", true, "rejected"},
		{"get_menu", "model", false, "rejected"},
		{"", "model", false, "rejected"},
		{"get_menu", "model", false, "rejected"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("attempts = %+v", got)
	}
	arguments := make([]string, len(calls))
	for i, call := range calls {
		arguments[i] = string(call.Arguments)
	}
	if !slices.Equal(originals, arguments) {
		t.Errorf("isolated sink received %q", originals)
	}
	// FEAT-006-T03 review COR-01: the evaluation record names every call as the
	// model made it, including a tool that does not exist.
	if made := []string{"get_profile", "search_places", "get_weather", "get_menu", secret, "get_menu"}; !slices.Equal(isolatedTools, made) {
		t.Errorf("isolated sink names %q, want %q", isolatedTools, made)
	}
	product, err := json.Marshal(struct {
		Events      []AgentRunEvidence
		Settlements []AgentDispatchSettlement
	}{events, store.settlements})
	if err != nil {
		t.Fatal(err)
	}
	if len(store.settlements) != 1 || strings.Contains(string(product), secret) {
		t.Errorf("product evidence = %s", product)
	}
}

// FEAT-006-T03.2-AC-03: no failure leaves a round that could be continued.
func TestAgentToolRoundIsNeverReturnedIncomplete(t *testing.T) {
	const secret = "PRIVATE-CAP-VALUE"
	for name, tc := range map[string]struct {
		second func(*gatewayStore, context.CancelFunc) (string, AgentToolRejection, error)
		want   error
		ran    int
		first  AgentAttemptOutcome
		// failed is the safe cause of a failed tool, as the error reads.
		failed string
	}{
		"handler failure": {func(*gatewayStore, context.CancelFunc) (string, AgentToolRejection, error) {
			return "", "", errors.New(secret)
		}, ErrAgentToolFailed, 2, "succeeded", "get_menu: handlerFailed"},
		"result outside its schema": {func(*gatewayStore, context.CancelFunc) (string, AgentToolRejection, error) {
			return `{"menus":[],"accountId":"` + secret + `"}`, "", nil
		}, ErrAgentToolFailed, 2, "succeeded", "get_menu: invalidResult:  additionalProperties, /menus minItems"},
		"result of a wrong shape": {func(*gatewayStore, context.CancelFunc) (string, AgentToolRejection, error) {
			return `{"menus":[{"place":"` + secret + `","options":[]}]}`, "", nil
		}, ErrAgentToolFailed, 2, "succeeded", "get_menu: invalidResult: /menus/0 required, /menus/0/options minItems, /menus/0/place pattern"},
		"neither result nor rejection": {func(*gatewayStore, context.CancelFunc) (string, AgentToolRejection, error) {
			return "", "", nil
		}, ErrAgentToolFailed, 2, "succeeded", "get_menu: noAnswer"},
		"rejection the gateway owns": {func(*gatewayStore, context.CancelFunc) (string, AgentToolRejection, error) {
			return "", AgentToolRejection(secret), nil
		}, ErrAgentToolFailed, 2, "succeeded", "get_menu: noAnswer"},
		"cancelled round": {func(_ *gatewayStore, cancel context.CancelFunc) (string, AgentToolRejection, error) {
			cancel()
			return menuResult, "", nil
		}, context.Canceled, 2, "succeeded", ""},
		"deadline overrun": {func(store *gatewayStore, _ context.CancelFunc) (string, AgentToolRejection, error) {
			store.now = store.now.Add(time.Minute)
			return menuResult, "", nil
		}, AgentProcessingLimitReached, 3, "failed", ""},
	} {
		t.Run(name, func(t *testing.T) {
			store, spy := newGatewayStore("generation", 0), &toolSpy{}
			gateway := spy.gateway()
			var replies []AgentToolReply
			var err error
			inStage(t, store, nil, func(ctx context.Context, stage AgentStage) {
				ctx, cancel := context.WithCancel(ctx)
				defer cancel()
				menu, calls := gateway.Handlers["get_menu"], 0
				gateway.Handlers["get_menu"] = func(ctx context.Context, scope AgentToolScope, args json.RawMessage) (json.RawMessage, AgentToolRejection, error) {
					calls++
					if calls != 2 {
						return menu(ctx, scope, args)
					}
					spy.names = append(spy.names, "get_menu")
					content, rejection, err := tc.second(store, cancel)
					return json.RawMessage(content), rejection, err
				}
				replies, err = gateway.RunRound(ctx, stage, false, menuCalls(3))
			})
			if replies != nil || !errors.Is(err, tc.want) {
				t.Fatalf("replies %s, error %v; want none and %v", replies, err, tc.want)
			}
			if strings.Contains(err.Error(), secret) {
				t.Errorf("error carries handler detail: %v", err)
			}
			// FEAT-006-T03 review CMP-04: a failed tool names its run.
			var failed *AgentToolError
			if errors.As(err, &failed) && failed.RunID != "run-1" {
				t.Errorf("the failed tool names run %q, want run-1", failed.RunID)
			}
			// FEAT-006-T03 review CMP-02: the causes read apart.
			if want := "an agent tool failed: " + tc.failed; tc.failed != "" && err.Error() != want {
				t.Errorf("error = %q, want %q", err, want)
			}
			// Every reserved attempt is settled; none after the failure succeeded.
			outcomes := []AgentAttemptOutcome{tc.first, "failed", "failed"}
			if len(spy.names) != tc.ran || !slices.Equal(store.outcomes(), outcomes) || store.held != 0 {
				t.Errorf("%d calls ran, outcomes %v, %d attempts unsettled", len(spy.names), store.outcomes(), store.held)
			}
		})
	}
}

// FEAT-006-T03.2-AC-03: a round that cannot be paired or served is refused
// before anything is charged.
func TestAgentToolRoundRefusesWhatItCannotAnswer(t *testing.T) {
	menu := func(ref string) AgentToolCall { return toolCall(ref, "get_menu", `{"place":"p1"}`) }
	for name, calls := range map[string][]AgentToolCall{
		"no calls":               nil,
		"a missing reference":    {menu("c1"), menu("")},
		"a repeated reference":   {menu("c1"), menu("c1")},
		"a tool with no handler": {menu("c1"), toolCall("c2", "get_travel_time", `{"from":"p1","to":"p2"}`)},
	} {
		t.Run(name, func(t *testing.T) {
			store, spy := newGatewayStore("generation", 0), &toolSpy{}
			gateway := spy.gateway()
			delete(gateway.Handlers, "get_travel_time")
			var replies []AgentToolReply
			var err error
			inStage(t, store, nil, func(ctx context.Context, stage AgentStage) {
				replies, err = gateway.RunRound(ctx, stage, false, calls)
			})
			if err == nil || replies != nil || len(store.requests) != 0 || len(spy.names) != 0 {
				t.Errorf("replies %s, error %v, %d reservations", replies, err, len(store.requests))
			}
		})
	}
}

// FEAT-006-T03 review CMP-02: a missing source is told apart from a failing one.
func TestUnconfiguredToolsFailAsNotConfigured(t *testing.T) {
	for name, handler := range map[string]AgentToolHandler{
		"search_places": AgentPlaces{}.SearchPlaces,
		"get_menu":      AgentPlaces{}.Menu,
		"get_weather":   AgentWeather{}.Handle,
		"validate_plan": AgentChecks{}.ValidatePlan,
		"compute_cost":  AgentChecks{}.ComputeCost,
	} {
		t.Run(name, func(t *testing.T) {
			store := newGatewayStore("generation", 0)
			gateway := AgentToolGateway{Window: time.Second, Handlers: map[string]AgentToolHandler{"get_menu": handler}}
			var err error
			inStage(t, store, nil, func(ctx context.Context, stage AgentStage) {
				// The pins of this stage make each handler reach its sources.
				_, _, direct := handler(ctx, agentToolScope(stage), json.RawMessage(`{"place":"p1","date":"2026-12-20","stops":[]}`))
				gateway.Handlers["get_menu"] = func(context.Context, AgentToolScope, json.RawMessage) (json.RawMessage, AgentToolRejection, error) {
					return nil, "", direct
				}
				_, err = gateway.RunRound(ctx, stage, false, menuCalls(1))
			})
			var failed *AgentToolError
			if !errors.As(err, &failed) || failed.Cause != AgentToolNotConfigured {
				t.Errorf("error = %v, want not configured", err)
			}
		})
	}
}
