//go:build integration

package groupintegration

import (
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/groups"
)

var attemptWindow = 15 * time.Minute

// TestPreviewAttemptsAreLimitedPerAccount covers T04.4-AC-02.
func TestPreviewAttemptsAreLimitedPerAccount(t *testing.T) {
	s := newLimitedGroupsServer(t, groups.InvitationAttemptPolicy{Window: attemptWindow, PreviewMax: 3, JoinMax: 10})
	s.seedInvitationGroup(t)
	now := time.Date(2026, 12, 6, 2, 7, 30, 0, time.UTC)
	s.clock.Set(now)
	token := s.issueLink(t, 0)
	stale := strings.Repeat("Z", 43)

	s.documentedFor(t, previewPathItem, "post", "200", s.preview(t, joinMinh, token))
	s.documentedFor(t, previewPathItem, "post", "404", s.preview(t, joinMinh, stale))
	s.documentedFor(t, previewPathItem, "post", "200", s.preview(t, joinMinh, token))

	// The fourth is refused even with a usable token.
	s.wantRateLimited(t, previewPathItem, "450", s.preview(t, joinMinh, token))
	rows := s.attemptRows(t)
	if len(rows) != 1 || rows[0].Account != joinMinh || rows[0].Action != "preview" || !rows[0].Started.Equal(time.Date(2026, 12, 6, 2, 0, 0, 0, time.UTC)) || rows[0].Count != 4 {
		t.Fatalf("attempt rows = %+v, want one preview window at 02:00:00Z with 4 attempts", rows)
	}

	s.clock.Set(time.Date(2026, 12, 6, 2, 14, 59, 200_000_000, time.UTC))
	s.wantRateLimited(t, previewPathItem, "1", s.preview(t, joinMinh, token))

	s.clock.Set(time.Date(2026, 12, 6, 2, 15, 0, 0, time.UTC))
	s.documentedFor(t, previewPathItem, "post", "200", s.preview(t, joinMinh, token))
}

// TestJoinAttemptsAreLimitedPerAccount covers T04.4-AC-03.
func TestJoinAttemptsAreLimitedPerAccount(t *testing.T) {
	s := newLimitedGroupsServer(t, groups.InvitationAttemptPolicy{Window: attemptWindow, PreviewMax: 30, JoinMax: 2})
	s.seedInvitationGroup(t)
	s.clock.Set(time.Date(2026, 12, 6, 2, 7, 30, 0, time.UTC))
	token := s.issueLink(t, 0)
	stale := strings.Repeat("Z", 43)

	// Two joins that find nothing use up Minh's join budget.
	s.documentedFor(t, acceptPathItem, "post", "404", s.accept(t, joinMinh, stale))
	s.documentedFor(t, acceptPathItem, "post", "404", s.accept(t, joinMinh, stale))
	s.wantRateLimited(t, acceptPathItem, "450", s.accept(t, joinMinh, token))
	if s.isMember(t, joinGroup, joinMinh) {
		t.Fatal("a rate-limited join added Minh")
	}

	// Previews have their own budget, and another account has its own.
	s.documentedFor(t, previewPathItem, "post", "200", s.preview(t, joinMinh, token))
	s.wantJoined(t, "201", s.accept(t, joinChi, token))
	s.wantJoined(t, "200", s.accept(t, joinAn, token))

	// After the window ends, Minh may join.
	s.clock.Set(time.Date(2026, 12, 6, 2, 15, 0, 0, time.UTC))
	s.wantJoined(t, "201", s.accept(t, joinMinh, token))
}

// TestEveryCountedJoinOutcomeUsesTheBudget covers T04.4-AC-03.
func TestEveryCountedJoinOutcomeUsesTheBudget(t *testing.T) {
	s := newLimitedGroupsServer(t, groups.InvitationAttemptPolicy{Window: attemptWindow, PreviewMax: 30, JoinMax: 2})
	s.seedInvitationGroup(t)
	s.fillGroup(t, joinGroup, 20)
	s.clock.Set(time.Date(2026, 12, 6, 2, 7, 30, 0, time.UTC))
	token := s.issueLink(t, 0)

	// A join refused as full still counts.
	s.documentedFor(t, acceptPathItem, "post", "409", s.accept(t, joinMinh, token))
	s.documentedFor(t, acceptPathItem, "post", "409", s.accept(t, joinMinh, token))
	s.wantRateLimited(t, acceptPathItem, "450", s.accept(t, joinMinh, token))

	// A repeat join by a member answered 200 counts as well.
	s.wantJoined(t, "200", s.accept(t, joinAn, token))
	s.wantJoined(t, "200", s.accept(t, joinAn, token))
	s.wantRateLimited(t, acceptPathItem, "450", s.accept(t, joinAn, token))
}

// TestRejectedRequestsAreNotCounted covers T04.4-AC-04.
func TestRejectedRequestsAreNotCounted(t *testing.T) {
	s := newLimitedGroupsServer(t, groups.InvitationAttemptPolicy{Window: attemptWindow, PreviewMax: 2, JoinMax: 2})
	s.seedInvitationGroup(t)
	s.clock.Set(time.Date(2026, 12, 6, 2, 7, 30, 0, time.UTC))
	token := s.issueLink(t, 0)
	good := strings.Repeat("a", 42)

	for _, action := range []string{"preview", "acceptance"} {
		s.postInvitationAction(t, action, "", "application/json", tokenJSON(token))
		for _, account := range []string{suspended, admin, pending, business} {
			s.postInvitationAction(t, action, account, "application/json", tokenJSON(token))
		}
		s.postInvitationAction(t, action, joinMinh, "application/json", `{"token":`)
		s.postInvitationAction(t, action, joinMinh, "text/plain", tokenJSON(token))
		s.postInvitationAction(t, action, joinMinh, "application/json", tokenJSON(good+"!"))
		s.postInvitationAction(t, action, joinMinh, "application/json", `{}`)
	}
	if rows := s.attemptRows(t); len(rows) != 0 {
		t.Fatalf("rejected requests stored attempts: %+v", rows)
	}

	// Minh still has his whole budget.
	s.documentedFor(t, previewPathItem, "post", "200", s.preview(t, joinMinh, token))
	s.documentedFor(t, previewPathItem, "post", "200", s.preview(t, joinMinh, token))
	s.wantRateLimited(t, previewPathItem, "450", s.preview(t, joinMinh, token))
}

// TestConcurrentPreviewsAreCountedExactly covers T04.4-AC-05.
func TestConcurrentPreviewsAreCountedExactly(t *testing.T) {
	s := newLimitedGroupsServer(t, groups.InvitationAttemptPolicy{Window: attemptWindow, PreviewMax: 5, JoinMax: 10})
	s.seedInvitationGroup(t)
	s.clock.Set(time.Date(2026, 12, 6, 2, 7, 30, 0, time.UTC))
	token := s.issueLink(t, 0)

	const total = 10
	statuses := make([]int, total)
	ready, start := make(chan struct{}, total), make(chan struct{})
	var wg sync.WaitGroup
	for i := range total {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ready <- struct{}{}
			<-start
			statuses[i] = s.preview(t, joinMinh, token).Code
		}()
	}
	for range total {
		<-ready
	}
	close(start)
	wg.Wait()

	var allowed, limited int
	for _, status := range statuses {
		switch status {
		case http.StatusOK:
			allowed++
		case http.StatusTooManyRequests:
			limited++
		default:
			t.Fatalf("unexpected status %d in %v", status, statuses)
		}
	}
	rows := s.attemptRows(t)
	if allowed != 5 || limited != 5 || len(rows) != 1 || rows[0].Count != total {
		t.Fatalf("%d allowed, %d limited, rows %+v; want 5, 5 and one row counting 10", allowed, limited, rows)
	}
}
