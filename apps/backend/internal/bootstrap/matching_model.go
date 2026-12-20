package bootstrap

import (
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/model/matchingscorer"
	"github.com/phatnguyen975/tripmind/backend/internal/config"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/matching"
)

// matchingScorer selects the scorer of the deployment: the configured matching
// model, or one that reports unavailability while none is configured.
func matchingScorer(get config.Settings) (matching.Scorer, error) {
	settings, configured, err := get.MatchingModel()
	if err != nil {
		return nil, err
	}
	if !configured {
		return matching.UnavailableScorer{}, nil
	}
	return matchingscorer.New(matchingscorer.Config{
		Endpoint: settings.Endpoint, Model: settings.Model, APIKey: settings.APIKey, Timeout: settings.Timeout,
	})
}
