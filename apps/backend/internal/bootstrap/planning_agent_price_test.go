package bootstrap

import (
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/config"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// FEAT-013-T02.3-AC-1: the configured prices reach the model adapter.
func TestPlanningAgentModelPricesCallsWithConfiguredPrices(t *testing.T) {
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"choices":[{"finish_reason":"stop","message":{"content":"{}"}}],`+
			`"usage":{"prompt_tokens":1000,"completion_tokens":10}}`)
	}))
	t.Cleanup(provider.Close)
	settings := config.AgentModelConfig{
		ProfileVersion: "bundle-1", Endpoint: provider.URL + "/chat/completions", Model: "fake-model", APIKey: "fake-key",
		Prices: &config.AgentModelPrices{Input: big.NewRat(3, 10), Output: big.NewRat(5, 2)},
	}
	client, stages, err := PlanningAgentModel(settings, "prompts-1")
	if err != nil {
		t.Fatal(err)
	}
	profile, err := client.ResolveProfile(t.Context(), stages.ProfileVersion)
	if err != nil {
		t.Fatal(err)
	}
	turn, err := client.Turn(t.Context(), planning.AgentModelRequest{Profile: profile, Stage: "proposal",
		Instructions: "Propose places.", Input: `{"travelers":["m1"]}`})
	if err != nil {
		t.Fatal(err)
	}
	if turn.Usage.CostMicros == nil || *turn.Usage.CostMicros != 325 {
		t.Fatalf("cost = %v, want 325 micro-USD", turn.Usage.CostMicros)
	}
}
