package publishing

import (
	"context"
	"crypto/sha256"
	"errors"
	"regexp"
	"time"
)

// Stable application errors of the publishing operations.
var (
	// ErrAccessDenied reports an account that may not perform the operation:
	// only active member accounts publish, edit or withdraw moments.
	ErrAccessDenied = errors.New("access denied")
	// ErrInvalidIdempotencyKey reports a missing or malformed key.
	ErrInvalidIdempotencyKey = errors.New("invalid idempotency key")
	// ErrInvalidRequest reports a request whose body the transport layer found
	// malformed and whose key is not bound. The transport layer reports the
	// fields it found.
	ErrInvalidRequest = errors.New("invalid request")
	// ErrIdempotencyKeyReused reports a key that already belongs to an accepted
	// request of the same account with different content.
	ErrIdempotencyKeyReused = errors.New("idempotency key reused")
	// ErrPostNotFound reports that no visible post has the identifier.
	ErrPostNotFound = errors.New("post not found")
)

// InvalidContentError rejects a moment whose content breaks the content rule.
type InvalidContentError struct {
	Fields []FieldError
}

func (e *InvalidContentError) Error() string { return "invalid moment content" }

const (
	roleMember   = "member"
	statusActive = "active"
	// KindMoment is the publication workflow of member moments.
	KindMoment = "moment"
)

// Actor is the signed-in account an operation acts for. It comes only from the
// verified session, never from a request body.
type Actor struct {
	AccountID string
	Role      string
	Status    string
}

// Eligible reports whether the actor is an active member, the only account that
// publishes, edits or withdraws moments.
func Eligible(actor Actor) bool {
	return actor.AccountID != "" && actor.Role == roleMember && actor.Status == statusActive
}

// Active reports whether the actor is an active account of any role, which is
// eligible to like and comment on visible posts.
func Active(actor Actor) bool {
	return actor.AccountID != "" && actor.Status == statusActive
}

// idempotencyKeyShape is the contract's Idempotency-Key: 16 to 128 letters,
// digits, hyphens or underscores.
var idempotencyKeyShape = regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`)

// ValidIdempotencyKey reports whether key has the documented shape.
func ValidIdempotencyKey(key string) bool { return idempotencyKeyShape.MatchString(key) }

// Author is the public identity of the account that wrote a post. No account
// identifier, role or email is exposed.
type Author struct {
	DisplayName string
	// AvatarURL is nil when the default avatar applies.
	AvatarURL *string
}

// Viewer is the requester's own state on a post.
type Viewer struct {
	LikedByMe   bool
	CanEdit     bool
	CanWithdraw bool
}

// Post is a visible post as readers see it.
type Post struct {
	ID       string
	Kind     string
	Revision int64
	Author   Author
	// Content is the current revision's document.
	Content []byte
	// Images is the ordered gallery for promotion posts (empty for moments).
	Images []PromotionImage
	// PublishedAt is the original publication time; edits do not change it.
	PublishedAt time.Time
	// EditedAt is the latest edit, or nil when the post was never edited.
	EditedAt     *time.Time
	LikeCount    int64
	CommentCount int64
	// Viewer is nil unless the requester is an active session.
	Viewer *Viewer
}

// NewMoment is a moment to publish as revision 1.
type NewMoment struct {
	AuthorID  string
	CreateKey string
	Digest    [sha256.Size]byte
	Content   []byte
	At        time.Time
}

// BoundMoment is the moment a creation key belongs to.
type BoundMoment struct {
	// Digest is the digest of the request that created the moment.
	Digest [sha256.Size]byte
	// Post is the moment as it is now, or nil when it is no longer visible.
	Post *Post
}

// MomentStore persists moments. Every operation is scoped by the author the
// caller passes; none takes an author from request input.
type MomentStore interface {
	// FindMomentByKey returns the moment the author's key is bound to.
	FindMomentByKey(ctx context.Context, authorID, key string) (BoundMoment, bool, error)
	// PublishMoment publishes the moment and its revision 1 in one
	// transaction, binding the key only on acceptance. When a moment with the
	// key already exists, including one a concurrent request just committed,
	// nothing is created and that moment is returned with created false.
	PublishMoment(ctx context.Context, moment NewMoment) (bound BoundMoment, created bool, err error)
}
