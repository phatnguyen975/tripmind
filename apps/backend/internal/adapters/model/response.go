package model

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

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

// providerError is the part of an error body that classifies a refusal.
type providerError struct {
	Error struct {
		Code    json.RawMessage `json:"code"`
		Message string          `json:"message"`
		Details []struct {
			RetryDelay string `json:"retryDelay"`
			Violations []struct {
				QuotaID string `json:"quotaId"`
			} `json:"violations"`
		} `json:"details"`
	} `json:"error"`
}

// refusal classifies a response other than success without keeping its text.
func refusal(status int, header http.Header, body []byte) error {
	switch status {
	case http.StatusPaymentRequired:
		return &planning.AgentModelError{Failure: planning.AgentProviderSpendCapReached}
	case http.StatusTooManyRequests:
	default:
		return unavailable()
	}
	wait := retryAfter(header)
	daily := false
	for _, reported := range providerErrors(body) {
		if strings.Contains(strings.ToLower(reported.Error.Message), "spending cap") {
			return &planning.AgentModelError{Failure: planning.AgentProviderSpendCapReached}
		}
		daily = daily || string(reported.Error.Code) == `"quota_exceeded"`
		for _, detail := range reported.Error.Details {
			if delay, err := time.ParseDuration(detail.RetryDelay); err == nil {
				wait = max(wait, delay)
			}
			for _, violation := range detail.Violations {
				daily = daily || strings.Contains(violation.QuotaID, "PerDay")
			}
		}
	}
	if daily {
		return &planning.AgentModelError{Failure: planning.AgentProviderQuotaExhausted}
	}
	return &planning.AgentModelError{Failure: planning.AgentProviderThrottled, RetryAfter: wait}
}

// providerErrors accepts one error object or a list of them.
func providerErrors(body []byte) []providerError {
	var list []providerError
	if json.Unmarshal(body, &list) == nil {
		return list
	}
	var one providerError
	if json.Unmarshal(body, &one) != nil {
		return nil
	}
	return []providerError{one}
}

// retryAfter reads the header as seconds or as a date, and as no wait when it
// is neither.
func retryAfter(header http.Header) time.Duration {
	value := header.Get("Retry-After")
	if seconds, err := strconv.Atoi(value); err == nil {
		return max(time.Duration(seconds)*time.Second, 0)
	}
	if at, err := http.ParseTime(value); err == nil {
		return max(time.Until(at), 0)
	}
	return 0
}
