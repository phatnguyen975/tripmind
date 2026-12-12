package planning

import (
	"context"
	"errors"
)

var ErrAgentRunNotFound = errors.New("the agent run was not found")

type AgentRunReader interface {
	FindAgentRun(ctx context.Context, creatorID, sessionID, runID string) (AgentAdmissionResult, error)
}

type AgentSnapshots struct {
	Sessions SessionStore
	Groups   GroupInputsSource
	Runs     AgentRunReader
}

func (s AgentSnapshots) Get(ctx context.Context, actor Actor, sessionID, runID string) (AgentAdmissionResult, error) {
	if !Eligible(actor) {
		return AgentAdmissionResult{}, ErrAccessDenied
	}
	sessionID, ok := canonicalSessionID(sessionID)
	if !ok {
		return AgentAdmissionResult{}, ErrSessionNotFound
	}
	session, err := s.Sessions.FindSession(ctx, actor.AccountID, sessionID)
	if err != nil {
		return AgentAdmissionResult{}, err
	}
	if session.Mode != AgentMode {
		return AgentAdmissionResult{}, ErrSessionNotFound
	}
	if session.GroupID != nil {
		if _, err := s.Groups.Read(ctx, actor, *session.GroupID); err != nil {
			if errors.Is(err, ErrGroupNotFound) {
				return AgentAdmissionResult{}, ErrSessionNotFound
			}
			return AgentAdmissionResult{}, err
		}
	}
	runID, ok = canonicalSessionID(runID)
	if !ok {
		return AgentAdmissionResult{}, ErrAgentRunNotFound
	}
	return s.Runs.FindAgentRun(ctx, actor.AccountID, sessionID, runID)
}
