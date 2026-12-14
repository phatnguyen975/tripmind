package planning

import (
	"context"
	"errors"
	"testing"
	"time"
)

type stubAllowanceSessionStore struct {
	SessionStore
	session SessionRecord
	err     error
}

func (s stubAllowanceSessionStore) FindSession(context.Context, string, string) (SessionRecord, error) {
	return s.session, s.err
}

type stubAllowanceGroupSource struct {
	err error
}

func (s stubAllowanceGroupSource) Read(context.Context, Actor, string) (GroupInputs, error) {
	return GroupInputs{}, s.err
}

type stubAllowanceStore struct {
	dailyLimit int
	used       int
	err        error
	gotScope   AgentUsageScope
	gotOwnerID string
	gotDate    time.Time
}

func (s *stubAllowanceStore) ReadDailyAllowance(_ context.Context, scope AgentUsageScope, ownerID string, localDate time.Time) (int, int, error) {
	s.gotScope = scope
	s.gotOwnerID = ownerID
	s.gotDate = localDate
	return s.dailyLimit, s.used, s.err
}

func TestAgentAllowanceReaderGet(t *testing.T) {
	const (
		actorID   = "11111111-1111-1111-1111-111111111111"
		sessionID = "22222222-2222-2222-2222-222222222222"
		groupID   = "33333333-3333-3333-3333-333333333333"
	)
	actor := Actor{AccountID: actorID, Role: "member", Status: "active"}
	fixedNow := func() time.Time {
		return time.Date(2026, 12, 20, 16, 59, 59, 0, time.UTC) // 23:59:59+07:00
	}

	t.Run("individual available", func(t *testing.T) {
		store := &stubAllowanceStore{dailyLimit: 5, used: 3}
		reader := AgentAllowanceReader{
			Sessions:   stubAllowanceSessionStore{session: SessionRecord{ID: sessionID, Mode: AgentMode}},
			Allowances: store,
			Now:        fixedNow,
		}
		got, err := reader.Get(context.Background(), actor, sessionID)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got.Scope != AgentUsageScopeIndividual || got.Status != AgentAllowanceStatusAvailable {
			t.Fatalf("got scope=%q status=%q, want individual/available", got.Scope, got.Status)
		}
		if got.DailyLimit != 5 || got.Used != 3 || got.Remaining != 2 {
			t.Fatalf("got limit=%d used=%d remaining=%d, want 5/3/2", got.DailyLimit, got.Used, got.Remaining)
		}
		if got.AccountingDate != "2026-12-20" {
			t.Fatalf("got accountingDate=%q, want 2026-12-20", got.AccountingDate)
		}
		if store.gotOwnerID != actorID || store.gotScope != AgentUsageScopeIndividual {
			t.Fatalf("store called with scope=%q owner=%q", store.gotScope, store.gotOwnerID)
		}
	})

	t.Run("group exhausted with lowered limit clamps remaining at zero", func(t *testing.T) {
		gid := groupID
		store := &stubAllowanceStore{dailyLimit: 3, used: 5}
		reader := AgentAllowanceReader{
			Sessions:   stubAllowanceSessionStore{session: SessionRecord{ID: sessionID, Mode: AgentMode, GroupID: &gid}},
			Groups:     stubAllowanceGroupSource{},
			Allowances: store,
			Now:        fixedNow,
		}
		got, err := reader.Get(context.Background(), actor, sessionID)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got.Scope != AgentUsageScopeGroup || got.Status != AgentAllowanceStatusExhausted {
			t.Fatalf("got scope=%q status=%q, want group/exhausted", got.Scope, got.Status)
		}
		if got.Remaining != 0 {
			t.Fatalf("got remaining=%d, want 0", got.Remaining)
		}
		if store.gotOwnerID != groupID || store.gotScope != AgentUsageScopeGroup {
			t.Fatalf("store called with scope=%q owner=%q", store.gotScope, store.gotOwnerID)
		}
	})

	t.Run("zero limit reports disabled", func(t *testing.T) {
		store := &stubAllowanceStore{dailyLimit: 0, used: 0}
		reader := AgentAllowanceReader{
			Sessions:   stubAllowanceSessionStore{session: SessionRecord{ID: sessionID, Mode: AgentMode}},
			Allowances: store,
			Now:        fixedNow,
		}
		got, err := reader.Get(context.Background(), actor, sessionID)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got.Status != AgentAllowanceStatusDisabled || got.Remaining != 0 {
			t.Fatalf("got status=%q remaining=%d, want disabled/0", got.Status, got.Remaining)
		}
	})

	t.Run("former group member receives ErrSessionNotFound", func(t *testing.T) {
		gid := groupID
		reader := AgentAllowanceReader{
			Sessions:   stubAllowanceSessionStore{session: SessionRecord{ID: sessionID, Mode: AgentMode, GroupID: &gid}},
			Groups:     stubAllowanceGroupSource{err: ErrGroupNotFound},
			Allowances: &stubAllowanceStore{},
			Now:        fixedNow,
		}
		_, err := reader.Get(context.Background(), actor, sessionID)
		if !errors.Is(err, ErrSessionNotFound) {
			t.Fatalf("got err=%v, want ErrSessionNotFound", err)
		}
	})

	t.Run("manual mode session receives ErrSessionNotFound", func(t *testing.T) {
		reader := AgentAllowanceReader{
			Sessions:   stubAllowanceSessionStore{session: SessionRecord{ID: sessionID, Mode: ManualMode}},
			Allowances: &stubAllowanceStore{},
			Now:        fixedNow,
		}
		_, err := reader.Get(context.Background(), actor, sessionID)
		if !errors.Is(err, ErrSessionNotFound) {
			t.Fatalf("got err=%v, want ErrSessionNotFound", err)
		}
	})
}
