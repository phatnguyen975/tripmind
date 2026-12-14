package planning

import (
	"context"
	"crypto/sha256"
	"errors"
	"regexp"
	"strconv"
	"time"
)

var (
	ErrAgentModeRequired  = errors.New("the workspace is not in Agent Mode")
	ErrAgentQueueFull     = errors.New("the Agent pending queue is full")
	ErrAgentStartKeyBound = errors.New("the Agent start key is already bound")
	agentStartKeyShape    = regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`)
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
	AdmitAgentRun(context.Context, AgentAdmissionCommand) (AgentAdmissionResult, error)
}

// AgentAdmissionResult is persisted run state shared by admission and replay.
type AgentAdmissionResult struct {
	RunID             string
	Replayed          bool
	State             string
	Stage             string
	InputRevision     int64
	ProgressRevision  int64
	ProgressCode      *string
	OutcomeCode       *string
	SelectionRevision *int64
	CurrentWorkspace  bool
	// CheckpointProposal is true when a run without a selection keeps a
	// proposal that cannot be confirmed.
	CheckpointProposal bool
	// Usage is the run's cumulative charges.
	Usage AgentUsage
	// ResultValidation is the state of the result the run offers, or empty
	// while it offers none, and ResultApplied tells whether that result was
	// written as the draft.
	ResultValidation string
	ResultApplied    bool
}

type AgentAdmissions struct {
	Store           AgentAdmissionStore
	Now             func() time.Time
	ProfileVersion  string
	PendingLimit    int
	Wake            func()
	OnQuotaRejected func(context.Context, DailyAllowanceRejectedError)
}

// Start admits new proposal work. Only a committed admission wakes the executor.
func (a AgentAdmissions) Start(ctx context.Context, actor Actor, request AgentStartRequest) (string, error) {
	result, err := a.StartWithResult(ctx, actor, request)
	return result.RunID, err
}

// StartWithResult returns the saved state of the newly admitted or replayed run.
func (a AgentAdmissions) StartWithResult(ctx context.Context, actor Actor, request AgentStartRequest) (AgentAdmissionResult, error) {
	if !Eligible(actor) {
		return AgentAdmissionResult{}, ErrAccessDenied
	}
	id, ok := canonicalSessionID(request.SessionID)
	if !ok {
		return AgentAdmissionResult{}, ErrSessionNotFound
	}
	language, err := NormalizeAgentLanguage(request.Language)
	if err != nil || request.InputRevision <= 0 || !agentStartKeyShape.MatchString(request.IdempotencyKey) {
		return AgentAdmissionResult{}, ErrAgentTripInputs
	}
	if a.Store == nil || a.Now == nil || a.PendingLimit <= 0 {
		return AgentAdmissionResult{}, errors.New("agent admission is not configured")
	}
	request.SessionID, request.Language = id, language
	// All three components exclude newlines, so the framing is unambiguous.
	identity := id + "\n" + strconv.FormatInt(request.InputRevision, 10) + "\n" + string(language)
	result, err := a.Store.AdmitAgentRun(ctx, AgentAdmissionCommand{
		Request: request, ActorID: actor.AccountID, Digest: sha256.Sum256([]byte(identity)),
		ProfileVersion: a.ProfileVersion, AdmittedAt: a.Now(), PendingLimit: a.PendingLimit,
	})
	if err != nil {
		var rejected *DailyAllowanceRejectedError
		if errors.As(err, &rejected) && a.OnQuotaRejected != nil {
			a.OnQuotaRejected(ctx, *rejected)
		}
		return AgentAdmissionResult{}, err
	}
	if !result.Replayed && a.Wake != nil {
		a.Wake()
	}
	return result, nil
}
