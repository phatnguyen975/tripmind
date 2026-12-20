package bootstrap

import (
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/model/matchingscorer"
	"github.com/phatnguyen975/tripmind/backend/internal/config"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/matching"
)

// matchingScorer selects the scorer of the deployment and its in-flight limit:
// the configured matching model, or one that reports unavailability, without a
// limit, while none is configured.
func matchingScorer(get config.Settings) (matching.Scorer, *matching.InFlightLimit, error) {
	settings, configured, err := get.MatchingModel()
	if err != nil {
		return nil, nil, err
	}
	if !configured {
		return matching.UnavailableScorer{}, nil, nil
	}
	scorer, err := matchingscorer.New(matchingscorer.Config{
		Endpoint: settings.Endpoint, Model: settings.Model, APIKey: settings.APIKey, Timeout: settings.Timeout,
	})
	if err != nil {
		return nil, nil, err
	}
	return scorer, matching.NewInFlightLimit(settings.MaxInFlight), nil
}
