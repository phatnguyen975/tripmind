package planning

import (
	"context"
	"errors"
	"testing"
	"time"
)

type stubUsageLimitStore struct {
	limits       AgentUsageLimits
	readErr      error
	changeResult AgentUsageLimit
	changeEvent  *AgentUsageLimitChangedEvent
	changeErr    error
	lastChange   struct {
		scope    AgentUsageScope
		limit    int
		revision int64
		adminID  string
		at       time.Time
	}
	page    AgentUsageLimitChangePage
	listErr error
}

func (s *stubUsageLimitStore) ReadUsageLimits(context.Context) (AgentUsageLimits, error) {
	return s.limits, s.readErr
}

func (s *stubUsageLimitStore) ChangeUsageLimit(_ context.Context, scope AgentUsageScope, dailyLimit int, expectedRevision int64, adminID string, changedAt time.Time) (AgentUsageLimit, *AgentUsageLimitChangedEvent, error) {
	s.lastChange.scope = scope
	s.lastChange.limit = dailyLimit
	s.lastChange.revision = expectedRevision
	s.lastChange.adminID = adminID
	s.lastChange.at = changedAt
	return s.changeResult, s.changeEvent, s.changeErr
}

func (s *stubUsageLimitStore) ListUsageLimitChanges(context.Context, AgentUsageLimitChangeFilter) (AgentUsageLimitChangePage, error) {
	return s.page, s.listErr
}

func TestAgentUsageLimitsServiceGet(t *testing.T) {
	t.Parallel()

	want := AgentUsageLimits{
		Individual: AgentUsageLimit{Scope: AgentUsageScopeIndividual, DailyLimit: 5, DefaultLimit: 5, IsDefault: true, Revision: 1},
		Group:      AgentUsageLimit{Scope: AgentUsageScopeGroup, DailyLimit: 10, DefaultLimit: 10, IsDefault: true, Revision: 1},
	}
	svc := AgentUsageLimitsService{Store: &stubUsageLimitStore{limits: want}}

	got, err := svc.Get(context.Background())
	if err != nil {
		t.Fatalf("Get() err = %v", err)
	}
	if got != want {
		t.Fatalf("Get() = %+v, want %+v", got, want)
	}
}

func TestAgentUsageLimitsServiceChange(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 20, 2, 15, 0, 0, time.UTC)
	adminID := "0c1d2e3f-4a5b-4c6d-8e7f-9a0b1c2d3e4f"

	t.Run("validates scope, dailyLimit, and revision", func(t *testing.T) {
		svc := AgentUsageLimitsService{Store: &stubUsageLimitStore{}}

		if _, err := svc.Change(context.Background(), adminID, AgentUsageScope("weekly"), 5, 1); !errors.Is(err, ErrAgentUsageLimitNotFound) {
			t.Fatalf("unknown scope err = %v, want ErrAgentUsageLimitNotFound", err)
		}
		for _, limit := range []int{-1, 101} {
			if _, err := svc.Change(context.Background(), adminID, AgentUsageScopeIndividual, limit, 1); !errors.Is(err, ErrInvalidAgentUsageLimit) {
				t.Fatalf("limit %d err = %v, want ErrInvalidAgentUsageLimit", limit, err)
			}
		}
		if _, err := svc.Change(context.Background(), adminID, AgentUsageScopeIndividual, 5, 0); !errors.Is(err, ErrInvalidAgentUsageLimitRevision) {
			t.Fatalf("revision 0 err = %v, want ErrInvalidAgentUsageLimitRevision", err)
		}
	})

	t.Run("emits telemetry only when a change is committed", func(t *testing.T) {
		var emitted []AgentUsageLimitChangedEvent
		store := &stubUsageLimitStore{
			changeResult: AgentUsageLimit{
				Scope:         AgentUsageScopeIndividual,
				DailyLimit:    8,
				DefaultLimit:  5,
				IsDefault:     false,
				Revision:      2,
				LastChangedAt: &now,
			},
			changeEvent: &AgentUsageLimitChangedEvent{
				Scope:         AgentUsageScopeIndividual,
				PreviousLimit: 5,
				NewLimit:      8,
				ChangedAt:     now,
			},
		}
		svc := AgentUsageLimitsService{
			Store:          store,
			Now:            func() time.Time { return now },
			OnLimitChanged: func(_ context.Context, ev AgentUsageLimitChangedEvent) { emitted = append(emitted, ev) },
		}

		got, err := svc.Change(context.Background(), adminID, AgentUsageScopeIndividual, 8, 1)
		if err != nil {
			t.Fatalf("Change() err = %v", err)
		}
		if got.DailyLimit != 8 || got.Revision != 2 || len(emitted) != 1 {
			t.Fatalf("got = %+v, emitted = %+v", got, emitted)
		}

		// Unchanged submit returns nil event -> no telemetry emitted.
		store.changeEvent = nil
		if _, err := svc.Change(context.Background(), adminID, AgentUsageScopeIndividual, 8, 2); err != nil {
			t.Fatalf("unchanged Change() err = %v", err)
		}
		if len(emitted) != 1 {
			t.Fatalf("emitted count = %d, want 1", len(emitted))
		}
	})
}

func TestAgentUsageLimitCursorRoundTrip(t *testing.T) {
	t.Parallel()

	at := time.Date(2026, 12, 20, 3, 0, 0, 123456000, time.UTC)
	id := "9a8b7c6d-5e4f-4a3b-8c2d-1e0f9a8b7c6d"
	cur := EncodeAgentUsageLimitChangeCursor(at, id)
	gotAt, gotID, err := DecodeAgentUsageLimitChangeCursor(cur)
	if err != nil {
		t.Fatalf("DecodeAgentUsageLimitChangeCursor() err = %v", err)
	}
	if !gotAt.Equal(at) || gotID != id {
		t.Fatalf("got (%v, %q), want (%v, %q)", gotAt, gotID, at, id)
	}
	if _, _, err := DecodeAgentUsageLimitChangeCursor("not-valid-cursor"); err == nil {
		t.Fatal("expected error for malformed cursor")
	}
}
