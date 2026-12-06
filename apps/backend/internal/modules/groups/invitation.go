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
	id, err := checkInvitationAccess(actor, groupID, i.Store)
	if err != nil {
		return IssuedInvitation{}, err
	}
	days := InvitationDefaultDays
	if expiresInDays != nil {
		days = *expiresInDays
	}
	if !ValidInvitationDays(days) {
		return IssuedInvitation{}, ErrInvalidExpiry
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

// clockNow reads the clock as a UTC instant, keeping its sub-second part for
// the callers that need it, such as the time left in an attempt window.
func clockNow(now func() time.Time) time.Time {
	if now == nil {
		now = time.Now
	}
	return now().UTC()
}

// invitationInstant reads the clock as a whole-second UTC instant, the
// precision links are stored and reported with.
func invitationInstant(now func() time.Time) time.Time {
	return clockNow(now).Truncate(time.Second)
}

// InvitationStatus is the organizer's view of the group's link. It never
// carries the token or its digest.
type InvitationStatus struct {
	Live bool
	// ExpiresAt is set only while Live.
	ExpiresAt time.Time
}

// InvitationStatusRead lets an organizer read whether the group has a live
// link and when it expires.
type InvitationStatusRead struct {
	Store GroupLocker
	// Now is the clock that judges expiry; it defaults to the system clock.
	Now func() time.Time
}

// Status reports the group's link as live, with its expiry, while the open
// link has not expired at the clock's instant, and otherwise as not live.
func (r InvitationStatusRead) Status(ctx context.Context, actor Actor, groupID string) (InvitationStatus, error) {
	id, err := checkInvitationAccess(actor, groupID, r.Store)
	if err != nil {
		return InvitationStatus{}, err
	}
	at := invitationInstant(r.Now)
	var status InvitationStatus
	err = r.Store.WithGroupLock(ctx, id, actor.AccountID, func(ctx context.Context, group GroupChange) error {
		if !group.IsOrganizer() {
			return ErrOrganizerRequired
		}
		expiresAt, live, err := group.InvitationExpiry(ctx, at)
		if err != nil {
			return err
		}
		if live {
			status = InvitationStatus{Live: true, ExpiresAt: expiresAt}
		}
		return nil
	})
	if err != nil {
		return InvitationStatus{}, err
	}
	return status, nil
}

// InvitationRevoke lets an organizer revoke the group's link.
type InvitationRevoke struct {
	Store GroupLocker
	// Now is the clock for the revocation time; it defaults to the system clock.
	Now func() time.Time
}

// Revoke revokes the group's open link under the group-row lock, including an
// open link that has already expired. It succeeds without change when no link
// is open, so retries are safe.
func (r InvitationRevoke) Revoke(ctx context.Context, actor Actor, groupID string) error {
	id, err := checkInvitationAccess(actor, groupID, r.Store)
	if err != nil {
		return err
	}
	at := invitationInstant(r.Now)
	return r.Store.WithGroupLock(ctx, id, actor.AccountID, func(ctx context.Context, group GroupChange) error {
		if !group.IsOrganizer() {
			return ErrOrganizerRequired
		}
		return group.RevokeInvitation(ctx, at)
	})
}

// checkInvitationAccess runs the checks that need no stored state, so a bad
// identifier or an account that cannot use groups never touches the database.
// It returns the canonical group identifier.
func checkInvitationAccess(actor Actor, groupID string, store GroupLocker) (string, error) {
	if !Eligible(actor) {
		return "", ErrAccessDenied
	}
	id, ok := CanonicalGroupID(groupID)
	if !ok {
		return "", ErrGroupNotFound
	}
	if store == nil {
		return "", errors.New("group store is not configured")
	}
	return id, nil
}

// ErrInvitationUnusable is the one answer for every token that cannot admit
// anyone: unknown, malformed, replaced, revoked, expired, or belonging to a
// group whose organizer is not an active member. It carries no group details
// and does not say which case applied.
var ErrInvitationUnusable = errors.New("invitation link is not usable")

// InvitationLookup finds the group a link belongs to by the digest of its token.
type InvitationLookup interface {
	// UsableInvitationGroup returns the identifier of the group whose open link
	// has this digest, provided the link is not revoked, at is before its
	// expiry and the group's organizer is currently an active member account.
	// It returns ErrInvitationUnusable when no link qualifies.
	UsableInvitationGroup(ctx context.Context, digest [sha256.Size]byte, at time.Time) (string, error)
}

// InvitationResolver resolves a received token to the group it admits to. The
// HTTP preview and join of FEAT-003-T04 reuse it.
type InvitationResolver struct {
	Store InvitationLookup
}

// Resolve returns the group the token's link belongs to while the link is
// usable at the given instant, and ErrInvitationUnusable otherwise. The instant
// is a parameter, not the database clock, so callers and tests control it. A
// token that cannot be one of ours is refused without a lookup.
func (r InvitationResolver) Resolve(ctx context.Context, token string, at time.Time) (string, error) {
	if !ValidInvitationToken(token) {
		return "", ErrInvitationUnusable
	}
	if r.Store == nil {
		return "", errors.New("invitation store is not configured")
	}
	groupID, err := r.Store.UsableInvitationGroup(ctx, InvitationDigest(token), at)
	if err != nil {
		return "", err
	}
	return groupID, nil
}

// The published token schema: 16 to 128 characters of the base64url alphabet.
const (
	invitationTokenMinLength = 16
	invitationTokenMaxLength = 128
)

// ValidInvitationToken reports whether token has the published shape: 16 to 128
// characters of the base64url alphabet. Callers use it to refuse anything else
// before the token is hashed or looked up.
func ValidInvitationToken(token string) bool {
	if len(token) < invitationTokenMinLength || len(token) > invitationTokenMaxLength {
		return false
	}
	for i := range len(token) {
		c := token[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '-', c == '_':
		default:
			return false
		}
	}
	return true
}
