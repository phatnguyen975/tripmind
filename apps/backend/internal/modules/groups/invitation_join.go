package groups

import (
	"context"
	"crypto/sha256"
	"errors"
	"time"
)

// InvitationJoinRequest is one join to apply inside a single transaction.
type InvitationJoinRequest struct {
	GroupID   string
	AccountID string
	// Digest is the digest of the token the joiner presented.
	Digest [sha256.Size]byte
	// At is the instant the link is judged at and the joiner's join time.
	At time.Time
}

// JoinedGroup is the group as the joiner now sees it, and whether this join
// created the membership.
type JoinedGroup struct {
	Group   Group
	Created bool
}

// InvitationJoinStore applies a join.
type InvitationJoinStore interface {
	InvitationLookup
	// JoinGroup applies the join in one transaction.
	JoinGroup(ctx context.Context, join InvitationJoinRequest) (JoinedGroup, error)
}

// InvitationJoin lets an eligible member join a group through a link.
type InvitationJoin struct {
	Store InvitationJoinStore
	// Now is the clock that judges expiry; it defaults to the system clock.
	Now func() time.Time
	// Attempts counts and limits join attempts per account. Production wiring
	// always sets it; nil means no limit.
	Attempts InvitationAttemptLimiter
}

// Join adds the actor to the group behind the token and reports whether the
// membership is new. The token is first resolved at the clock's instant; the
// store then applies the join in one transaction that locks the group row and
// judges the link, the organizer, the joiner's eligibility and any existing
// membership again, so a link revoked or replaced while the join waited for
// the lock rejects it. An unusable link is ErrInvitationUnusable even for a
// current member; otherwise a current member gets their membership back
// unchanged, and anyone else joins with no personal cap. The attempt is counted
// against the account's join limit after the eligibility check and before the
// token is resolved, in its own commit ahead of the group lock, so a later 404,
// 409 or rollback never removes it.
func (j InvitationJoin) Join(ctx context.Context, actor Actor, token string) (JoinedGroup, error) {
	if !Eligible(actor) {
		return JoinedGroup{}, ErrAccessDenied
	}
	if j.Store == nil {
		return JoinedGroup{}, errors.New("invitation store is not configured")
	}
	now := clockNow(j.Now)
	if j.Attempts != nil {
		if err := j.Attempts.Take(ctx, actor.AccountID, AttemptJoin, now); err != nil {
			return JoinedGroup{}, err
		}
	}
	at := now.Truncate(time.Second)
	groupID, err := InvitationResolver{Store: j.Store}.Resolve(ctx, token, at)
	if err != nil {
		return JoinedGroup{}, err
	}
	joined, err := j.Store.JoinGroup(ctx, InvitationJoinRequest{
		GroupID: groupID, AccountID: actor.AccountID, Digest: InvitationDigest(token), At: at,
	})
	if err != nil {
		return JoinedGroup{}, err
	}
	return joined, nil
}
