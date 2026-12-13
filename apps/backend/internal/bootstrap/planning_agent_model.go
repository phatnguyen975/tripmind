package bootstrap

import (
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/model"
	"github.com/phatnguyen975/tripmind/backend/internal/config"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// PlanningAgentModel builds the model adapter of the configured execution
// bundle, and the stages that call it: runs are admitted under the bundle's
// pinned version and resolve only on the same bundle. The stage owner supplies
// the revision of the prompts it sends, and adds Execute.
func PlanningAgentModel(settings config.AgentModelConfig, promptRevision string) (*model.Client, AgentStages, error) {
	profile := planning.AgentExecutionProfile{
		Version: settings.ProfileVersion, Provider: "gemini", Model: settings.Model, Endpoint: settings.Endpoint,
		PromptRevision: promptRevision, ToolSchemaRevision: planning.AgentToolSchemaRevision(),
	}.Pinned()
	client, err := model.NewClient(model.Config{Profile: profile, APIKey: settings.APIKey})
	if err != nil {
		return nil, AgentStages{}, err
	}
	return client, AgentStages{ProfileVersion: profile.Version, ResolveProfile: client.ResolveProfile}, nil
}
