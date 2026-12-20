package bootstrap

import (
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/model"
	"github.com/phatnguyen975/tripmind/backend/internal/config"
)

// PlanningAgentModel builds the model adapter of the configured execution
// bundle, and the stages that call it: runs are admitted under the bundle's
// pinned version and resolve only on the same bundle. The stage owner supplies
// the revision of the prompts it sends, and adds Execute.
func PlanningAgentModel(settings config.AgentModelConfig, promptRevision string) (*model.Client, AgentStages, error) {
	profile := model.PinnedProfile(settings.ProfileVersion, settings.Endpoint, settings.Model, promptRevision)
	var prices *model.Prices
	if settings.Prices != nil {
		prices = &model.Prices{Input: settings.Prices.Input, Output: settings.Prices.Output, CachedInput: settings.Prices.CachedInput}
	}
	client, err := model.NewClient(model.Config{Profile: profile, APIKey: settings.APIKey, Prices: prices})
	if err != nil {
		return nil, AgentStages{}, err
	}
	return client, AgentStages{ProfileVersion: profile.Version, ResolveProfile: client.ResolveProfile}, nil
}
