package accounts

import (
	"context"
	"errors"
	"time"
)

// GoogleLink attaches the Google identity proven by a linking continuation to
// the authenticated member without changing the current session.
type GoogleLink struct {
	Store         GoogleStore
	Continuations GoogleContinuations
}

func (s GoogleLink) Link(ctx context.Context, actor Authority, continuationToken string, now time.Time) error {
	if s.Store == nil {
		return errors.New("google linking is not configured")
	}
	if actor.AccountID == "" || actor.Role != RoleMember || actor.Status != StatusActive {
		return ErrGoogleAccessDenied
	}
	continuation, err := s.Continuations.Parse(continuationToken, now)
	if err != nil || continuation.Purpose != GoogleLinkContinuationPurpose || continuation.AccountID != actor.AccountID {
		return ErrGoogleLinkRejected
	}
	now = now.UTC().Truncate(time.Microsecond)

	return s.Store.WithGoogleTransaction(ctx, func(tx GoogleTransaction) error {
		if err := tx.LockGoogleIdentity(ctx, continuation.Subject); err != nil {
			return err
		}
		account, err := tx.LockGoogleAccount(ctx, actor.AccountID)
		if errors.Is(err, ErrGoogleAccountNotFound) {
			return ErrGoogleLinkRejected
		}
		if err != nil {
			return err
		}
		if account.Role != RoleMember || account.Status != StatusActive {
			return ErrGoogleAccessDenied
		}

		linked, err := tx.FindGoogleIdentity(ctx, continuation.Subject)
		switch {
		case err == nil:
			if linked.AccountID != actor.AccountID {
				return ErrGoogleLinkConflict
			}
			return nil
		case !errors.Is(err, ErrGoogleIdentityNotFound):
			return err
		}

		if _, err := tx.FindGoogleIdentityByAccount(ctx, actor.AccountID); err == nil {
			return ErrGoogleLinkConflict
		} else if !errors.Is(err, ErrGoogleIdentityNotFound) {
			return err
		}
		bound, err := tx.BindGoogleIdentity(ctx, continuation.Subject, actor.AccountID, now)
		if err != nil {
			return err
		}
		if !bound {
			return ErrGoogleLinkConflict
		}
		return nil
	})
}
