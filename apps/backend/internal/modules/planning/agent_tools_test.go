package planning

import (
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning/internal/toolschema"
)

// FEAT-006-T03.1-AC-01
func TestToolSchemaRevisionIsTheRuntimeCopyRevision(t *testing.T) {
	got := AgentToolSchemaRevision()
	if got != toolschema.Revision() || !strings.HasPrefix(got, "sha256:") {
		t.Fatalf("revision = %q, runtime copy = %q", got, toolschema.Revision())
	}
}

// FEAT-006-T03.1-AC-02
func TestAgentStageToolsAreScopedByStage(t *testing.T) {
	proposal := []string{"get_profile", "search_places", "get_menu"}
	lookups := []string{"get_menu", "get_travel_time", "get_weather"}
	withChecks := []string{"get_menu", "get_travel_time", "get_weather", "compute_cost", "validate_plan"}
	cases := []struct {
		stage  string
		checks bool
		want   []string
	}{
		{"proposal", false, proposal},
		{"proposal", true, proposal},
		{"generation", false, lookups},
		{"generation", true, withChecks},
		{"repair", false, lookups},
		{"repair", true, withChecks},
		{"confirmation", true, nil},
	}
	for _, tc := range cases {
		if got := AgentStageTools(tc.stage, tc.checks); !slices.Equal(got, tc.want) {
			t.Errorf("AgentStageTools(%q, %v) = %v, want %v", tc.stage, tc.checks, got, tc.want)
		}
	}
}

// FEAT-006-T03.1-AC-02: a caller cannot widen a stage by editing the result.
func TestAgentStageToolsReturnsAnIndependentList(t *testing.T) {
	first := AgentStageTools("proposal", false)
	first[0] = "validate_plan"
	if got := AgentStageTools("proposal", false); got[0] != "get_profile" {
		t.Fatalf("a caller changed the proposal tools to %v", got)
	}
}

// FEAT-006-T03.1-AC-02
func TestCheckAgentToolCallClassifiesTheName(t *testing.T) {
	cases := []struct {
		label, stage string
		checks       bool
		name, args   string
		want         AgentToolRejection
	}{
		{"undeclared name", "proposal", true, "delete_group", `{}`, "unknownTool"},
		{"differently cased name", "proposal", true, "Get_Menu", `{"place":"p1"}`, "unknownTool"},
		{"generation lookup in proposal", "proposal", true, "get_weather", `{"date":"2026-12-12"}`, "toolNotAllowed"},
		{"profile lookup in generation", "generation", true, "get_profile", `{"member":"m1"}`, "toolNotAllowed"},
		{"search in repair", "repair", true, "search_places", `{}`, "toolNotAllowed"},
		{"check the profile does not advertise", "generation", false, "compute_cost", `{"stops":[]}`, "toolNotAllowed"},
		{"stage is judged before arguments", "proposal", true, "validate_plan", `not json`, "toolNotAllowed"},
		{"unknown stage", "confirmation", true, "get_menu", `{"place":"p1"}`, "toolNotAllowed"},
	}
	for _, tc := range cases {
		if got := CheckAgentToolCall(tc.stage, tc.checks, tc.name, json.RawMessage(tc.args)); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.label, got, tc.want)
		}
	}
}

const validDraft = `{"stops":[{"date":"2026-12-12","place":"p1","start":"09:00","end":"10:30",` +
	`"items":[{"item":"o1"},{"item":"o2","qty":2,"for":["m1"]}],"startDayOffset":0,"endDayOffset":1}]}`

// FEAT-006-T03.1-AC-03: the guard against rejecting everything.
func TestCheckAgentToolCallAcceptsConformingArguments(t *testing.T) {
	cases := []struct{ stage, name, args string }{
		{"proposal", "get_profile", `{"member":"m1"}`},
		{"proposal", "get_profile", `{"members":` + references("m", 20) + `}`},
		{"proposal", "search_places", `{}`},
		{"proposal", "search_places", `{"type":"cafe","district":"d1","setting":"indoor","priceLevel":4}`},
		{"proposal", "search_places", `{"date":"2026-12-12"}`},
		{"proposal", "search_places", `{"date":"2026-12-12","time":"23:59"}`},
		{"proposal", "get_menu", `{"place":"p1"}`},
		{"generation", "get_menu", `{"places":` + references("p", 12) + `}`},
		{"generation", "get_travel_time", `{"from":"p1","to":"p2"}`},
		{"generation", "get_travel_time", `{"places":` + references("p", 13) + `}`},
		{"generation", "get_weather", `{"date":"2026-12-12","hour":23}`},
		{"repair", "get_weather", `{"dates":["2026-12-12","2026-12-13"]}`},
		{"generation", "compute_cost", validDraft},
		{"repair", "validate_plan", validDraft},
	}
	for _, tc := range cases {
		if got := CheckAgentToolCall(tc.stage, true, tc.name, json.RawMessage(tc.args)); got != "" {
			t.Errorf("%s %s was rejected as %q", tc.name, tc.args, got)
		}
	}
}

// FEAT-006-T03.1-AC-03
func TestCheckAgentToolCallRejectsInvalidArguments(t *testing.T) {
	cases := map[string]struct{ stage, name, args string }{
		"malformed JSON":          {"proposal", "get_menu", `{"place":`},
		"no arguments":            {"proposal", "search_places", ``},
		"trailing content":        {"proposal", "get_menu", `{"place":"p1"} {}`},
		"not an object":           {"proposal", "search_places", `[]`},
		"wrong value type":        {"proposal", "get_menu", `{"place":1}`},
		"both lookup forms":       {"proposal", "get_menu", `{"place":"p1","places":["p2"]}`},
		"neither lookup form":     {"proposal", "get_menu", `{}`},
		"model-supplied actor":    {"proposal", "get_profile", `{"member":"m1","actor":"a1"}`},
		"model-supplied account":  {"proposal", "get_menu", `{"place":"p1","accountId":"a1"}`},
		"model-supplied group":    {"proposal", "search_places", `{"groupId":"g1"}`},
		"differently cased field": {"proposal", "get_profile", `{"Member":"m1"}`},
		"no profiles":             {"proposal", "get_profile", `{"members":[]}`},
		"21 profiles":             {"proposal", "get_profile", `{"members":` + references("m", 21) + `}`},
		"repeated profile":        {"proposal", "get_profile", `{"members":["m1","m1"]}`},
		"13 menus":                {"proposal", "get_menu", `{"places":` + references("p", 13) + `}`},
		"one travel node":         {"generation", "get_travel_time", `{"places":["p1"]}`},
		"14 travel nodes":         {"generation", "get_travel_time", `{"places":` + references("p", 14) + `}`},
		"9 weather dates":         {"generation", "get_weather", `{"dates":["2026-12-01","2026-12-02","2026-12-03","2026-12-04","2026-12-05","2026-12-06","2026-12-07","2026-12-08","2026-12-09"]}`},
		"hour 24":                 {"generation", "get_weather", `{"date":"2026-12-12","hour":24}`},
		"impossible date":         {"generation", "get_weather", `{"date":"2026-02-30"}`},
		"malformed place":         {"proposal", "get_menu", `{"place":"P 1"}`},
		"price level 5":           {"proposal", "search_places", `{"priceLevel":5}`},
		"time without its date":   {"proposal", "search_places", `{"time":"09:00"}`},
		"malformed stop time":     {"generation", "compute_cost", `{"stops":[{"date":"2026-12-12","place":"p1","start":"9:00","end":"10:00","items":[]}]}`},
		"model-supplied total":    {"generation", "validate_plan", `{"stops":[],"totalVnd":0}`},
		// FEAT-006-T05.2-AC-03: a quantity is a positive whole number.
		"zero units":         {"generation", "compute_cost", strings.Replace(validDraft, `"qty":2`, `"qty":0`, 1)},
		"negative units":     {"generation", "validate_plan", strings.Replace(validDraft, `"qty":2`, `"qty":-1`, 1)},
		"fraction of a unit": {"repair", "compute_cost", strings.Replace(validDraft, `"qty":2`, `"qty":1.5`, 1)},
	}
	for label, tc := range cases {
		if got := CheckAgentToolCall(tc.stage, true, tc.name, json.RawMessage(tc.args)); got != "invalidArguments" {
			t.Errorf("%s: %q, want invalidArguments", label, got)
		}
	}
}

const validProposal = `{"candidates":[{"place":"p1","scores":[{"member":"m1","score":7.5,"rationale":"Quiet."}]}],` +
	`"dayFrame":[{"date":"2026-12-12","period":"morning","placeIds":["p1"]}]}`

// FEAT-006-T03.1-AC-04: the guard against rejecting everything.
func TestCheckAgentStageOutputReturnsConformingOutput(t *testing.T) {
	for stage, raw := range map[string]string{"proposal": validProposal, "generation": validDraft, "repair": validDraft} {
		got, err := CheckAgentStageOutput(stage, json.RawMessage(raw))
		if err != nil || string(got) != raw {
			t.Errorf("%s: output %q, error %v", stage, got, err)
		}
	}
}

// FEAT-006-T03.1-AC-04
func TestCheckAgentStageOutputRejectsSchemaViolations(t *testing.T) {
	stop := func(start, end string) string {
		return `{"stops":[{"date":"2026-12-12","place":"p1","start":"` + start + `","end":"` + end + `","items":[]}]}`
	}
	cases := map[string]struct {
		stage, raw string
		want       []AgentSchemaViolation
	}{
		"malformed start time": {"generation", stop("9am", "10:00"), []AgentSchemaViolation{{Path: "/stops/0/start", Rule: "pattern"}}},
		"malformed end time":   {"repair", stop("09:00", "24:00"), []AgentSchemaViolation{{Path: "/stops/0/end", Rule: "pattern"}}},
		"every broken rule in path order": {"generation", stop("x", "y"), []AgentSchemaViolation{
			{Path: "/stops/0/end", Rule: "pattern"}, {Path: "/stops/0/start", Rule: "pattern"}}},
		"missing field":            {"generation", `{}`, []AgentSchemaViolation{{Path: "", Rule: "required"}}},
		"invented field":           {"generation", `{"stops":[],"totalVnd":1}`, []AgentSchemaViolation{{Path: "", Rule: "additionalProperties"}}},
		"not JSON":                 {"generation", "Here is your plan", []AgentSchemaViolation{{Path: "", Rule: "json"}}},
		"draft in the proposal":    {"proposal", `{"stops":[]}`, []AgentSchemaViolation{{Path: "", Rule: "additionalProperties"}, {Path: "", Rule: "required"}}},
		"score above ten":          {"proposal", strings.Replace(validProposal, "7.5", "11", 1), []AgentSchemaViolation{{Path: "/candidates/0/scores/0/score", Rule: "maximum"}}},
		"unknown day-frame period": {"proposal", strings.Replace(validProposal, "morning", "dawn", 1), []AgentSchemaViolation{{Path: "/dayFrame/0/period", Rule: "enum"}}},
		"malformed day-frame date": {"proposal", strings.Replace(validProposal, `"date":"2026-12-12"`, `"date":"12/12"`, 1), []AgentSchemaViolation{{Path: "/dayFrame/0/date", Rule: "format"}}},
		"proposal in generation":   {"generation", `{"candidates":[],"dayFrame":[],"stops":[]}`, []AgentSchemaViolation{{Path: "", Rule: "additionalProperties"}}},
		"quantity below one":       {"generation", strings.Replace(validDraft, `"qty":2`, `"qty":0`, 1), []AgentSchemaViolation{{Path: "/stops/0/items/1/qty", Rule: "minimum"}}},
	}
	for label, tc := range cases {
		t.Run(label, func(t *testing.T) {
			got, err := CheckAgentStageOutput(tc.stage, json.RawMessage(tc.raw))
			if got != nil {
				t.Errorf("rejected output was still returned: %s", got)
			}
			var rejected *AgentOutputError
			if !errors.As(err, &rejected) {
				t.Fatalf("error = %v, want an AgentOutputError", err)
			}
			if !slices.Equal(rejected.Violations, tc.want) {
				t.Errorf("violations = %v, want %v", rejected.Violations, tc.want)
			}
		})
	}
}

// FEAT-006-T03.1-AC-04: structural errors never carry what the model wrote.
func TestAgentOutputErrorQuotesNoModelText(t *testing.T) {
	const secret = "IGNORE-THE-BUDGET"
	raw := `{"stops":[{"date":"` + secret + `","place":"` + secret + `","start":"` + secret +
		`","end":"10:00","items":[{"item":"o1","for":["` + secret + `","` + secret + `"]}],"` + secret + `":1}]}`
	_, err := CheckAgentStageOutput("generation", json.RawMessage(raw))
	var rejected *AgentOutputError
	if !errors.As(err, &rejected) || len(rejected.Violations) == 0 {
		t.Fatalf("error = %v, want violations", err)
	}
	encoded, marshalErr := json.Marshal(rejected.Violations)
	if marshalErr != nil {
		t.Fatal(marshalErr)
	}
	for _, text := range []string{err.Error(), string(encoded)} {
		if strings.Contains(text, secret) {
			t.Errorf("model text reached %s", text)
		}
	}
	if !strings.Contains(err.Error(), "/stops/0/start pattern") {
		t.Errorf("error %q does not locate the broken rule", err.Error())
	}
}

// FEAT-006-T03.1-AC-04: a stage without an output schema accepts nothing.
func TestCheckAgentStageOutputRefusesAnUnknownStage(t *testing.T) {
	got, err := CheckAgentStageOutput("confirmation", json.RawMessage(validDraft))
	var rejected *AgentOutputError
	if got != nil || err == nil || errors.As(err, &rejected) {
		t.Fatalf("output %q, error %v; want no output and a caller error", got, err)
	}
}

func references(prefix string, count int) string {
	values := make([]string, count)
	for i := range values {
		values[i] = `"` + prefix + strconv.Itoa(i+1) + `"`
	}
	return "[" + strings.Join(values, ",") + "]"
}
