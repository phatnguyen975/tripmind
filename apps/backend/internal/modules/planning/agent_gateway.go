package planning

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning/internal/toolschema"
)

// AgentToolCall is one call of a model tool round.
type AgentToolCall struct {
	Ref       string
	Name      string
	Arguments json.RawMessage
}

// AgentToolReply answers one call with a tool result or a safe rejection.
type AgentToolReply struct {
	Ref       string
	Name      string
	Content   json.RawMessage
	Rejection AgentToolRejection
}

// AgentToolScope is the authority of the admitted run. Arguments add nothing to it.
type AgentToolScope struct {
	RunID, SessionID, ActorID, Stage string
	CheckedReleaseID                 string
	CalendarPins                     []AgentCalendarPin
	ParticipantRefs                  []string
	CandidatePlaceIDs                []string
	Days                             []DayDocument
	StartingPlaceID                  string
}

// AgentToolHandler executes one tool for conforming arguments under the run's
// scope. It returns the tool's result, or resourceNotAllowed or
// evidenceUnavailable for what only it can judge.
type AgentToolHandler func(context.Context, AgentToolScope, json.RawMessage) (json.RawMessage, AgentToolRejection, error)

// ErrAgentToolFailed reports a handler that could not answer. The handler's
// own error is not carried because it may quote private data.
var ErrAgentToolFailed = errors.New("an agent tool failed")

// AgentToolFailureCause says why a handler could not answer, without the text
// of its error or of its answer.
type AgentToolFailureCause string

const (
	AgentToolNotConfigured AgentToolFailureCause = "notConfigured"
	AgentToolHandlerFailed AgentToolFailureCause = "handlerFailed"
	AgentToolInvalidResult AgentToolFailureCause = "invalidResult"
	AgentToolNoAnswer      AgentToolFailureCause = "noAnswer"
)

// AgentToolError reports a failed handler. It matches ErrAgentToolFailed.
// Violations locate where a result breaks its schema; result objects are
// closed, so a location names only declared fields and array indexes.
type AgentToolError struct {
	RunID      string
	Tool       string
	Cause      AgentToolFailureCause
	Violations []AgentSchemaViolation
}

func (e *AgentToolError) Error() string {
	text := ErrAgentToolFailed.Error() + ": " + e.Tool + ": " + string(e.Cause)
	if len(e.Violations) == 0 {
		return text
	}
	return text + ": " + brokenRules(e.Violations)
}

func (e *AgentToolError) Unwrap() error { return ErrAgentToolFailed }

// errAgentToolNotConfigured marks a handler that lacks one of its sources.
var errAgentToolNotConfigured = errors.New("is not configured")

// agentRejectionMessages is everything the model is told about a rejection.
var agentRejectionMessages = map[AgentToolRejection]string{
	AgentToolUnknown:             "There is no such tool.",
	AgentToolNotAllowed:          "This tool is not available in this stage.",
	AgentToolInvalidArguments:    "The arguments do not match the tool's schema.",
	AgentToolResourceNotAllowed:  "A requested item is not available to this trip.",
	AgentToolEvidenceUnavailable: "The required evidence is unavailable.",
}

// AgentToolGateway is the only way a stage runs tools. It charges every call
// through the stage's accounting boundary.
type AgentToolGateway struct {
	Handlers map[string]AgentToolHandler
	// Window is the processing time requested for one dispatch.
	Window time.Duration
}

// RunRound executes one model tool round and returns a reply for every call in
// the given order. It reserves the whole round first, and returns no replies
// with an error, so that a stage cannot continue an incomplete round.
func (g AgentToolGateway) RunRound(ctx context.Context, stage AgentStage, advertisesChecks bool, calls []AgentToolCall) ([]AgentToolReply, error) {
	return g.runRound(ctx, stage, advertisesChecks, "model", calls)
}

// RunBackendRound executes one complete optional tool round on the backend's
// behalf, through the same accounting and validation boundary as model calls.
func (g AgentToolGateway) RunBackendRound(ctx context.Context, stage AgentStage, calls []AgentToolCall) ([]AgentToolReply, error) {
	return g.runRound(ctx, stage, false, "backend", calls)
}

func (g AgentToolGateway) runRound(ctx context.Context, stage AgentStage, advertisesChecks bool,
	origin string, calls []AgentToolCall,
) ([]AgentToolReply, error) {
	refs := map[string]bool{}
	for _, call := range calls {
		if call.Ref != "" {
			refs[call.Ref] = true
		}
	}
	if len(calls) == 0 || len(refs) != len(calls) {
		return nil, errors.New("an agent tool round needs calls with distinct references")
	}
	request := AgentDispatchRequest{Operation: AgentOptionalToolBatch, BatchSize: len(calls), Window: g.Window}
	return g.dispatch(ctx, stage, request, origin, advertisesChecks, calls)
}

// RunCheck executes one of the mandatory checks of a drafting stage on the
// backend's behalf, against the allowance held back for it.
func (g AgentToolGateway) RunCheck(ctx context.Context, stage AgentStage, name string, draft json.RawMessage) (AgentToolReply, error) {
	request := AgentDispatchRequest{Window: g.Window}
	switch name {
	case "compute_cost":
		request.Operation = AgentCostCheck
	case "validate_plan":
		request.Operation = AgentValidationCheck
	}
	if request.Operation == 0 || !slices.Contains(AgentStageTools(stage.Claim.Stage, true), name) {
		return AgentToolReply{}, fmt.Errorf("agent stage %q has no mandatory check %q", stage.Claim.Stage, name)
	}
	replies, err := g.dispatch(ctx, stage, request, "backend", true, []AgentToolCall{{Name: name, Arguments: draft}})
	if err != nil {
		return AgentToolReply{}, err
	}
	return replies[0], nil
}

func (g AgentToolGateway) dispatch(ctx context.Context, stage AgentStage, request AgentDispatchRequest,
	origin string, advertisesChecks bool, calls []AgentToolCall,
) ([]AgentToolReply, error) {
	replies := make([]AgentToolReply, len(calls))
	for i, call := range calls {
		replies[i] = AgentToolReply{Ref: call.Ref, Name: call.Name,
			Rejection: CheckAgentToolCall(stage.Claim.Stage, advertisesChecks, call.Name, call.Arguments)}
		if replies[i].Rejection == "" && g.Handlers[call.Name] == nil {
			return nil, fmt.Errorf("agent tool %q has no handler", call.Name)
		}
	}
	err := stage.DispatchObserved(ctx, request, func(ctx context.Context) ([]AgentAttemptReport, error) {
		// Every reserved attempt is reported, including those after a failure.
		reports := make([]AgentAttemptReport, len(calls))
		var failure error
		for i, call := range calls {
			reply, outcome := &replies[i], AgentAttemptRejected
			if reply.Rejection == "" {
				if failure == nil {
					reply.Content, reply.Rejection, failure = g.handle(ctx, agentToolScope(stage), call)
				}
				switch {
				case failure != nil || reply.Rejection == AgentToolEvidenceUnavailable:
					outcome = AgentAttemptFailed
				case reply.Rejection == "":
					outcome = AgentAttemptSucceeded
				}
			}
			if reply.Rejection != "" {
				reply.Content = agentRejectionContent(reply.Rejection)
			}
			valid := argumentsConform(call.Name, call.Arguments)
			evidence := AgentAttemptEvidence{Tool: call.Name, Origin: origin, ArgumentsValid: &valid}
			if call.Name == "validate_plan" && outcome == AgentAttemptSucceeded {
				evidence.Violations = extractValidationEvidence(call.Arguments, reply.Content)
			}
			reports[i] = AgentAttemptReport{Outcome: outcome, OriginalArguments: call.Arguments,
				Evidence: evidence}
		}
		return reports, failure
	})
	if err != nil {
		return nil, err
	}
	return replies, nil
}

func extractValidationEvidence(arguments, content json.RawMessage) []AgentEvidenceViolation {
	var result struct {
		Violations []struct {
			Code      string `json:"code"`
			Date      string `json:"date"`
			StopIndex *int   `json:"stopIndex"`
		} `json:"violations"`
	}
	if len(content) == 0 || json.Unmarshal(content, &result) != nil || len(result.Violations) == 0 {
		return nil
	}
	var draft struct {
		Stops []struct {
			Place string `json:"place"`
		} `json:"stops"`
	}
	_ = json.Unmarshal(arguments, &draft)

	out := make([]AgentEvidenceViolation, 0, len(result.Violations))
	for _, v := range result.Violations {
		item := AgentEvidenceViolation{Code: v.Code, Date: v.Date}
		if v.StopIndex != nil && *v.StopIndex >= 0 && *v.StopIndex < len(draft.Stops) {
			item.PlaceID = draft.Stops[*v.StopIndex].Place
		}
		out = append(out, item)
	}
	return out
}

// handle runs a handler and accepts only what its tool may return.
func (g AgentToolGateway) handle(ctx context.Context, scope AgentToolScope, call AgentToolCall) (json.RawMessage, AgentToolRejection, error) {
	content, rejection, err := g.Handlers[call.Name](ctx, scope, call.Arguments)
	judged := rejection == AgentToolResourceNotAllowed || rejection == AgentToolEvidenceUnavailable
	switch {
	case ctx.Err() != nil:
		return nil, "", ctx.Err()
	case err == nil && judged:
		return nil, rejection, nil
	}
	failed := &AgentToolError{RunID: scope.RunID, Tool: call.Name, Cause: AgentToolNoAnswer}
	switch {
	case errors.Is(err, errAgentToolNotConfigured):
		failed.Cause = AgentToolNotConfigured
	case err != nil:
		failed.Cause = AgentToolHandlerFailed
	case rejection == "" && len(content) > 0:
		failed.Violations = toolschema.Validate(toolschema.ToolResults, call.Name, content)
		if failed.Violations == nil {
			return content, "", nil
		}
		failed.Cause = AgentToolInvalidResult
	}
	return nil, "", failed
}

func agentRejectionContent(code AgentToolRejection) json.RawMessage {
	// A struct of two strings always marshals.
	content, _ := json.Marshal(struct {
		Code    AgentToolRejection `json:"code"`
		Message string             `json:"message"`
	}{code, agentRejectionMessages[code]})
	return content
}

// agentToolScope copies the run's authority so a handler cannot change it.
func agentToolScope(stage AgentStage) AgentToolScope {
	scope := AgentToolScope{
		RunID: stage.Claim.RunID, SessionID: stage.Claim.SessionID, ActorID: stage.Claim.ActorID, Stage: stage.Claim.Stage,
		CheckedReleaseID: stage.Input.CheckedReleaseID, CalendarPins: slices.Clone(stage.Input.CalendarPins),
		ParticipantRefs: slices.Clone(stage.Input.ParticipantRefs), Days: slices.Clone(stage.Input.Days),
		StartingPlaceID: stage.Input.StartingPlaceID,
	}
	if stage.Input.Selection != nil {
		scope.CandidatePlaceIDs = slices.Clone(stage.Input.Selection.AllowedPlaceIDs)
	}
	return scope
}
