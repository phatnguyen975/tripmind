package planning

import (
	"context"
	"errors"
	"time"
)

var (
	ErrAgentCheckpointInvalid = errors.New("Agent checkpoint is invalid or incompatible")
	ErrAgentStageInterrupted  = errors.New("Agent stage dispatch outcome is unknown")
)

type AgentExecutionProfile struct {
	Version            string
	Provider           string
	Model              string
	PromptRevision     string
	ToolSchemaRevision string
}

type AgentStageResult struct {
	Validation string   `json:"validation"`
	PlaceIDs   []string `json:"placeIds"`
}

type AgentStageData struct {
	CheckedPlaceIDs []string                                `json:"checkedPlaceIds,omitempty"`
	Result          *AgentAvailableResult[AgentStageResult] `json:"result,omitempty"`
}

type AgentStageCheckpoint struct {
	Version       int            `json:"v"`
	Stage         string         `json:"stage,omitempty"`
	StageRevision int64          `json:"stageRevision,omitempty"`
	Data          AgentStageData `json:"data"`
}

type AgentStageInput struct {
	Usage            AgentUsage
	Checkpoint       AgentStageData
	CheckedReleaseID string
	CalendarPins     []AgentCalendarPin
	Language         Language
	Days             []DayDocument
	StartingPlaceID  string
	ParticipantRefs  []string
}

type AgentStageOutput struct {
	Data     *AgentStageData
	Progress AgentProgress
}

type AgentStageStore interface {
	Claim(context.Context, int, time.Duration) (AgentClaim, bool, error)
	LoadAgentStage(context.Context, AgentClaim) (AgentStageInput, error)
	CommitAgentStage(context.Context, AgentClaim, *AgentStageData, AgentProgress) error
	ReserveDispatch(context.Context, AgentClaim, AgentDispatchRequest) (AgentDispatchReservation, error)
	SettleDispatch(context.Context, AgentClaim, AgentDispatchReservation, AgentDispatchSettlement) error
}

type AgentStage struct {
	Claim    AgentClaim
	Profile  AgentExecutionProfile
	Input    AgentStageInput
	Save     func(context.Context, AgentStageData, AgentProgress) error
	Dispatch func(context.Context, AgentDispatchRequest, AgentDispatchCall) error
}

type AgentDispatchCall func(context.Context) ([]AgentAttemptOutcome, error)

type AgentStageRunner struct {
	Store          AgentStageStore
	Now            func() time.Time
	ResolveProfile func(context.Context, string) (AgentExecutionProfile, error)
	Execute        func(context.Context, AgentStage) (AgentStageOutput, error)
	Notify         func(runID string)
}

func (r AgentStageRunner) RunOne(ctx context.Context, limit int, lease time.Duration) (bool, error) {
	return false, errors.New("Agent stage execution is unavailable")
}
