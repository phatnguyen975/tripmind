package config

import (
	"strings"
	"testing"
)

// FEAT-013-T02.4-AC-3: the cap setting.
func TestAgentSpendCap(t *testing.T) {
	const (
		amount = "AGENT_MODEL_SPEND_CAP_USD"
		period = "AGENT_MODEL_SPEND_CAP_PERIOD"
	)
	for _, tc := range []struct {
		name     string
		values   map[string]string
		want     *AgentSpendCap
		errorKey string
	}{
		{name: "no cap", values: map[string]string{}},
		{name: "monthly cap", values: map[string]string{amount: " 100 ", period: "month"},
			want: &AgentSpendCap{Micros: 100_000_000, Period: "month"}},
		{name: "daily cap in cents", values: map[string]string{amount: "2.75", period: " day "},
			want: &AgentSpendCap{Micros: 2_750_000, Period: "day"}},
		{name: "micro-USD cap", values: map[string]string{amount: "0.000001", period: "day"},
			want: &AgentSpendCap{Micros: 1, Period: "day"}},
		{name: "only amount", values: map[string]string{amount: "100"}, errorKey: period},
		{name: "only period", values: map[string]string{period: "month"}, errorKey: amount},
		{name: "weekly period", values: map[string]string{amount: "100", period: "week"}, errorKey: period},
		{name: "upper-case period", values: map[string]string{amount: "100", period: "MONTH"}, errorKey: period},
		{name: "zero amount", values: map[string]string{amount: "0", period: "month"}, errorKey: amount},
		{name: "negative amount", values: map[string]string{amount: "-5", period: "month"}, errorKey: amount},
		{name: "exponent amount", values: map[string]string{amount: "1e2", period: "month"}, errorKey: amount},
		{name: "below a micro-USD", values: map[string]string{amount: "0.0000001", period: "month"}, errorKey: amount},
		{name: "beyond int64 micro-USD", values: map[string]string{amount: "9223372036855", period: "month"}, errorKey: amount},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := agentModelSettings(tc.values).AgentSpendCap()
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
			if (got == nil) != (tc.want == nil) || (got != nil && *got != *tc.want) {
				t.Fatalf("cap = %+v, want %+v", got, tc.want)
			}
		})
	}
}
