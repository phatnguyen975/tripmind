package planning

import (
	"errors"
	"time"
)

var ErrAgentClaimStale = errors.New("agent work claim is stale")

// AgentClaim binds a worker to the workspace revisions it observed at claim time.
type AgentClaim struct {
	RunID, SessionID, ActorID, Token string
	Stage, ProfileVersion            string
	StageRevision, InputRevision     int64
	DraftRevision                    int64
	SelectionRevision                *int64
	ExpiresAt                        time.Time
}

// AgentProgress records a milestone or ends the processing stage.
type AgentProgress struct {
	Milestone string
	State     string
	Outcome   string
}
