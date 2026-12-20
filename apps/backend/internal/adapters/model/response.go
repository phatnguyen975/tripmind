package model

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/phatnguyen975/tripmind/backend/internal/adapters/model/chat"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

type chatResponse struct {
	Choices []struct {
		FinishReason string          `json:"finish_reason"`
		Message      json.RawMessage `json:"message"`
	} `json:"choices"`
	Usage json.RawMessage `json:"usage"`
}

type assistantMessage struct {
	Content   json.RawMessage `json:"content"`
	ToolCalls []struct {
		ID       string `json:"id"`
		Type     string `json:"type"`
		Function struct {
			Name      string `json:"name"`
			Arguments string `json:"arguments"`
		} `json:"function"`
	} `json:"tool_calls"`
}

// parseTurn reads the first choice of a response. A response that was received
// but cannot be used is an invalid output, which still reports its usage.
func parseTurn(ctx context.Context, raw []byte) (planning.AgentModelTurn, error) {
	var response chatResponse
	if json.Unmarshal(raw, &response) != nil || len(response.Choices) == 0 {
		planning.AgentDebug(ctx, "model response missing usable choices")
		return planning.AgentModelTurn{}, unavailable()
	}
	invalid := planning.AgentModelTurn{InvalidOutput: true, Usage: usage(response.Usage)}
	choice := response.Choices[0]
	finish := "other"
	switch choice.FinishReason {
	case "stop", "tool_calls", "length", "content_filter":
		finish = choice.FinishReason
	}
	planning.AgentDebug(ctx, "model turn finished", slog.String("finish_reason", finish))
	var message assistantMessage
	if choice.FinishReason == "length" || choice.FinishReason == "content_filter" ||
		json.Unmarshal(choice.Message, &message) != nil {
		return invalid, nil
	}
	if len(message.ToolCalls) == 0 {
		var text string
		if json.Unmarshal(message.Content, &text) != nil || !json.Valid([]byte(text)) {
			planning.AgentDebug(ctx, "model content is not a JSON answer")
			return invalid, nil
		}
		return planning.AgentModelTurn{Output: json.RawMessage(text), Usage: invalid.Usage}, nil
	}
	turn := planning.AgentModelTurn{Usage: invalid.Usage, Continuation: choice.Message}
	refs := map[string]bool{}
	for _, call := range message.ToolCalls {
		// Replies are paired by reference, so each call needs its own.
		if call.ID == "" || refs[call.ID] || (call.Type != "" && call.Type != "function") {
			planning.AgentDebug(ctx, "model tool continuation is malformed")
			return invalid, nil
		}
		refs[call.ID] = true
		turn.Calls = append(turn.Calls, planning.AgentToolCall{
			Ref: call.ID, Name: call.Function.Name, Arguments: json.RawMessage(call.Function.Arguments),
		})
	}
	return turn, nil
}

// usage keeps each token count the provider states as a number.
func usage(raw json.RawMessage) planning.AgentAttemptEvidence {
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil {
		return planning.AgentAttemptEvidence{}
	}
	count := func(name string) *int64 {
		var value *int64
		if json.Unmarshal(fields[name], &value) != nil {
			return nil
		}
		return value
	}
	return planning.AgentAttemptEvidence{InputTokens: count("prompt_tokens"), OutputTokens: count("completion_tokens")}.Sanitized()
}

func unavailable() error {
	return &planning.AgentModelError{Failure: planning.AgentProviderUnavailable}
}

// refusal reports a response other than success as a planning model failure.
func refusal(status int, header http.Header, body []byte) error {
	switch kind, wait := chat.Classify(status, header, body); kind {
	case chat.SpendCapReached:
		return &planning.AgentModelError{Failure: planning.AgentProviderSpendCapReached}
	case chat.QuotaExhausted:
		return &planning.AgentModelError{Failure: planning.AgentProviderQuotaExhausted}
	case chat.Throttled:
		return &planning.AgentModelError{Failure: planning.AgentProviderThrottled, RetryAfter: wait}
	default:
		return unavailable()
	}
}
