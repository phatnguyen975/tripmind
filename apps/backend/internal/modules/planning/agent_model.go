package planning

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning/internal/toolschema"
)

// AgentModelRequest is one model turn of a stage: the stage's instructions, its
// scoped input and the tool rounds already run in it.
type AgentModelRequest struct {
	Profile          AgentExecutionProfile
	Stage            string
	AdvertisesChecks bool
	ToolsDisabled    bool
	Instructions     string
	Input            string
	Rounds           []AgentModelRound
	// ProposalTravelers defines the order of scores in the provider's compact proposal.
	ProposalTravelers []string
}

// AgentModelRound is a turn that asked for tools and the gateway's replies to it.
type AgentModelRound struct {
	Turn    AgentModelTurn
	Replies []AgentToolReply
}

// AgentModelTurn is one complete model response. It either asks for tools or
// carries the stage's output, which still needs local validation.
type AgentModelTurn struct {
	Calls  []AgentToolCall
	Output json.RawMessage
	// InvalidOutput reports a response with neither usable calls nor JSON output.
	InvalidOutput bool
	// Usage holds the attempt's token counts; nil means the provider did not say.
	Usage AgentAttemptEvidence
	// Continuation is what the provider needs back to continue the turn. It
	// stays in the current stage and is never stored, logged or reported.
	Continuation json.RawMessage
}

// AgentModelError is a provider failure without any provider text.
type AgentModelError struct {
	Failure AgentProviderFailure
	// RetryAfter is the wait the provider directed for a throttled request.
	RetryAfter time.Duration
}

var agentProviderFailures = map[AgentProviderFailure]string{
	AgentProviderThrottled:       "throttled",
	AgentProviderQuotaExhausted:  "quota exhausted",
	AgentProviderSpendCapReached: "spending cap reached",
	AgentProviderUnavailable:     "unavailable",
}

// EvidenceName is the failure's bounded name in run evidence.
func (f AgentProviderFailure) EvidenceName() string {
	switch f {
	case AgentProviderThrottled:
		return "throttled"
	case AgentProviderQuotaExhausted:
		return "quota_exhausted"
	case AgentProviderSpendCapReached:
		return "spend_cap_reached"
	case AgentProviderUnavailable:
		return "unavailable"
	default:
		return ""
	}
}

func (e *AgentModelError) Error() string {
	return "model provider failure: " + agentProviderFailures[e.Failure]
}

// AgentToolDeclaration describes one tool to a model.
type AgentToolDeclaration struct {
	Name        string
	Description string
	Parameters  json.RawMessage
}

// agentToolDescriptions tells a model what each tool answers.
var agentToolDescriptions = map[string]string{
	"get_profile":     "Read the interests and visited places of selected travelers.",
	"search_places":   "Find eligible places in the checked release.",
	"get_menu":        "Read the checked priced options of places.",
	"get_travel_time": "Read directed motorbike travel times between places.",
	"get_weather":     "Read hourly rain chance and public holidays for trip dates.",
	"compute_cost":    "Calculate each traveler's estimated spending for a draft.",
	"validate_plan":   "Check a draft against opening hours, travel time and budgets.",
}

// AgentToolDeclarations describes the tools a model may call in a stage, with
// self-contained argument schemas.
func AgentToolDeclarations(stage string, advertisesChecks bool) ([]AgentToolDeclaration, error) {
	names := AgentStageTools(stage, advertisesChecks)
	if names == nil {
		return nil, fmt.Errorf("agent stage %q has no tools", stage)
	}
	declarations := make([]AgentToolDeclaration, len(names))
	for i, name := range names {
		parameters, err := toolschema.Inline(toolschema.ToolArguments, name)
		if err != nil {
			return nil, err
		}
		declarations[i] = AgentToolDeclaration{Name: name, Description: agentToolDescriptions[name], Parameters: parameters}
	}
	return declarations, nil
}

// AgentStageOutputSchema returns the name and the self-contained schema of the
// output of a stage.
func AgentStageOutputSchema(stage string) (string, json.RawMessage, error) {
	definition, err := agentOutputDefinition(stage)
	if err != nil {
		return "", nil, err
	}
	schema, err := toolschema.Inline(toolschema.StageOutput, definition)
	if err != nil {
		return "", nil, err
	}
	return definition, schema, nil
}
