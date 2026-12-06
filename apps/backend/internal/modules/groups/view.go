package groups

import (
	"context"
	"errors"
	"regexp"
	"strings"
)

// ErrGroupNotFound reports a group the requester cannot see: it does not
// exist, the identifier is malformed or the requester is not a member. The
// three cases are deliberately one error so no caller can tell them apart.
var ErrGroupNotFound = errors.New("group not found")

// ViewStore reads a group as one of its members sees it.
type ViewStore interface {
	// GroupForMember returns the group for a member and ErrGroupNotFound for
	// anyone else. It is the membership check later group operations reuse.
	GroupForMember(ctx context.Context, groupID, accountID string) (Group, error)
}

// GroupView lets a member read a group.
type GroupView struct {
	Store ViewStore
}

// groupIDPattern is the hyphenated 8-4-4-4-12 form the contract documents.
// Anything else, including forms PostgreSQL would also parse, is not a group
// identifier.
var groupIDPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// CanonicalGroupID returns the lower-case form of a group identifier and
// reports whether the text is one.
func CanonicalGroupID(raw string) (string, bool) {
	if !groupIDPattern.MatchString(raw) {
		return "", false
	}
	return strings.ToLower(raw), true
}

// View returns the group to an eligible member. A malformed identifier is
// answered like a missing group without reading anything.
func (v GroupView) View(ctx context.Context, actor Actor, groupID string) (Group, error) {
	if !Eligible(actor) {
		return Group{}, ErrAccessDenied
	}
	id, ok := CanonicalGroupID(groupID)
	if !ok {
		return Group{}, ErrGroupNotFound
	}
	if v.Store == nil {
		return Group{}, errors.New("group store is not configured")
	}
	return v.Store.GroupForMember(ctx, id, actor.AccountID)
}
