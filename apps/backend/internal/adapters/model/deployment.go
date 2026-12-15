package model

import "github.com/phatnguyen975/tripmind/backend/internal/modules/planning"

// PinnedProfile is the execution bundle of a configured model. Every entry
// point builds it here, so the same settings give the same pinned version.
func PinnedProfile(label, endpoint, modelID, promptRevision string) planning.AgentExecutionProfile {
	return planning.AgentExecutionProfile{
		Version: label, Provider: "gemini", Model: modelID, Endpoint: endpoint,
		PromptRevision: promptRevision, ToolSchemaRevision: planning.AgentToolSchemaRevision(),
	}.Pinned()
}
