package publishing

import (
	"context"
	"errors"
	"time"
)

// errStoreNotConfigured reports a publisher built without its store.
var errStoreNotConfigured = errors.New("moment store is not configured")

// MomentPublisher publishes moments for active members.
type MomentPublisher struct {
	Store MomentStore
	Now   func() time.Time
}

// PublishOutcome is the result of a publish request.
type PublishOutcome struct {
	Post Post
	// Replayed is true when the key already belonged to an accepted moment with
	// the same content: nothing was created and Post is that moment as it is now.
	Replayed bool
}

// Publish publishes a moment, or replays the one the key already belongs to.
// Checks run in the contract order: access, the key's shape, then the key's
// binding (replay, a moment no longer visible, or reuse), then content. A
// request that is rejected binds no key.
func (p MomentPublisher) Publish(ctx context.Context, actor Actor, key string, document []byte) (PublishOutcome, error) {
	if !Eligible(actor) {
		return PublishOutcome{}, ErrAccessDenied
	}
	if !ValidIdempotencyKey(key) {
		return PublishOutcome{}, ErrInvalidIdempotencyKey
	}
	if p.Store == nil {
		return PublishOutcome{}, errStoreNotConfigured
	}
	content, fields := ValidateMomentContent(document)

	bound, found, err := p.Store.FindMomentByKey(ctx, actor.AccountID, key)
	if err != nil {
		return PublishOutcome{}, err
	}
	if found {
		return replay(bound, content, fields)
	}
	if len(fields) > 0 {
		// A rejected request binds no key.
		return PublishOutcome{}, &InvalidContentError{Fields: fields}
	}

	now := time.Now
	if p.Now != nil {
		now = p.Now
	}
	bound, created, err := p.Store.PublishMoment(ctx, NewMoment{
		AuthorID: actor.AccountID, CreateKey: key, Digest: content.Digest, Content: content.Document,
		At: now().UTC().Truncate(time.Microsecond),
	})
	if err != nil {
		return PublishOutcome{}, err
	}
	if !created {
		// A concurrent request bound the key first: this one is its replay, or
		// a conflict when the content differs.
		return replay(bound, content, fields)
	}
	if bound.Post == nil {
		return PublishOutcome{}, errors.New("published moment was not returned")
	}
	return PublishOutcome{Post: *bound.Post}, nil
}

// replay resolves a request whose key already belongs to an accepted moment. A
// request with different or invalid content is a conflict, whatever the
// moment's visibility; one with the same content returns the moment as it is
// now, or not found once it is no longer visible.
func replay(bound BoundMoment, content MomentContent, fields []FieldError) (PublishOutcome, error) {
	if len(fields) > 0 || bound.Digest != content.Digest {
		return PublishOutcome{}, ErrIdempotencyKeyReused
	}
	if bound.Post == nil {
		return PublishOutcome{}, ErrPostNotFound
	}
	return PublishOutcome{Post: *bound.Post, Replayed: true}, nil
}
