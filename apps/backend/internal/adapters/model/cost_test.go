package model_test

import (
	"context"
	"math/big"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/adapters/model"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

func rat(value string) *big.Rat {
	r, _ := new(big.Rat).SetString(value)
	return r
}

func pricedTurn(t *testing.T, prices *model.Prices, usage string) planning.AgentAttemptEvidence {
	t.Helper()
	p := newProvider(t, reply{body: `{"choices":[{"finish_reason":"stop","message":{"content":"{}"}}],"usage":` + usage + `}`})
	client, err := model.NewClient(model.Config{Profile: bundle(p.server.URL), APIKey: apiKey, Prices: prices})
	if err != nil {
		t.Fatal(err)
	}
	turn, err := client.Turn(context.Background(), proposalRequest(p.server.URL))
	if err != nil {
		t.Fatal(err)
	}
	return turn.Usage
}

func shownCount(value *int64) any {
	if value == nil {
		return "absent"
	}
	return *value
}

// FEAT-013-T02.3-AC-1, AC-2 and AC-3
func TestTurnPricesTheCall(t *testing.T) {
	withCache := &model.Prices{Input: rat("0.30"), Output: rat("2.50"), CachedInput: rat("0.075")}
	baseOnly := &model.Prices{Input: rat("0.30"), Output: rat("2.50")}
	const reported = `{"prompt_tokens":1000000,"completion_tokens":500000,"prompt_tokens_details":{"cached_tokens":200000}}`
	for _, tc := range []struct {
		name                         string
		prices                       *model.Prices
		usage                        string
		input, output, cached, costs any
	}{
		// 800,000 × 0.30 + 200,000 × 0.075 + 500,000 × 2.50 micro-USD.
		{"cached price", withCache, reported, int64(1000000), int64(500000), int64(200000), int64(1505000)},
		{"cached at input price", baseOnly, reported, int64(1000000), int64(500000), int64(200000), int64(1550000)},
		{"half rounds up", &model.Prices{Input: rat("0.5"), Output: rat("0")},
			`{"prompt_tokens":3,"completion_tokens":0}`, int64(3), int64(0), "absent", int64(2)},
		{"below half rounds down", &model.Prices{Input: rat("0.4999"), Output: rat("0")},
			`{"prompt_tokens":1,"completion_tokens":0}`, int64(1), int64(0), "absent", int64(0)},
		{"no cache report", withCache, `{"prompt_tokens":1000,"completion_tokens":10}`, int64(1000), int64(10), "absent", int64(325)},
		{"no prices", nil, reported, int64(1000000), int64(500000), int64(200000), "absent"},
		{"no completion count", withCache, `{"prompt_tokens":1000}`, int64(1000), "absent", "absent", "absent"},
		{"completion not a number", withCache, `{"prompt_tokens":1000,"completion_tokens":"10"}`, int64(1000), "absent", "absent", "absent"},
		{"cached not a number", withCache, `{"prompt_tokens":1000,"completion_tokens":10,"prompt_tokens_details":{"cached_tokens":"5"}}`,
			int64(1000), int64(10), "absent", "absent"},
		{"more cached than prompt", withCache, `{"prompt_tokens":10,"completion_tokens":10,"prompt_tokens_details":{"cached_tokens":11}}`,
			int64(10), int64(10), int64(11), "absent"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := pricedTurn(t, tc.prices, tc.usage)
			if shownCount(got.InputTokens) != tc.input || shownCount(got.OutputTokens) != tc.output ||
				shownCount(got.CacheReadTokens) != tc.cached || shownCount(got.CostMicros) != tc.costs {
				t.Fatalf("usage = input %v, output %v, cached %v, cost %v; want %v, %v, %v, %v",
					shownCount(got.InputTokens), shownCount(got.OutputTokens), shownCount(got.CacheReadTokens), shownCount(got.CostMicros),
					tc.input, tc.output, tc.cached, tc.costs)
			}
		})
	}
}
