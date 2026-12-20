package config

import (
	"errors"
	"strconv"
	"strings"
	"time"
)

const (
	defaultMatchingModelTimeout     = 10 * time.Second
	defaultMatchingModelMaxInFlight = 4
)

// MatchingModelConfig locates and bounds the hosted model that scores
// companion matches. It shares no setting with the Agent Mode model.
type MatchingModelConfig struct {
	Endpoint    string
	Model       string
	APIKey      string
	Timeout     time.Duration
	MaxInFlight int
}

// MatchingModel reads the matching model settings and reports whether a model
// is configured: any of the endpoint, model or key being set configures it, and
// then all three are required. Errors name a variable and never quote its
// value.
func (get Settings) MatchingModel() (MatchingModelConfig, bool, error) {
	none := MatchingModelConfig{}
	cfg := MatchingModelConfig{Timeout: defaultMatchingModelTimeout, MaxInFlight: defaultMatchingModelMaxInFlight}
	// The bounds are checked even without a model, so a mistake shows early.
	if value := strings.TrimSpace(get("MATCHING_MODEL_TIMEOUT")); value != "" {
		timeout, err := time.ParseDuration(value)
		if err != nil || timeout <= 0 {
			return none, false, errors.New("MATCHING_MODEL_TIMEOUT must be a positive duration such as 10s")
		}
		cfg.Timeout = timeout
	}
	if value := strings.TrimSpace(get("MATCHING_MODEL_MAX_IN_FLIGHT")); value != "" {
		limit, err := strconv.Atoi(value)
		if err != nil || limit <= 0 {
			return none, false, errors.New("MATCHING_MODEL_MAX_IN_FLIGHT must be a positive whole number")
		}
		cfg.MaxInFlight = limit
	}
	if !get.IsSet("MATCHING_MODEL_ENDPOINT") && !get.IsSet("MATCHING_MODEL_ID") && !get.IsSet("MATCHING_MODEL_API_KEY") {
		return none, false, nil
	}
	cfg.Endpoint = strings.TrimSpace(get("MATCHING_MODEL_ENDPOINT"))
	if !safeModelEndpoint(cfg.Endpoint) {
		return none, false, errors.New("MATCHING_MODEL_ENDPOINT must be an HTTPS chat/completions URL without credentials or a query")
	}
	cfg.Model = strings.TrimSpace(get("MATCHING_MODEL_ID"))
	if cfg.Model == "" {
		return none, false, errors.New("MATCHING_MODEL_ID is required")
	}
	cfg.APIKey = get("MATCHING_MODEL_API_KEY")
	if strings.TrimSpace(cfg.APIKey) == "" || strings.ContainsAny(cfg.APIKey, "\r\n") {
		return none, false, errors.New("MATCHING_MODEL_API_KEY is required")
	}
	return cfg, true, nil
}
