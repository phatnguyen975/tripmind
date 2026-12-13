package planning

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning/internal/toolschema"
)

// AgentToolRejection is the safe code for a tool call that must not run.
type AgentToolRejection string

const (
	AgentToolUnknown          AgentToolRejection = "unknownTool"
	AgentToolNotAllowed       AgentToolRejection = "toolNotAllowed"
	AgentToolInvalidArguments AgentToolRejection = "invalidArguments"

	// Only a tool's handler can judge these two.
	AgentToolResourceNotAllowed  AgentToolRejection = "resourceNotAllowed"
	AgentToolEvidenceUnavailable AgentToolRejection = "evidenceUnavailable"
)

// agentTools is every tool of the gateway.
var agentTools = []string{"get_profile", "search_places", "get_menu", "get_travel_time", "get_weather", "compute_cost", "validate_plan"}

// AgentSchemaViolation locates one broken rule without quoting model text.
type AgentSchemaViolation = toolschema.Violation

// AgentOutputError reports model stage output that breaks its schema.
type AgentOutputError struct{ Violations []AgentSchemaViolation }

func (e *AgentOutputError) Error() string {
	return "agent stage output breaks its schema: " + brokenRules(e.Violations)
}

func brokenRules(violations []AgentSchemaViolation) string {
	broken := make([]string, len(violations))
	for i, violation := range violations {
		broken[i] = violation.Path + " " + violation.Rule
	}
	return strings.Join(broken, ", ")
}

// AgentToolSchemaRevision identifies the schemas that validate tool calls and
// stage output. An execution profile records it as its ToolSchemaRevision.
func AgentToolSchemaRevision() string { return toolschema.Revision() }

// AgentStageTools lists the tools a model may call in a stage. The cost and
// validation tools are listed only when the profile advertises them; the
// backend's own mandatory checks do not depend on this list.
func AgentStageTools(stage string, advertisesChecks bool) []string {
	switch stage {
	case "proposal":
		return []string{"get_profile", "search_places", "get_menu"}
	case "generation", "repair":
		tools := []string{"get_menu", "get_travel_time", "get_weather"}
		if advertisesChecks {
			tools = append(tools, "compute_cost", "validate_plan")
		}
		return tools
	}
	return nil
}

// CheckAgentToolCall judges a model's tool call by name, stage and arguments,
// in that order. An empty result means the call conforms; it does not grant
// access to anything the arguments refer to.
func CheckAgentToolCall(stage string, advertisesChecks bool, name string, arguments json.RawMessage) AgentToolRejection {
	switch {
	case !slices.Contains(agentTools, name):
		return AgentToolUnknown
	case !slices.Contains(AgentStageTools(stage, advertisesChecks), name):
		return AgentToolNotAllowed
	case !argumentsConform(name, arguments):
		return AgentToolInvalidArguments
	}
	return ""
}

// argumentsConform reports whether a call has the structure of the named tool,
// whatever a stage permits. No arguments conform to an unknown tool.
func argumentsConform(name string, arguments json.RawMessage) bool {
	return slices.Contains(agentTools, name) &&
		toolschema.Validate(toolschema.ToolArguments, name, arguments) == nil &&
		(name != "search_places" || !timeWithoutDate(arguments))
}

// timeWithoutDate applies the one argument rule the schema only describes.
func timeWithoutDate(arguments json.RawMessage) bool {
	var fields map[string]json.RawMessage
	if json.Unmarshal(arguments, &fields) != nil {
		return true
	}
	_, hasTime := fields["time"]
	_, hasDate := fields["date"]
	return hasTime && !hasDate
}

// CheckAgentStageOutput returns the output of a stage only when it conforms to
// the stage's schema, so that nothing downstream sees rejected output. A broken
// rule is reported as an *AgentOutputError.
func CheckAgentStageOutput(stage string, raw json.RawMessage) (json.RawMessage, error) {
	definition, err := agentOutputDefinition(stage)
	if err != nil {
		return nil, err
	}
	if violations := toolschema.Validate(toolschema.StageOutput, definition, raw); violations != nil {
		return nil, &AgentOutputError{Violations: violations}
	}
	return raw, nil
}

// agentOutputDefinition names the schema of what a stage returns.
func agentOutputDefinition(stage string) (string, error) {
	switch stage {
	case "proposal":
		return "proposal", nil
	case "generation", "repair":
		return "draft", nil
	}
	return "", fmt.Errorf("agent stage %q has no output schema", stage)
}
