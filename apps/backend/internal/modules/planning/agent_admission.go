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
	AdmitAgentRun(context.Context, AgentAdmissionCommand) (string, error)
}

type AgentAdmissions struct {
	Store          AgentAdmissionStore
	Now            func() time.Time
	ProfileVersion string
	PendingLimit   int
	Wake           func()
}

// Start admits new proposal work. Only a committed admission wakes the executor.
func (a AgentAdmissions) Start(ctx context.Context, actor Actor, request AgentStartRequest) (string, error) {
	if !Eligible(actor) {
		return "", ErrAccessDenied
	}
	id, ok := canonicalSessionID(request.SessionID)
	if !ok {
		return "", ErrSessionNotFound
	}
	language, err := NormalizeAgentLanguage(request.Language)
	if err != nil || request.InputRevision <= 0 || !agentStartKeyShape.MatchString(request.IdempotencyKey) {
		return "", ErrAgentTripInputs
	}
	if a.Store == nil || a.Now == nil || a.PendingLimit <= 0 {
		return "", errors.New("Agent admission is not configured")
	}
	request.SessionID, request.Language = id, language
	// All three components exclude newlines, so the framing is unambiguous.
	identity := id + "\n" + strconv.FormatInt(request.InputRevision, 10) + "\n" + string(language)
	runID, err := a.Store.AdmitAgentRun(ctx, AgentAdmissionCommand{
		Request: request, ActorID: actor.AccountID, Digest: sha256.Sum256([]byte(identity)),
		ProfileVersion: a.ProfileVersion, AdmittedAt: a.Now(), PendingLimit: a.PendingLimit,
	})
	if err != nil {
		return "", err
	}
	if a.Wake != nil {
		a.Wake()
	}
	return runID, nil
}
