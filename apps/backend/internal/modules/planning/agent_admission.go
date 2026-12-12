package planning

import (
	"context"
	"time"
)

type AgentStartRequest struct {
	SessionID      string
	InputRevision  int64
	IdempotencyKey string
	Language       Language
}

type AgentAdmissionCommand struct {
	Request        AgentStartRequest
	ActorID        string
	Digest         [32]byte
	ProfileVersion string
	AdmittedAt     time.Time
	PendingLimit   int
}

type AgentAdmissionStore interface {
	AdmitAgentRun(context.Context, AgentAdmissionCommand) (string, error)
}

type AgentAdmissions struct {
	Store          AgentAdmissionStore
	Now            func() time.Time
	ProfileVersion string
	PendingLimit   int
	Wake           func()
}

func (a AgentAdmissions) Start(context.Context, Actor, AgentStartRequest) (string, error) {
	return "", nil
}
