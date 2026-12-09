package publishing

import "context"

// LikeState is the requester's like state and active like count on a post.
type LikeState struct {
	PostID    string
	LikeCount int64
	LikedByMe bool
}

// LikeStore persists post likes. Every operation is scoped by the account the
// caller passes; none takes an account from request input.
type LikeStore interface {
	// LikePost records the account's like on a visible post and returns the
	// updated active like count.
	LikePost(ctx context.Context, accountID, postID string) (LikeState, error)
	// UnlikePost removes the account's like from a visible post and returns
	// the updated active like count.
	UnlikePost(ctx context.Context, accountID, postID string) (LikeState, error)
}

// PostLiker adds the requester's like to a visible post.
type PostLiker struct {
	Store LikeStore
}

// Like records the requester's like on postID. Any active account of any role
// may like a visible post.
func (l PostLiker) Like(ctx context.Context, actor Actor, postID string) (LikeState, error) {
	if !Active(actor) {
		return LikeState{}, ErrAccessDenied
	}
	if !postIDShape.MatchString(postID) {
		return LikeState{}, ErrPostNotFound
	}
	if l.Store == nil {
		return LikeState{}, errStoreNotConfigured
	}
	return l.Store.LikePost(ctx, actor.AccountID, postID)
}

// Unlike removes the requester's like from postID. Any active account of any
// role may unlike a visible post.
func (l PostLiker) Unlike(ctx context.Context, actor Actor, postID string) (LikeState, error) {
	if !Active(actor) {
		return LikeState{}, ErrAccessDenied
	}
	if !postIDShape.MatchString(postID) {
		return LikeState{}, ErrPostNotFound
	}
	if l.Store == nil {
		return LikeState{}, errStoreNotConfigured
	}
	return l.Store.UnlikePost(ctx, actor.AccountID, postID)
}
