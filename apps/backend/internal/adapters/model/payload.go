package model

import (
	"bytes"
	"encoding/json"
	"errors"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

type chatRequest struct {
	Model          string         `json:"model"`
	Stream         bool           `json:"stream"`
	Messages       []any          `json:"messages"`
	Tools          []tool         `json:"tools"`
	ResponseFormat responseFormat `json:"response_format"`
}

type textMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type toolMessage struct {
	Role       string `json:"role"`
	ToolCallID string `json:"tool_call_id"`
	Name       string `json:"name"`
	Content    string `json:"content"`
}

type tool struct {
	Type     string   `json:"type"`
	Function function `json:"function"`
}

type function struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"`
}

// responseFormat asks for a JSON object. A Gemini endpoint refuses a JSON
// schema together with declared tools, and every stage declares tools, so the
// schema is stated in the instructions instead.
type responseFormat struct {
	Type string `json:"type"`
}

// OutputSchemaLead introduces the stage's output schema after the
// instructions.
const OutputSchemaLead = "Answer with one JSON object, without markup, that conforms to this JSON Schema:"

// payload builds the body of one turn. It declares only the stage's functions,
// so no tool of the provider is ever enabled.
func payload(request planning.AgentModelRequest) ([]byte, error) {
	var declarations []planning.AgentToolDeclaration
	if !request.ToolsDisabled {
		var err error
		declarations, err = planning.AgentToolDeclarations(request.Stage, request.AdvertisesChecks)
		if err != nil {
			return nil, err
		}
	}
	_, schema, err := planning.AgentStageOutputSchema(request.Stage)
	if err != nil {
		return nil, err
	}
	output, err := project(schema)
	if err != nil {
		return nil, err
	}
	if len(request.ProposalTravelers) > 0 {
		output = compactProposalSchema(output, len(request.ProposalTravelers))
		request.Instructions += "\nFor each candidate, list scores and reasonIndexes in travelers order. Both arrays have one entry per traveler. Each reasonIndexes entry points to a rationale, starting at 0. Reuse one short sentence for each shared category-to-interest match. For weak matches, give a short category-based reason. Keep all digits and IDs out of rationales, including numbers copied from interests or descriptions. Return compact JSON."
	}
	stated, err := json.Marshal(output)
	if err != nil {
		return nil, err
	}
	body := chatRequest{
		Model: request.Profile.Model,
		Messages: []any{
			textMessage{Role: "system", Content: request.Instructions + "\n\n" + OutputSchemaLead + "\n" + string(stated)},
			textMessage{Role: "user", Content: request.Input},
		},
		ResponseFormat: responseFormat{Type: "json_object"},
	}
	for _, declaration := range declarations {
		parameters, err := project(declaration.Parameters)
		if err != nil {
			return nil, err
		}
		// Function parameters must be an object even when they are alternatives.
		parameters["type"] = "object"
		body.Tools = append(body.Tools, tool{Type: "function", Function: function{
			Name: declaration.Name, Description: declaration.Description, Parameters: parameters,
		}})
	}
	for _, round := range request.Rounds {
		messages, err := roundMessages(round)
		if err != nil {
			return nil, err
		}
		body.Messages = append(body.Messages, messages...)
	}
	return json.Marshal(body)
}

// roundMessages returns the provider's own message as it was received, followed
// by one tool message per call. Tool results are only ever tool messages, so
// retrieved text cannot become an instruction.
func roundMessages(round planning.AgentModelRound) ([]any, error) {
	calls := round.Turn.Calls
	if len(calls) == 0 || len(round.Turn.Continuation) == 0 || len(round.Replies) != len(calls) {
		return nil, errors.New("a model tool round needs its message and one reply per call")
	}
	messages := []any{round.Turn.Continuation}
	for i, reply := range round.Replies {
		if reply.Ref != calls[i].Ref || !json.Valid(reply.Content) {
			return nil, errors.New("a model tool reply does not answer its call")
		}
		messages = append(messages, toolMessage{Role: "tool", ToolCallID: reply.Ref, Name: reply.Name, Content: string(reply.Content)})
	}
	return messages, nil
}

// project adapts a schema to the subset the endpoint declares: alternatives are
// anyOf. Local validation still holds each value to the pinned schema.
func project(schema json.RawMessage) (map[string]any, error) {
	var object map[string]any
	decoder := json.NewDecoder(bytes.NewReader(schema))
	decoder.UseNumber()
	if err := decoder.Decode(&object); err != nil {
		return nil, err
	}
	useAnyOf(object)
	return object, nil
}

func useAnyOf(node any) {
	switch node := node.(type) {
	case []any:
		for _, item := range node {
			useAnyOf(item)
		}
	case map[string]any:
		if alternatives, ok := node["oneOf"]; ok {
			node["anyOf"] = alternatives
			delete(node, "oneOf")
		}
		for _, value := range node {
			useAnyOf(value)
		}
	}
}
