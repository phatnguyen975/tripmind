package groups

import (
	"context"
	"errors"
)

// GroupMyCap lets a member set, change and clear their own personal cap.
type GroupMyCap struct {
	Store GroupLocker
}

// Replace stores the requester's own cap, or clears it when capVnd is nil, and
// returns the limits the requester sees afterwards. The cap owner is always the
// actor: the operation takes no other member, so nobody can change anyone
// else's cap. Any member of the group may call it, not only the organizer, and
// the cap may exceed the group budget. Checks that need no stored state come
// first, so a bad amount or identifier never touches the database; the change
// then runs under the shared group-row lock, so changes by different members
// are all kept.
func (m GroupMyCap) Replace(ctx context.Context, actor Actor, groupID string, capVnd *int64) (Limits, error) {
	if !Eligible(actor) {
		return Limits{}, ErrAccessDenied
	}
	id, ok := CanonicalGroupID(groupID)
	if !ok {
		return Limits{}, ErrGroupNotFound
	}
	if capVnd != nil && !ValidBudget(*capVnd) {
		return Limits{}, ErrInvalidCap
	}
	if m.Store == nil {
		return Limits{}, errors.New("group store is not configured")
	}
	var limits Limits
	err := m.Store.WithGroupLock(ctx, id, actor.AccountID, func(ctx context.Context, group GroupChange) error {
		if err := group.SetMyCap(ctx, capVnd); err != nil {
			return err
		}
		updated, err := group.Group(ctx)
		limits = updated.Limits
		return err
	})
	if err != nil {
		return Limits{}, err
	}
	return limits, nil
}
