package model

import (
	"context"
	"encoding/json"
	"log/slog"
	"math/big"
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
func parseTurn(ctx context.Context, raw []byte, prices *Prices) (planning.AgentModelTurn, error) {
	var response chatResponse
	if json.Unmarshal(raw, &response) != nil || len(response.Choices) == 0 {
		planning.AgentDebug(ctx, "model response missing usable choices")
		return planning.AgentModelTurn{}, unavailable()
	}
	invalid := planning.AgentModelTurn{InvalidOutput: true, Usage: usage(response.Usage, prices)}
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

// usage keeps each token count the provider states as a number, including
// cached prompt tokens when reported, and prices the call when it can.
func usage(raw json.RawMessage, prices *Prices) planning.AgentAttemptEvidence {
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil {
		return planning.AgentAttemptEvidence{}
	}
	count := func(fields map[string]json.RawMessage, name string) (*int64, bool) {
		value, stated := fields[name]
		if !stated {
			return nil, true
		}
		var number *int64
		if json.Unmarshal(value, &number) != nil {
			return nil, false
		}
		return number, true
	}
	var details map[string]json.RawMessage
	_ = json.Unmarshal(fields["prompt_tokens_details"], &details)
	input, _ := count(fields, "prompt_tokens")
	output, _ := count(fields, "completion_tokens")
	cached, cacheReadable := count(details, "cached_tokens")
	evidence := planning.AgentAttemptEvidence{InputTokens: input, OutputTokens: output, CacheReadTokens: cached}.Sanitized()
	if cacheReadable && (cached == nil || evidence.CacheReadTokens != nil) {
		evidence.CostMicros = costMicros(prices, evidence.InputTokens, evidence.OutputTokens, evidence.CacheReadTokens)
	}
	return evidence
}

// costMicros prices a call in whole micro-USD, rounding half up. Tokens times
// USD per million tokens is micro-USD. It returns nil when a price or a token
// count is missing, so an unknown cost is never shown as zero.
func costMicros(prices *Prices, input, output, cached *int64) *int64 {
	if prices == nil || prices.Input == nil || prices.Output == nil || input == nil || output == nil {
		return nil
	}
	var cachedTokens int64
	if cached != nil {
		cachedTokens = *cached
	}
	if cachedTokens > *input {
		return nil
	}
	cachedPrice := prices.CachedInput
	if cachedPrice == nil {
		cachedPrice = prices.Input
	}
	total := new(big.Rat)
	for _, part := range []struct {
		tokens int64
		price  *big.Rat
	}{{*input - cachedTokens, prices.Input}, {cachedTokens, cachedPrice}, {*output, prices.Output}} {
		total.Add(total, new(big.Rat).Mul(new(big.Rat).SetInt64(part.tokens), part.price))
	}
	// floor(total + 1/2) for a non-negative total.
	rounded := new(big.Int).Quo(
		new(big.Int).Add(new(big.Int).Mul(total.Num(), big.NewInt(2)), total.Denom()),
		new(big.Int).Mul(total.Denom(), big.NewInt(2)))
	if !rounded.IsInt64() {
		return nil
	}
	micros := rounded.Int64()
	return &micros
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
