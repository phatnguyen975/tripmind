//go:build integration

package groupintegration

import (
	"bytes"
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/groups"
)

// resolve runs the operation FEAT-003-T04 reuses for preview and join.
func (s *groupsServer) resolve(token string, at time.Time) (string, error) {
	return groups.InvitationResolver{Store: postgres.TravelGroups{Pool: s.pool}}.Resolve(s.ctx, token, at)
}

func (s *groupsServer) wantResolves(t *testing.T, label, token string, at time.Time, group string) {
	t.Helper()
	if got, err := s.resolve(token, at); err != nil || got != group {
		t.Fatalf("%s: Resolve = (%q, %v), want group %s", label, got, err, group)
	}
}

func (s *groupsServer) wantUnusable(t *testing.T, label, token string, at time.Time) {
	t.Helper()
	if got, err := s.resolve(token, at); got != "" || err != groups.ErrInvitationUnusable {
		t.Fatalf("%s: Resolve = (%q, %v), want the one unusable result", label, got, err)
	}
}

// TestResolveReturnsOnlyTheNewestLinkOfAGroup covers T03.3-AC-01.
func TestResolveReturnsOnlyTheNewestLinkOfAGroup(t *testing.T) {
	s := newGroupsServer(t)
	s.seedViewedGroup(t)
	s.clock.Set(issueInstant)
	first := issued(t, s.issue(t, organizer, viewedGroup, "")).Token
	second := issued(t, s.issue(t, organizer, viewedGroup, "")).Token

	s.wantResolves(t, "second link", second, issueInstant, viewedGroup)
	s.wantUnusable(t, "replaced link", first, issueInstant)
	for label, token := range map[string]string{
		"unknown":       strings.Repeat("A", 43),
		"invalid chars": strings.Repeat("A", 42) + "!",
		"too short":     "abc",
		"too long":      strings.Repeat("A", 200),
		"empty":         "",
	} {
		s.wantUnusable(t, label, token, issueInstant)
	}
	// Every refusal is the same value, so none can be told apart.
	_, replaced := s.resolve(first, issueInstant)
	_, unknown := s.resolve(strings.Repeat("A", 43), issueInstant)
	_, empty := s.resolve("", issueInstant)
	if replaced != unknown || unknown != empty {
		t.Fatalf("refusals differ: %v, %v, %v", replaced, unknown, empty)
	}
}

// TestResolveRefusesARevokedLink covers T03.3-AC-02.
func TestResolveRefusesARevokedLink(t *testing.T) {
	s := newGroupsServer(t)
	s.seedViewedGroup(t)
	s.clock.Set(issueInstant)
	token := issued(t, s.issue(t, organizer, viewedGroup, "")).Token
	s.wantResolves(t, "before the revoke", token, issueInstant, viewedGroup)

	s.documentedFor(t, invitationPathItem, "delete", "204", s.revokeInvitation(t, organizer, viewedGroup))
	s.wantUnusable(t, "after the revoke", token, issueInstant)
}

// TestResolveAfterConcurrentIssuesFindsTheOpenLink covers T03.3-AC-03.
func TestResolveAfterConcurrentIssuesFindsTheOpenLink(t *testing.T) {
	s := newGroupsServer(t)
	s.seedViewedGroup(t)
	s.clock.Set(issueInstant)

	responses := make([]*httptest.ResponseRecorder, 2)
	var wg sync.WaitGroup
	for i := range responses {
		wg.Add(1)
		go func() {
			defer wg.Done()
			responses[i] = s.issue(t, organizer, viewedGroup, "")
		}()
	}
	wg.Wait()
	open := s.openInvitation(t, viewedGroup)
	if open == nil {
		t.Fatal("no open link after two issues")
	}
	usable, unusable := 0, 0
	for _, response := range responses {
		s.documentedFor(t, invitationPathItem, "post", "201", response)
		token := issued(t, response).Token
		if bytes.Equal(open.Digest, digestOf(token)) {
			s.wantResolves(t, "the open link", token, issueInstant, viewedGroup)
			usable++
		} else {
			s.wantUnusable(t, "the replaced link", token, issueInstant)
			unusable++
		}
	}
	if usable != 1 || unusable != 1 {
		t.Fatalf("usable = %d, unusable = %d; want one of each", usable, unusable)
	}
}

// TestResolveJudgesExpiryAtTheGivenInstant covers T03.3-AC-04.
func TestResolveJudgesExpiryAtTheGivenInstant(t *testing.T) {
	s := newGroupsServer(t)
	s.seedViewedGroup(t)
	s.clock.Set(issueInstant)
	for days, body := range map[int]string{1: `{"expiresInDays":1}`, 7: ``, 30: `{"expiresInDays":30}`} {
		token := issued(t, s.issue(t, organizer, viewedGroup, body)).Token
		expiry := issueInstant.AddDate(0, 0, days)
		s.wantResolves(t, "just issued", token, issueInstant, viewedGroup)
		s.wantResolves(t, "one second before expiry", token, expiry.Add(-time.Second), viewedGroup)
		s.wantUnusable(t, "at expiry", token, expiry)
		s.wantUnusable(t, "after expiry", token, expiry.Add(time.Second))
		s.wantUnusable(t, "long after expiry", token, expiry.AddDate(1, 0, 0))
	}
}

// TestResolveSuspendsWithTheOrganizerAndReturnsOnReactivation covers the
// organizer-eligibility rule of the live-link operation.
func TestResolveSuspendsWithTheOrganizerAndReturnsOnReactivation(t *testing.T) {
	s := newGroupsServer(t)
	s.seedViewedGroup(t)
	s.clock.Set(issueInstant)
	token := issued(t, s.issue(t, organizer, viewedGroup, "")).Token

	mustExec(t, s.ctx, s.db, `UPDATE accounts SET status = 'suspended' WHERE id = $1`, organizer)
	s.wantUnusable(t, "organizer suspended", token, issueInstant)
	if open := s.openInvitation(t, viewedGroup); open == nil || open.RevokedAt.Valid {
		t.Fatal("suspending the organizer must not revoke the link")
	}
	mustExec(t, s.ctx, s.db, `UPDATE accounts SET status = 'active' WHERE id = $1`, organizer)
	s.wantResolves(t, "organizer reactivated", token, issueInstant, viewedGroup)

	mustExec(t, s.ctx, s.db, `UPDATE accounts SET status = 'suspended' WHERE id = $1`, organizer)
	mustExec(t, s.ctx, s.db, `UPDATE accounts SET status = 'active' WHERE id = $1`, organizer)
	s.wantUnusable(t, "after expiry", token, issueInstant.AddDate(0, 0, 7))
}

// TestResolveUsesTheSameEligibilityAsTheGroupLockAndAvailability proves the
// three places that judge an account cannot drift apart: the link, the
// group-row lock's member check and a member's availableForTrips.
func TestResolveUsesTheSameEligibilityAsTheGroupLockAndAvailability(t *testing.T) {
	s := newGroupsServer(t)
	s.seedViewedGroup(t)
	s.clock.Set(issueInstant)
	token := issued(t, s.issue(t, organizer, viewedGroup, "")).Token
	store := postgres.TravelGroups{Pool: s.pool}

	for _, role := range []string{"member", "business", "admin"} {
		for _, status := range []string{"pending_activation", "active", "suspended"} {
			// The accounts table forbids an administrator that never activated.
			if role == "admin" && status == "pending_activation" {
				continue
			}
			if status == "pending_activation" {
				mustExec(t, s.ctx, s.db, `UPDATE accounts SET role = $2, status = $3, activated_at = NULL, password_hash = NULL WHERE id = $1`, organizer, role, status)
			} else {
				mustExec(t, s.ctx, s.db, `UPDATE accounts SET role = $2, status = $3, activated_at = now(), password_hash = 'hash' WHERE id = $1`, organizer, role, status)
			}
			want := groups.Eligible(groups.Actor{AccountID: organizer, Role: role, Status: status})

			_, resolveErr := s.resolve(token, issueInstant)
			lockErr := store.WithGroupLock(s.ctx, viewedGroup, organizer, func(context.Context, groups.GroupChange) error { return nil })
			view, viewErr := store.GroupForMember(s.ctx, viewedGroup, earlier)
			if viewErr != nil {
				t.Fatal(viewErr)
			}
			available := false
			for _, member := range view.Members {
				if member.ID == organizer {
					available = member.AvailableForTrips
				}
			}
			deniedAsExpected := want || errors.Is(lockErr, groups.ErrAccessDenied)
			if (resolveErr == nil) != want || (lockErr == nil) != want || !deniedAsExpected || available != want {
				t.Errorf("%s/%s: link usable %t, lock allowed %t, available %t; want all %t",
					role, status, resolveErr == nil, lockErr == nil, available, want)
			}
		}
	}
}
