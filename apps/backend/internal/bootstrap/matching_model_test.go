package bootstrap

import (
	"encoding/base64"
	"strings"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/adapters/model/matchingscorer"
	"github.com/phatnguyen975/tripmind/backend/internal/config"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/matching"
)

var matchingModelSettings = map[string]string{
	"MATCHING_MODEL_ENDPOINT": "https://models.example.test/chat/completions",
	"MATCHING_MODEL_ID":       "fake-matching-model",
	"MATCHING_MODEL_API_KEY":  "fake-matching-key",
}

// TestMatchingScorerFollowsTheDeployment covers FEAT-015-T02.2-AC-4: a
// configured model replaces the unavailable scorer.
func TestMatchingScorerFollowsTheDeployment(t *testing.T) {
	configured, _, err := matchingScorer(settings(matchingModelSettings))
	if _, ok := configured.(*matchingscorer.Scorer); err != nil || !ok {
		t.Errorf("configured scorer = %T, %v; want the model adapter", configured, err)
	}
	unconfigured, _, err := matchingScorer(settings(map[string]string{}))
	if _, ok := unconfigured.(matching.UnavailableScorer); err != nil || !ok {
		t.Errorf("unconfigured scorer = %T, %v; want UnavailableScorer", unconfigured, err)
	}
}

// TestPartialMatchingModelStopsStartup covers FEAT-015-T02.2-AC-4 through route
// preparation, which runs before PostgreSQL is opened.
func TestPartialMatchingModelStopsStartup(t *testing.T) {
	key := func(value string) string { return base64.StdEncoding.EncodeToString([]byte(strings.Repeat(value, 32))) }
	values := map[string]string{
		"ACCESS_TOKEN_SIGNING_KEY":     key("a"),
		"REGISTRATION_REF_SIGNING_KEY": key("b"),
		"ACTIVATION_CODE_DIGEST_KEY":   key("c"),
		"GOOGLE_CLIENT_ID":             "contract-client.apps.googleusercontent.com",
		"EMAIL_PROVIDER":               "mailpit",
		"EMAIL_FROM":                   "TripMind <no-reply@example.test>",
		"MAILPIT_SMTP_ADDR":            "127.0.0.1:1025",
	}
	get := config.Settings(func(name string) string { return values[name] })
	if _, err := prepareRouteGroups(get, "https://tripmind.example.test"); err != nil {
		t.Fatalf("base settings: %v", err)
	}
	values["MATCHING_MODEL_ENDPOINT"] = matchingModelSettings["MATCHING_MODEL_ENDPOINT"]
	values["MATCHING_MODEL_ID"] = matchingModelSettings["MATCHING_MODEL_ID"]
	_, err := prepareRouteGroups(get, "https://tripmind.example.test")
	if err == nil || !strings.Contains(err.Error(), "MATCHING_MODEL_API_KEY") {
		t.Fatalf("startup error = %v; want one naming MATCHING_MODEL_API_KEY", err)
	}
}
