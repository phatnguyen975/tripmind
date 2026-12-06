package groups

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"io"
	"time"
)

const (
	// InvitationDefaultDays is the expiry used when a request names none.
	InvitationDefaultDays = 7

	invitationTokenBytes = 32
	day                  = 24 * time.Hour
)

// ErrInvalidExpiry reports an invitation expiry other than 1, 7 or 30 days.
var ErrInvalidExpiry = errors.New("invalid invitation expiry")

// ValidInvitationDays reports whether days is an allowed invitation expiry.
func ValidInvitationDays(days int) bool { return days == 1 || days == 7 || days == 30 }

// InvitationDigest is the SHA-256 digest of the token exactly as it is sent to
// members. It is the only form of a token the system stores or looks up.
func InvitationDigest(token string) [sha256.Size]byte { return sha256.Sum256([]byte(token)) }

// NewInvitation is a link to store under the group-row lock. Only the digest of
// the token is ever passed on; the creator is the requester holding the lock.
type NewInvitation struct {
	TokenDigest [sha256.Size]byte
	IssuedAt    time.Time
	ExpiresAt   time.Time
}

// IssuedInvitation is the one answer that carries a usable token.
type IssuedInvitation struct {
	Token     string
	ExpiresAt time.Time
}

// InvitationIssue lets an organizer issue the group's invitation link.
type InvitationIssue struct {
	Store GroupLocker
	// Now is the clock for the issue time; it defaults to the system clock.
	Now func() time.Time
	// Random is the source of token bytes; it defaults to the cryptographic
	// random source.
	Random io.Reader
}

// Issue creates a new link for the group and revokes its open link, so the
// group is left with exactly one open link. expiresInDays nil means the default
// of 7 days. Checks that need no stored state come first, so a bad expiry or
// identifier never touches the database; the revoke and the insert then run
// together under the shared group-row lock, so concurrent issues keep only the
// last one processed. Membership inside the lock decides between not found and
// organizer required, so a non-member never learns that a group exists.
func (i InvitationIssue) Issue(ctx context.Context, actor Actor, groupID string, expiresInDays *int) (IssuedInvitation, error) {
	if !Eligible(actor) {
		return IssuedInvitation{}, ErrAccessDenied
	}
	id, ok := CanonicalGroupID(groupID)
	if !ok {
		return IssuedInvitation{}, ErrGroupNotFound
	}
	days := InvitationDefaultDays
	if expiresInDays != nil {
		days = *expiresInDays
	}
	if !ValidInvitationDays(days) {
		return IssuedInvitation{}, ErrInvalidExpiry
	}
	if i.Store == nil {
		return IssuedInvitation{}, errors.New("group store is not configured")
	}
	source := i.Random
	if source == nil {
		source = rand.Reader
	}
	token, err := newInvitationToken(source)
	if err != nil {
		return IssuedInvitation{}, err
	}
	issuedAt := invitationInstant(i.Now)
	issued := IssuedInvitation{Token: token, ExpiresAt: issuedAt.Add(time.Duration(days) * day)}

	err = i.Store.WithGroupLock(ctx, id, actor.AccountID, func(ctx context.Context, group GroupChange) error {
		if !group.IsOrganizer() {
			return ErrOrganizerRequired
		}
		return group.IssueInvitation(ctx, NewInvitation{
			TokenDigest: InvitationDigest(token), IssuedAt: issuedAt, ExpiresAt: issued.ExpiresAt,
		})
	})
	if err != nil {
		return IssuedInvitation{}, err
	}
	return issued, nil
}

// newInvitationToken reads 32 random bytes and encodes them as unpadded
// base64url, 43 characters.
func newInvitationToken(source io.Reader) (string, error) {
	raw := make([]byte, invitationTokenBytes)
	if _, err := io.ReadFull(source, raw); err != nil {
		return "", errors.New("read invitation token randomness")
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

// invitationInstant reads the clock as a whole-second UTC instant, the
// precision links are stored and reported with.
func invitationInstant(now func() time.Time) time.Time {
	if now == nil {
		now = time.Now
	}
	return now().UTC().Truncate(time.Second)
}
