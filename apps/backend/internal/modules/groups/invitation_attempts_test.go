package groups

import (
	"context"
	"errors"
	"testing"
	"time"
)

type counterStub struct {
	calls  []counterCall
	counts map[counterCall]int
	err    error
}

type counterCall struct {
	account string
	action  AttemptAction
	window  time.Time
}

func (s *counterStub) CountInvitationAttempt(_ context.Context, account string, action AttemptAction, window time.Time) (int, error) {
	call := counterCall{account, action, window}
	s.calls = append(s.calls, call)
	if s.err != nil {
		return 0, s.err
	}
	if s.counts == nil {
		s.counts = map[counterCall]int{}
	}
	s.counts[call]++
	return s.counts[call], nil
}

var testPolicy = InvitationAttemptPolicy{Window: 15 * time.Minute, PreviewMax: 3, JoinMax: 2}

// TestTakeCountsInFixedWindowsAndRefusesPastTheLimit covers T04.4-AC-02 and AC-03.
func TestTakeCountsInFixedWindowsAndRefusesPastTheLimit(t *testing.T) {
	store := &counterStub{}
	limit := InvitationAttemptLimit{Store: store, Policy: testPolicy}
	now := time.Date(2026, 12, 6, 2, 7, 30, 0, time.UTC)

	for i := 1; i <= 3; i++ {
		if err := limit.Take(context.Background(), "minh", AttemptPreview, now); err != nil {
			t.Fatalf("preview %d: %v, want it counted and allowed", i, err)
		}
	}
	err := limit.Take(context.Background(), "minh", AttemptPreview, now)
	var limited interface{ RetryAfterSeconds() int }
	if !errors.Is(err, ErrRateLimited) || !errors.As(err, &limited) || limited.RetryAfterSeconds() != 450 {
		t.Fatalf("fourth preview: %v, want ErrRateLimited with 450 seconds", err)
	}
	wantWindow := time.Date(2026, 12, 6, 2, 0, 0, 0, time.UTC)
	for _, call := range store.calls {
		if call.account != "minh" || call.action != AttemptPreview || !call.window.Equal(wantWindow) {
			t.Fatalf("count call = %+v, want Minh's preview in the window starting %v", call, wantWindow)
		}
	}

	// Join has its own limit and counter; another account is unaffected.
	if err := limit.Take(context.Background(), "minh", AttemptJoin, now); err != nil {
		t.Fatalf("join after previews: %v", err)
	}
	if err := limit.Take(context.Background(), "an", AttemptPreview, now); err != nil {
		t.Fatalf("another account: %v", err)
	}
	if err := limit.Take(context.Background(), "minh", AttemptJoin, now); err != nil {
		t.Fatalf("second join with a limit of 2: %v", err)
	}
	if err := limit.Take(context.Background(), "minh", AttemptJoin, now); !errors.Is(err, ErrRateLimited) {
		t.Fatalf("third join with a limit of 2: %v, want ErrRateLimited", err)
	}

	// The next window starts counting again.
	if err := limit.Take(context.Background(), "minh", AttemptPreview, time.Date(2026, 12, 6, 2, 15, 0, 0, time.UTC)); err != nil {
		t.Fatalf("preview in the next window: %v", err)
	}
}

// TestTakeRoundsRetryAfterUpAndNeverBelowOne covers T04.4-AC-02.
func TestTakeRoundsRetryAfterUpAndNeverBelowOne(t *testing.T) {
	for _, test := range []struct {
		now  time.Time
		want int
	}{
		{time.Date(2026, 12, 6, 2, 7, 30, 0, time.UTC), 450},
		{time.Date(2026, 12, 6, 2, 14, 59, 200_000_000, time.UTC), 1},
		{time.Date(2026, 12, 6, 2, 14, 59, 999_999_999, time.UTC), 1},
		{time.Date(2026, 12, 6, 2, 0, 0, 0, time.UTC), 900},
		{time.Date(2026, 12, 6, 2, 0, 0, 1, time.UTC), 900},
		{time.Date(2026, 12, 6, 2, 10, 0, 500_000_000, time.UTC), 300},
	} {
		limit := InvitationAttemptLimit{Store: &counterStub{}, Policy: InvitationAttemptPolicy{Window: 15 * time.Minute, PreviewMax: 1, JoinMax: 1}}
		if err := limit.Take(context.Background(), "minh", AttemptPreview, test.now); err != nil {
			t.Fatal(err)
		}
		err := limit.Take(context.Background(), "minh", AttemptPreview, test.now)
		var limited interface{ RetryAfterSeconds() int }
		if !errors.As(err, &limited) || limited.RetryAfterSeconds() != test.want {
			t.Errorf("at %v: err = %v, want Retry-After %d", test.now, err, test.want)
		}
	}
}

// TestTakeAlignsWindowsToTheUnixEpoch covers T04.4-AC-02.
func TestTakeAlignsWindowsToTheUnixEpoch(t *testing.T) {
	store := &counterStub{}
	limit := InvitationAttemptLimit{Store: store, Policy: InvitationAttemptPolicy{Window: 7 * time.Minute, PreviewMax: 5, JoinMax: 5}}
	now := time.Date(2026, 12, 6, 2, 7, 30, 0, time.FixedZone("ICT", 7*3600))
	if err := limit.Take(context.Background(), "minh", AttemptPreview, now); err != nil {
		t.Fatal(err)
	}
	want := time.Unix(now.Unix()/420*420, 0).UTC()
	if len(store.calls) != 1 || !store.calls[0].window.Equal(want) || store.calls[0].window.Location() != time.UTC {
		t.Fatalf("window = %+v, want %v", store.calls, want)
	}
}

func TestTakeFailsClosedOnAStoreError(t *testing.T) {
	limit := InvitationAttemptLimit{Store: &counterStub{err: errors.New("database is down")}, Policy: testPolicy}
	if err := limit.Take(context.Background(), "minh", AttemptPreview, issueInstant); err == nil || errors.Is(err, ErrRateLimited) {
		t.Fatalf("err = %v, want the store failure, not a rate limit", err)
	}
	if err := (InvitationAttemptLimit{Policy: testPolicy}).Take(context.Background(), "minh", AttemptPreview, issueInstant); err == nil {
		t.Fatal("a limiter without a store allowed the attempt")
	}
	if err := (InvitationAttemptLimit{Store: &counterStub{}}).Take(context.Background(), "minh", AttemptPreview, issueInstant); err == nil {
		t.Fatal("a limiter without a window allowed the attempt")
	}
}

type limiterStub struct {
	calls []limiterCall
	err   error
}

type limiterCall struct {
	account string
	action  AttemptAction
	now     time.Time
}

func (s *limiterStub) Take(_ context.Context, account string, action AttemptAction, now time.Time) error {
	s.calls = append(s.calls, limiterCall{account, action, now})
	return s.err
}

// TestPreviewCountsTheAttemptBeforeResolving covers T04.4-AC-02 and AC-04.
func TestPreviewCountsTheAttemptBeforeResolving(t *testing.T) {
	store, limiter := newPreviewStub(), &limiterStub{}
	now := issueInstant.Add(789 * time.Millisecond)
	preview := InvitationPreview{Store: store, Now: fixedClock(now), Attempts: limiter}
	if _, err := preview.Preview(context.Background(), memberActor, validToken); err != nil {
		t.Fatal(err)
	}
	if len(limiter.calls) != 1 || limiter.calls[0] != (limiterCall{"member-id", AttemptPreview, now}) {
		t.Fatalf("limiter calls = %+v, want one preview attempt at the unrounded clock instant", limiter.calls)
	}

	// Over the limit: nothing is resolved or read.
	store, limiter = newPreviewStub(), &limiterStub{err: RateLimitedError{retryAfter: 450}}
	_, err := InvitationPreview{Store: store, Now: fixedClock(now), Attempts: limiter}.Preview(context.Background(), memberActor, validToken)
	if !errors.Is(err, ErrRateLimited) || len(store.calls) != 0 || len(store.previews) != 0 {
		t.Fatalf("err = %v, lookups = %d, previews = %d; want a rate limit and no lookup", err, len(store.calls), len(store.previews))
	}

	// An ineligible actor is refused before anything is counted.
	limiter = &limiterStub{}
	_, err = InvitationPreview{Store: newPreviewStub(), Attempts: limiter}.Preview(context.Background(), Actor{AccountID: "a", Role: "admin", Status: "active"}, validToken)
	if !errors.Is(err, ErrAccessDenied) || len(limiter.calls) != 0 {
		t.Fatalf("err = %v, limiter calls = %d; want denied and nothing counted", err, len(limiter.calls))
	}

	// A failure to count is not an allowed attempt.
	limiter = &limiterStub{err: errors.New("database is down")}
	store = newPreviewStub()
	if _, err = (InvitationPreview{Store: store, Attempts: limiter}).Preview(context.Background(), memberActor, validToken); err == nil || len(store.calls) != 0 {
		t.Fatalf("err = %v, lookups = %d; want the failure and no lookup", err, len(store.calls))
	}
}

// TestJoinCountsTheAttemptBeforeResolving covers T04.4-AC-03.
func TestJoinCountsTheAttemptBeforeResolving(t *testing.T) {
	store, limiter := newJoinStub(), &limiterStub{}
	now := issueInstant.Add(250 * time.Millisecond)
	if _, err := (InvitationJoin{Store: store, Now: fixedClock(now), Attempts: limiter}).Join(context.Background(), memberActor, validToken); err != nil {
		t.Fatal(err)
	}
	if len(limiter.calls) != 1 || limiter.calls[0] != (limiterCall{"member-id", AttemptJoin, now}) {
		t.Fatalf("limiter calls = %+v, want one join attempt", limiter.calls)
	}

	store, limiter = newJoinStub(), &limiterStub{err: RateLimitedError{retryAfter: 1}}
	_, err := InvitationJoin{Store: store, Attempts: limiter}.Join(context.Background(), memberActor, validToken)
	if !errors.Is(err, ErrRateLimited) || len(store.calls) != 0 || len(store.joins) != 0 {
		t.Fatalf("err = %v, lookups = %d, joins = %d; want a rate limit and no join", err, len(store.calls), len(store.joins))
	}

	// An attempt that resolves to nothing is still counted.
	store, limiter = newJoinStub(), &limiterStub{}
	store.err = ErrInvitationUnusable
	_, err = InvitationJoin{Store: store, Attempts: limiter}.Join(context.Background(), memberActor, validToken)
	if !errors.Is(err, ErrInvitationUnusable) || len(limiter.calls) != 1 {
		t.Fatalf("err = %v, limiter calls = %d; want unusable after one counted attempt", err, len(limiter.calls))
	}
}
