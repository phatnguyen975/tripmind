//go:build integration

package groupintegration

import (
	"fmt"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
)

// seedWindow stores one attempt window for the account.
func (s *groupsServer) seedWindow(t *testing.T, account, action string, started time.Time, count int) {
	t.Helper()
	mustExec(t, s.ctx, s.db, `INSERT INTO group_invitation_attempt_windows (account_id, action, window_started_at, attempt_count) VALUES ($1, $2, $3, $4)`,
		account, action, started, count)
}

func (s *groupsServer) windowStarts(t *testing.T) []time.Time {
	t.Helper()
	var out []time.Time
	for _, row := range s.attemptRows(t) {
		out = append(out, row.Started)
	}
	return out
}

// TestPurgeDeletesOnlyEndedWindows covers T04.5-AC-01.
func TestPurgeDeletesOnlyEndedWindows(t *testing.T) {
	s := newGroupsServer(t)
	s.seedInvitationGroup(t)
	cleaner := postgres.InvitationAttemptCleaner{Pool: s.pool, Window: 15 * time.Minute}
	at := func(h, m int) time.Time { return time.Date(2026, 12, 6, h, m, 0, 0, time.UTC) }
	seed := func() {
		mustExec(t, s.ctx, s.db, `DELETE FROM group_invitation_attempt_windows`)
		s.seedWindow(t, joinMinh, "preview", at(1, 45), 3)
		s.seedWindow(t, joinMinh, "join", at(2, 0), 2)
		s.seedWindow(t, joinAn, "preview", at(2, 15), 1)
	}

	seed()
	deleted, err := cleaner.PurgeEndedInvitationAttemptWindows(s.ctx, at(2, 15), 100)
	if err != nil || deleted != 2 {
		t.Fatalf("purge at 02:15:00Z = (%d, %v), want 2 windows deleted", deleted, err)
	}
	if starts := s.windowStarts(t); len(starts) != 1 || !starts[0].Equal(at(2, 15)) {
		t.Fatalf("remaining windows = %v, want only the one that started at 02:15:00Z", starts)
	}

	// A window that has not ended is kept, one second before its end.
	seed()
	if deleted, err := cleaner.PurgeEndedInvitationAttemptWindows(s.ctx, time.Date(2026, 12, 6, 2, 14, 59, 0, time.UTC), 100); err != nil || deleted != 1 {
		t.Fatalf("purge at 02:14:59Z = (%d, %v), want only the 01:45:00Z window deleted", deleted, err)
	}
	if starts := s.windowStarts(t); len(starts) != 2 || !starts[0].Equal(at(2, 0)) && !starts[1].Equal(at(2, 0)) {
		t.Fatalf("remaining windows = %v, want the 02:00:00Z and 02:15:00Z windows", starts)
	}

	// The batch size is bounded to 1 through 1000 and nothing is deleted when it is refused.
	seed()
	for _, size := range []int{0, -1, 1001, 1 << 30} {
		if deleted, err := cleaner.PurgeEndedInvitationAttemptWindows(s.ctx, at(3, 0), size); err == nil || deleted != 0 {
			t.Fatalf("batch size %d = (%d, %v), want an error and no deletion", size, deleted, err)
		}
	}
	if len(s.attemptRows(t)) != 3 {
		t.Fatalf("a refused purge deleted windows: %v", s.windowStarts(t))
	}
	for _, size := range []int{1, 1000} {
		seed()
		if _, err := cleaner.PurgeEndedInvitationAttemptWindows(s.ctx, at(3, 0), size); err != nil {
			t.Fatalf("batch size %d: %v", size, err)
		}
	}

	if _, err := (postgres.InvitationAttemptCleaner{Pool: s.pool}).PurgeEndedInvitationAttemptWindows(s.ctx, at(3, 0), 100); err == nil {
		t.Fatal("a cleaner without a window length purged windows")
	}
}

// TestPurgeDeletesInBatches covers T04.5-AC-02.
func TestPurgeDeletesInBatches(t *testing.T) {
	s := newGroupsServer(t)
	s.seedInvitationGroup(t)
	mustExec(t, s.ctx, s.db, `INSERT INTO group_invitation_attempt_windows (account_id, action, window_started_at, attempt_count)
		SELECT $1, 'preview', timestamptz '2026-12-01 00:00:00+00' + n * interval '1 minute', 1 FROM generate_series(1, 250) AS n`, joinMinh)
	cleaner := postgres.InvitationAttemptCleaner{Pool: s.pool, Window: 15 * time.Minute}
	now := time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC)

	var got []string
	for range 4 {
		deleted, err := cleaner.PurgeEndedInvitationAttemptWindows(s.ctx, now, 100)
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, fmt.Sprint(deleted))
	}
	if fmt.Sprint(got) != "[100 100 50 0]" || len(s.attemptRows(t)) != 0 {
		t.Fatalf("batches deleted %v with %d windows left, want [100 100 50 0] and none", got, len(s.attemptRows(t)))
	}
}
