package groups

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// AttemptAction names what an invitation attempt counts toward. Preview and
// join have independent limits.
type AttemptAction string

const (
	AttemptPreview AttemptAction = "preview"
	AttemptJoin    AttemptAction = "join"
)

// ErrRateLimited reports an account that has used up its invitation attempts
// for the current window. The concrete error carries when to try again.
var ErrRateLimited = errors.New("too many invitation attempts")

// InvitationAttemptLimiter counts one attempt by an account and refuses it past
// the account's limit.
type InvitationAttemptLimiter interface {
	// Take counts an attempt at the instant now and returns an error that
	// matches ErrRateLimited when the attempt is over the limit.
	Take(ctx context.Context, accountID string, action AttemptAction, now time.Time) error
}

// InvitationAttemptCounter stores attempt counts per account, action and fixed
// window.
type InvitationAttemptCounter interface {
	// CountInvitationAttempt adds one attempt to the window that began at
	// windowStart and returns the count including this attempt. The addition is
	// atomic and commits on its own, so a later failure of the request does not
	// remove it.
	CountInvitationAttempt(ctx context.Context, accountID string, action AttemptAction, windowStart time.Time) (int, error)
}

// InvitationAttemptPolicy is the window and the limit for each action.
type InvitationAttemptPolicy struct {
	Window     time.Duration
	PreviewMax int
	JoinMax    int
}

// InvitationAttemptLimit is the InvitationAttemptLimiter backed by a counter.
type InvitationAttemptLimit struct {
	Store  InvitationAttemptCounter
	Policy InvitationAttemptPolicy
}

// RateLimitedError is the refusal of an attempt over its limit. It matches
// ErrRateLimited and says how long until the window ends.
type RateLimitedError struct {
	retryAfter int
}

func (e RateLimitedError) Error() string { return ErrRateLimited.Error() }

// Is lets errors.Is(err, ErrRateLimited) match.
func (e RateLimitedError) Is(target error) bool { return target == ErrRateLimited }

// RetryAfterSeconds is how long to wait before trying again.
func (e RateLimitedError) RetryAfterSeconds() int { return e.retryAfter }

// Take counts one attempt in the fixed window containing now and refuses it
// once the window's count is over the action's limit. Windows are aligned to
// the Unix epoch and are as long as the policy's window, so every instance
// agrees on where a window starts. The count commits before the caller does
// anything else, so every counted outcome, a refusal included, stays counted.
// RetryAfterSeconds on the refusal is the time left in the window, rounded up
// and at least 1. A failure to count is an error, never an allowed attempt.
func (l InvitationAttemptLimit) Take(ctx context.Context, accountID string, action AttemptAction, now time.Time) error {
	if l.Store == nil {
		return errors.New("invitation attempt store is not configured")
	}
	if l.Policy.Window < time.Second {
		return errors.New("invitation attempt window is not configured")
	}
	var limit int
	switch action {
	case AttemptPreview:
		limit = l.Policy.PreviewMax
	case AttemptJoin:
		limit = l.Policy.JoinMax
	default:
		return fmt.Errorf("unknown invitation attempt action %q", action)
	}
	seconds := int64(l.Policy.Window / time.Second)
	start := time.Unix(now.Unix()/seconds*seconds, 0).UTC()
	count, err := l.Store.CountInvitationAttempt(ctx, accountID, action, start)
	if err != nil {
		return fmt.Errorf("count invitation attempt: %w", err)
	}
	if count <= limit {
		return nil
	}
	left := start.Add(l.Policy.Window).Sub(now)
	return RateLimitedError{retryAfter: max(1, int((left+time.Second-1)/time.Second))}
}
