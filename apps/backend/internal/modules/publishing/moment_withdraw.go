package publishing

import (
	"context"
	"errors"
)

// errWithdrawNotApplied reports a write that changed nothing although the
// moment still matched the withdrawal, which no concurrent request explains.
var errWithdrawNotApplied = errors.New("withdrawal was not applied")

// WithdrawStore persists moment withdrawals and reads the moment a withdrawal
// targets.
type WithdrawStore interface {
	PostStore
	// HasWithdrawnMoment reports whether the moment is a moment the member
	// already withdrew. It is scoped to the member: another member's withdrawn
	// moment is not theirs.
	HasWithdrawnMoment(ctx context.Context, postID, memberID string) (bool, error)
	// WithdrawMoment withdraws the member's visible moment in one statement,
	// keeping its revisions, likes and comments. applied is false, and nothing
	// changes, when the moment is not visible or is not the member's.
	WithdrawMoment(ctx context.Context, postID, memberID string) (applied bool, err error)
}

// MomentWithdrawer withdraws moments for their authors.
type MomentWithdrawer struct {
	Store WithdrawStore
}

// Withdraw withdraws the actor's moment. Checks run in the contract order:
// access, a moment the actor already withdrew (success, with no change), the
// moment, then its author. A rejected withdrawal changes nothing.
func (w MomentWithdrawer) Withdraw(ctx context.Context, actor Actor, postID string) error {
	if !Eligible(actor) {
		return ErrAccessDenied
	}
	if !postIDShape.MatchString(postID) {
		return ErrPostNotFound
	}
	if w.Store == nil {
		return errStoreNotConfigured
	}
	if done, err := w.check(ctx, actor, postID); err != nil || done {
		return err
	}
	applied, err := w.Store.WithdrawMoment(ctx, postID, actor.AccountID)
	if err != nil {
		return err
	}
	if applied {
		return nil
	}
	// A concurrent request changed the moment between the check and the write.
	// Answer from a fresh check: a concurrent withdrawal by the same author is
	// this one's replay.
	if done, err := w.check(ctx, actor, postID); err != nil || done {
		return err
	}
	return errWithdrawNotApplied
}

// check reports done when the actor already withdrew the moment, and otherwise
// the first rule the moment breaks: not found, or not the actor's. A visible
// moment of the actor passes with done false.
func (w MomentWithdrawer) check(ctx context.Context, actor Actor, postID string) (done bool, err error) {
	withdrawn, err := w.Store.HasWithdrawnMoment(ctx, postID, actor.AccountID)
	if err != nil {
		return false, err
	}
	if withdrawn {
		return true, nil
	}
	post, found, err := w.Store.FindVisiblePost(ctx, postID, actor.AccountID)
	if err != nil {
		return false, err
	}
	if !found {
		// The two reads are separate statements: the author's own concurrent
		// withdrawal can commit between them and hide the moment from the
		// second. Withdrawn is final, so asking again settles it.
		withdrawn, err := w.Store.HasWithdrawnMoment(ctx, postID, actor.AccountID)
		if err != nil {
			return false, err
		}
		if withdrawn {
			return true, nil
		}
		return false, ErrPostNotFound
	}
	if post.Kind != KindMoment {
		return false, ErrPostNotFound
	}
	if post.Viewer == nil || !post.Viewer.CanWithdraw {
		return false, ErrNotAuthor
	}
	return false, nil
}
