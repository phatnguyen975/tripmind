package bootstrap

import (
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/model"
	"github.com/phatnguyen975/tripmind/backend/internal/config"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// PlanningAgentModel builds the model adapter of the configured execution
// bundle. The stage owner supplies the revision of the prompts it sends.
func PlanningAgentModel(settings config.AgentModelConfig, promptRevision string) (*model.Client, error) {
	return model.NewClient(model.Config{
		Profile: planning.AgentExecutionProfile{
			Version: settings.ProfileVersion, Provider: "gemini", Model: settings.Model, Endpoint: settings.Endpoint,
			PromptRevision: promptRevision, ToolSchemaRevision: planning.AgentToolSchemaRevision(),
		},
		APIKey: settings.APIKey,
	})
}
