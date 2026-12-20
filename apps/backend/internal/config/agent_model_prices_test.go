package config

import (
	"math/big"
	"strings"
	"testing"
)

func price(value string) *big.Rat {
	r, _ := new(big.Rat).SetString(value)
	return r
}

func samePrice(got, want *big.Rat) bool {
	return (got == nil) == (want == nil) && (got == nil || got.Cmp(want) == 0)
}

// FEAT-013-T02.3-AC-4 and the configured prices it accepts.
func TestAgentModelPrices(t *testing.T) {
	const (
		input  = "AGENT_MODEL_PRICE_INPUT_USD_PER_MTOK"
		output = "AGENT_MODEL_PRICE_OUTPUT_USD_PER_MTOK"
		cached = "AGENT_MODEL_PRICE_CACHED_INPUT_USD_PER_MTOK"
	)
	for _, tc := range []struct {
		name     string
		values   map[string]string
		want     *AgentModelPrices
		errorKey string
	}{
		{name: "no prices", values: map[string]string{}},
		{name: "base prices", values: map[string]string{input: "0.30", output: " 2.5 "},
			want: &AgentModelPrices{Input: price("0.30"), Output: price("2.5")}},
		{name: "free tier", values: map[string]string{input: "0", output: "0"},
			want: &AgentModelPrices{Input: price("0"), Output: price("0")}},
		{name: "cached price", values: map[string]string{input: "0.30", output: "2.50", cached: "0.075"},
			want: &AgentModelPrices{Input: price("0.30"), Output: price("2.50"), CachedInput: price("0.075")}},
		{name: "negative input", values: map[string]string{input: "-0.30", output: "2.50"}, errorKey: input},
		{name: "exponent output", values: map[string]string{input: "0.30", output: "25e-1"}, errorKey: output},
		{name: "fraction cached", values: map[string]string{input: "0.30", output: "2.50", cached: "3/40"}, errorKey: cached},
		{name: "word output", values: map[string]string{input: "0.30", output: "cheap"}, errorKey: output},
		{name: "bare point", values: map[string]string{input: ".5", output: "2.50"}, errorKey: input},
		{name: "only input", values: map[string]string{input: "0.30"}, errorKey: output},
		{name: "only output", values: map[string]string{output: "2.50"}, errorKey: input},
		{name: "cached without base prices", values: map[string]string{cached: "0.075"}, errorKey: cached},
		{name: "cached with one base price", values: map[string]string{input: "0.30", cached: "0.075"}, errorKey: "AGENT_MODEL_PRICE"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := agentModelSettings(tc.values).AgentModel()
			if tc.errorKey != "" {
				if err == nil || !strings.Contains(err.Error(), tc.errorKey) {
					t.Fatalf("error = %v, want one naming %s", err, tc.errorKey)
				}
				for _, value := range tc.values {
					if strings.Contains(err.Error(), strings.TrimSpace(value)) {
						t.Fatalf("error %q quotes a setting value", err)
					}
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if (got.Prices == nil) != (tc.want == nil) || (got.Prices != nil && (!samePrice(got.Prices.Input, tc.want.Input) ||
				!samePrice(got.Prices.Output, tc.want.Output) || !samePrice(got.Prices.CachedInput, tc.want.CachedInput))) {
				t.Fatalf("prices = %+v, want %+v", got.Prices, tc.want)
			}
		})
	}
}
