package groups

import (
	"context"
	"errors"
)

// ErrOrganizerRequired reports a member of the group who is not its organizer
// asking for a change only the organizer may make.
var ErrOrganizerRequired = errors.New("group organizer required")

// GroupChange is one group held under its row lock for the rest of a single
// change. Later group changes extend it with their own writes.
type GroupChange interface {
	// IsOrganizer reports whether the requester organizes the group.
	IsOrganizer() bool
	// SetName stores an already validated name.
	SetName(ctx context.Context, name string) error
	// Group reads the group as the requester sees it, including this change.
	Group(ctx context.Context) (Group, error)
}

// GroupLocker is the shared group-row lock. Every change to a group runs
// through it, so changes to one group apply one at a time and the last
// accepted value is kept.
type GroupLocker interface {
	// WithGroupLock locks the group row for a requester who belongs to it and
	// runs change; the change and the lock end together, and a failure of
	// change leaves nothing applied. A requester who does not belong to the
	// group, or a group that does not exist, gets ErrGroupNotFound without
	// change running. An account that is no longer eligible gets
	// ErrAccessDenied.
	WithGroupLock(ctx context.Context, groupID, accountID string, change func(context.Context, GroupChange) error) error
}

// GroupRename lets an organizer rename a group.
type GroupRename struct {
	Store GroupLocker
}

// Rename renames the group and returns it as the organizer sees it. Checks that
// need no stored state come first, so a bad name or identifier never touches
// the database. Inside the lock, membership decides between not found and
// organizer required, so a non-member can never learn that a group exists.
func (r GroupRename) Rename(ctx context.Context, actor Actor, groupID, name string) (Group, error) {
	if !Eligible(actor) {
		return Group{}, ErrAccessDenied
	}
	id, ok := CanonicalGroupID(groupID)
	if !ok {
		return Group{}, ErrGroupNotFound
	}
	trimmed, ok := NormalizeName(name)
	if !ok {
		return Group{}, ErrInvalidName
	}
	if r.Store == nil {
		return Group{}, errors.New("group store is not configured")
	}
	var renamed Group
	err := r.Store.WithGroupLock(ctx, id, actor.AccountID, func(ctx context.Context, group GroupChange) error {
		if !group.IsOrganizer() {
			return ErrOrganizerRequired
		}
		if err := group.SetName(ctx, trimmed); err != nil {
			return err
		}
		var err error
		renamed, err = group.Group(ctx)
		return err
	})
	if err != nil {
		return Group{}, err
	}
	return renamed, nil
}
