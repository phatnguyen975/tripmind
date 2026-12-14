package planning

import (
	"context"
	"time"
)

// AgentAllowanceStatus describes whether new Agent Mode runs can be admitted
// for the session's owner on the current accounting date.
type AgentAllowanceStatus string

const (
	AgentAllowanceStatusAvailable AgentAllowanceStatus = "available"
	AgentAllowanceStatusExhausted AgentAllowanceStatus = "exhausted"
	AgentAllowanceStatusDisabled  AgentAllowanceStatus = "disabled"
)

// AgentAllowance is the informational daily allowance for one planning session.
type AgentAllowance struct {
	Scope          AgentUsageScope
	Status         AgentAllowanceStatus
	DailyLimit     int
	Used           int
	Remaining      int
	AccountingDate string
	ResetAt        time.Time
}

// AgentAllowanceStore reads the current daily limit and usage count without
// acquiring locks or mutating counters.
type AgentAllowanceStore interface {
	ReadDailyAllowance(ctx context.Context, scope AgentUsageScope, ownerID string, localDate time.Time) (dailyLimit int, used int, err error)
}

// AgentAllowanceReader reads the daily Agent Mode allowance for a session.
type AgentAllowanceReader struct {
	Sessions   SessionStore
	Groups     GroupInputsSource
	Allowances AgentAllowanceStore
	Now        func() time.Time
}

// Get returns the current daily allowance for an Agent Mode session's owner.
// Only the session creator (and current group member for group sessions) may
// read it; all other callers receive ErrSessionNotFound.
func (r AgentAllowanceReader) Get(ctx context.Context, actor Actor, sessionID string) (AgentAllowance, error) {
	if !Eligible(actor) {
		return AgentAllowance{}, ErrAccessDenied
	}
	sessionID, ok := canonicalSessionID(sessionID)
	if !ok {
		return AgentAllowance{}, ErrSessionNotFound
	}
	session, err := r.Sessions.FindSession(ctx, actor.AccountID, sessionID)
	if err != nil {
		return AgentAllowance{}, err
	}
	if session.Mode != AgentMode {
		return AgentAllowance{}, ErrSessionNotFound
	}
	if err := authorizeAgentWorkspaceGroup(ctx, r.Groups, actor, session); err != nil {
		return AgentAllowance{}, err
	}

	scope := AgentUsageScopeIndividual
	ownerID := actor.AccountID
	if session.GroupID != nil {
		scope = AgentUsageScopeGroup
		ownerID = *session.GroupID
	}

	now := time.Now()
	if r.Now != nil {
		now = r.Now()
	}
	accountingDate, resetAt, _ := DailyAllowanceWindow(now)

	dailyLimit, used, err := r.Allowances.ReadDailyAllowance(ctx, scope, ownerID, accountingDate)
	if err != nil {
		return AgentAllowance{}, err
	}

	remaining := max(0, dailyLimit-used)
	status := AgentAllowanceStatusAvailable
	switch {
	case dailyLimit == 0:
		status = AgentAllowanceStatusDisabled
	case remaining == 0:
		status = AgentAllowanceStatusExhausted
	}

	return AgentAllowance{
		Scope:          scope,
		Status:         status,
		DailyLimit:     dailyLimit,
		Used:           used,
		Remaining:      remaining,
		AccountingDate: accountingDate.Format("2006-01-02"),
		ResetAt:        resetAt,
	}, nil
}
