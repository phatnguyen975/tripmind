package publishing

import (
	"context"
	"regexp"
)

// postIDShape is the contract's post identifier: a UUID in its canonical
// hyphenated form. Anything else cannot name a post.
var postIDShape = regexp.MustCompile(`^[0-9A-Fa-f]{8}-[0-9A-Fa-f]{4}-[0-9A-Fa-f]{4}-[0-9A-Fa-f]{4}-[0-9A-Fa-f]{12}$`)

// PostStore reads visible posts. A post is visible while it is published and
// its author's account is active.
type PostStore interface {
	// FindVisiblePost returns the visible post with its counts. viewerID is the
	// signed-in account whose like state the post carries, or empty for a
	// signed-out reader. found is false for an unknown or hidden post.
	FindVisiblePost(ctx context.Context, postID, viewerID string) (post Post, found bool, err error)
}

// PostReader reads one visible post for any reader.
type PostReader struct {
	Store PostStore
}

// Read returns the visible post. viewer is the active session account, or nil
// for a signed-out reader, including one whose token is invalid or whose
// account is not active. The author is not special: a withdrawn moment or a
// post by a suspended author is not found for everyone.
func (r PostReader) Read(ctx context.Context, postID string, viewer *Actor) (Post, error) {
	if !postIDShape.MatchString(postID) {
		return Post{}, ErrPostNotFound
	}
	if r.Store == nil {
		return Post{}, errStoreNotConfigured
	}
	viewerID := ""
	if viewer != nil {
		viewerID = viewer.AccountID
	}
	post, found, err := r.Store.FindVisiblePost(ctx, postID, viewerID)
	if err != nil {
		return Post{}, err
	}
	if !found {
		return Post{}, ErrPostNotFound
	}
	return post, nil
}
