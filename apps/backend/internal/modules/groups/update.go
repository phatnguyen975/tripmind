package groups

import (
	"context"
	"errors"
	"time"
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
	// SetBudget stores an already validated group budget in whole VND.
	SetBudget(ctx context.Context, vnd int64) error
	// SetMyCap stores, or with nil clears, the requester's own personal cap.
	// The owner is always the requester; no caller can name another member.
	SetMyCap(ctx context.Context, vnd *int64) error
	// IssueInvitation revokes the group's open link, including one that has
	// expired, and stores the new link created by the requester.
	IssueInvitation(ctx context.Context, invitation NewInvitation) error
	// RevokeInvitation revokes the group's open link, including one that has
	// expired. It changes nothing when no link is open.
	RevokeInvitation(ctx context.Context, at time.Time) error
	// InvitationExpiry reports the expiry of the group's open link and whether
	// that link is still live at the given instant.
	InvitationExpiry(ctx context.Context, at time.Time) (expiresAt time.Time, live bool, err error)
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

// GroupUpdates are the fields of a group the organizer asks to change. A nil
// field is left unchanged.
type GroupUpdates struct {
	Name      *string
	BudgetVnd *int64
}

// GroupUpdate lets an organizer change a group's name and budget.
type GroupUpdate struct {
	Store GroupLocker
}

// Update applies the changes and returns the group as the organizer sees it.
// Checks that need no stored state come first, so a bad name, budget or
// identifier never touches the database, and every sent field is validated
// before any is applied. Inside the lock, membership decides between not found
// and organizer required, so a non-member can never learn that a group exists;
// the changes then apply completely or not at all.
func (u GroupUpdate) Update(ctx context.Context, actor Actor, groupID string, updates GroupUpdates) (Group, error) {
	if !Eligible(actor) {
		return Group{}, ErrAccessDenied
	}
	id, ok := CanonicalGroupID(groupID)
	if !ok {
		return Group{}, ErrGroupNotFound
	}
	var name string
	if updates.Name != nil {
		if name, ok = NormalizeName(*updates.Name); !ok {
			return Group{}, ErrInvalidName
		}
	}
	if updates.BudgetVnd != nil && !ValidBudget(*updates.BudgetVnd) {
		return Group{}, ErrInvalidBudget
	}
	if u.Store == nil {
		return Group{}, errors.New("group store is not configured")
	}
	var updated Group
	err := u.Store.WithGroupLock(ctx, id, actor.AccountID, func(ctx context.Context, group GroupChange) error {
		if !group.IsOrganizer() {
			return ErrOrganizerRequired
		}
		if updates.Name != nil {
			if err := group.SetName(ctx, name); err != nil {
				return err
			}
		}
		if updates.BudgetVnd != nil {
			if err := group.SetBudget(ctx, *updates.BudgetVnd); err != nil {
				return err
			}
		}
		var err error
		updated, err = group.Group(ctx)
		return err
	})
	if err != nil {
		return Group{}, err
	}
	return updated, nil
}
