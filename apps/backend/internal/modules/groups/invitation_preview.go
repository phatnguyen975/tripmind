package groups

import (
	"context"
	"errors"
	"time"
)

// InvitationGroupPreview is what a member may see of a group before joining:
// its name and how many memberships it has, and nothing that names a member.
type InvitationGroupPreview struct {
	GroupName   string
	MemberCount int
}

// InvitationPreviewStore reads what a preview shows.
type InvitationPreviewStore interface {
	InvitationLookup
	// GroupPreview returns the group's name and its number of memberships.
	GroupPreview(ctx context.Context, groupID string) (InvitationGroupPreview, error)
}

// InvitationPreview lets an eligible member see the group behind a link.
type InvitationPreview struct {
	Store InvitationPreviewStore
	// Now is the clock that judges expiry; it defaults to the system clock.
	Now func() time.Time
	// Attempts counts and limits preview attempts per account. Production
	// wiring always sets it; nil means no limit.
	Attempts InvitationAttemptLimiter
}

// Preview returns the group's name and member count while the token's link is
// usable at the clock's instant, and ErrInvitationUnusable otherwise, with no
// group details. It changes nothing. The token is resolved by the same
// InvitationResolver the join uses, at an instant from the injectable clock, so
// expired, revoked, replaced, unknown and suspended-organizer links all give
// the one answer. The member count is every membership, suspended members
// included, as the group view lists them. The attempt is counted against the
// account's preview limit after the eligibility check and before the token is
// resolved, so every outcome of a counted request, a missing link included,
// uses the budget, and an account over its limit learns nothing about the token.
func (p InvitationPreview) Preview(ctx context.Context, actor Actor, token string) (InvitationGroupPreview, error) {
	if !Eligible(actor) {
		return InvitationGroupPreview{}, ErrAccessDenied
	}
	if p.Store == nil {
		return InvitationGroupPreview{}, errors.New("invitation store is not configured")
	}
	now := clockNow(p.Now)
	if p.Attempts != nil {
		if err := p.Attempts.Take(ctx, actor.AccountID, AttemptPreview, now); err != nil {
			return InvitationGroupPreview{}, err
		}
	}
	groupID, err := InvitationResolver{Store: p.Store}.Resolve(ctx, token, now.Truncate(time.Second))
	if err != nil {
		return InvitationGroupPreview{}, err
	}
	return p.Store.GroupPreview(ctx, groupID)
}
