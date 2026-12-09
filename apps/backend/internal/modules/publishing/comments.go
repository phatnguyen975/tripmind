package publishing

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

// ErrCommentNotFound reports that no visible comment with this identifier
// belongs to the post.
var ErrCommentNotFound = errors.New("comment not found")

// CommentViewer is the requester's own permissions on a comment.
type CommentViewer struct {
	CanDelete bool
}

// Comment is a visible comment on a visible post.
type Comment struct {
	ID        string
	Text      string
	Author    Author
	CreatedAt time.Time
	Viewer    *CommentViewer
}

// NewComment is a validated comment to store.
type NewComment struct {
	PostID    string
	AuthorID  string
	CreateKey string
	Digest    [sha256.Size]byte
	Text      string
	At        time.Time
}

// BoundComment is the comment a creation key belongs to.
type BoundComment struct {
	Digest  [sha256.Size]byte
	Comment *Comment
}

// CommentStore persists and reads post comments.
type CommentStore interface {
	IsPostVisible(ctx context.Context, postID string) (bool, error)
	FindCommentByKey(ctx context.Context, authorID, key string) (BoundComment, bool, error)
	AddComment(ctx context.Context, comment NewComment) (bound BoundComment, created bool, err error)
}

// AddCommentRequest is the input to CommentAdder.Add.
type AddCommentRequest struct {
	PostID        string
	CreateKey     string
	Text          string
	TextPresent   bool
	TextWrongType bool
}

// AddCommentOutcome is the result of CommentAdder.Add.
type AddCommentOutcome struct {
	Comment Comment
	Created bool
}

// CommentAdder validates and stores a plain-text comment on a visible post.
type CommentAdder struct {
	Store CommentStore
	Now   func() time.Time
}

// Add adds a plain-text comment to a visible post for any active account.
func (a CommentAdder) Add(ctx context.Context, actor Actor, req AddCommentRequest) (AddCommentOutcome, error) {
	if !Active(actor) {
		return AddCommentOutcome{}, ErrAccessDenied
	}
	if !ValidIdempotencyKey(req.CreateKey) {
		return AddCommentOutcome{}, ErrInvalidIdempotencyKey
	}
	if !postIDShape.MatchString(req.PostID) {
		return AddCommentOutcome{}, ErrPostNotFound
	}
	if a.Store == nil {
		return AddCommentOutcome{}, errStoreNotConfigured
	}
	visible, err := a.Store.IsPostVisible(ctx, req.PostID)
	if err != nil {
		return AddCommentOutcome{}, err
	}
	if !visible {
		return AddCommentOutcome{}, ErrPostNotFound
	}

	trimmed := strings.TrimSpace(req.Text)
	digest := sha256.Sum256([]byte(req.PostID + "\x00" + trimmed))
	if bound, found, err := a.Store.FindCommentByKey(ctx, actor.AccountID, req.CreateKey); err != nil {
		return AddCommentOutcome{}, err
	} else if found {
		if req.TextWrongType || !req.TextPresent || bound.Digest != digest {
			return AddCommentOutcome{}, ErrIdempotencyKeyReused
		}
		if bound.Comment == nil {
			return AddCommentOutcome{}, ErrPostNotFound
		}
		return AddCommentOutcome{Comment: *bound.Comment, Created: false}, nil
	}

	if req.TextWrongType {
		return AddCommentOutcome{}, &InvalidContentError{Fields: []FieldError{{
			Pointer: "/text",
			Code:    "invalid",
		}}}
	}
	runes := utf8.RuneCountInString(trimmed)
	if !req.TextPresent || runes == 0 {
		return AddCommentOutcome{}, &InvalidContentError{Fields: []FieldError{{
			Pointer: "/text",
			Code:    "required",
		}}}
	}
	if runes > 1000 {
		return AddCommentOutcome{}, &InvalidContentError{Fields: []FieldError{{
			Pointer: "/text",
			Code:    "tooLong",
		}}}
	}

	now := time.Now
	if a.Now != nil {
		now = a.Now
	}
	bound, created, err := a.Store.AddComment(ctx, NewComment{
		PostID:    req.PostID,
		AuthorID:  actor.AccountID,
		CreateKey: req.CreateKey,
		Digest:    digest,
		Text:      trimmed,
		At:        now().UTC(),
	})
	if err != nil {
		return AddCommentOutcome{}, err
	}
	if bound.Digest != digest {
		return AddCommentOutcome{}, ErrIdempotencyKeyReused
	}
	if bound.Comment == nil {
		return AddCommentOutcome{}, ErrPostNotFound
	}
	return AddCommentOutcome{Comment: *bound.Comment, Created: created}, nil
}

// CommentListQuery is the validated query for listing a post's comments.
type CommentListQuery struct {
	PostID string
	Limit  int
	Cursor string
}

// CommentPage is one keyset page of visible comments.
type CommentPage struct {
	Items      []Comment
	NextCursor *string
}

// CommentListStore reads keyset pages of visible comments for a visible post.
type CommentListStore interface {
	ListVisibleComments(ctx context.Context, postID, viewerID string, afterAt *time.Time, afterID string, limit int) ([]Comment, error)
}

// CommentLister pages through the visible comments of a visible post.
type CommentLister struct {
	Store CommentListStore
}

type commentCursor struct {
	V         int       `json:"v"`
	PostID    string    `json:"postId"`
	CreatedAt time.Time `json:"createdAt"`
	CommentID string    `json:"commentId"`
}

// List returns one page of visible comments, oldest first.
func (l CommentLister) List(ctx context.Context, viewer *Actor, query CommentListQuery) (CommentPage, error) {
	if query.Limit == 0 {
		query.Limit = 20
	}
	if query.Limit < 1 || query.Limit > 50 {
		return CommentPage{}, ErrInvalidFeedQuery
	}
	var afterAt *time.Time
	var afterID string
	if query.Cursor != "" {
		raw, err := base64.RawURLEncoding.DecodeString(query.Cursor)
		if err != nil {
			return CommentPage{}, ErrInvalidFeedQuery
		}
		var cur commentCursor
		if err := json.Unmarshal(raw, &cur); err != nil || cur.V != 1 || cur.PostID != query.PostID || cur.CreatedAt.IsZero() || !postIDShape.MatchString(cur.CommentID) {
			return CommentPage{}, ErrInvalidFeedQuery
		}
		t := cur.CreatedAt.UTC()
		afterAt = &t
		afterID = cur.CommentID
	}
	if !postIDShape.MatchString(query.PostID) {
		return CommentPage{}, ErrPostNotFound
	}
	if l.Store == nil {
		return CommentPage{}, errStoreNotConfigured
	}
	viewerID := ""
	if viewer != nil && Active(*viewer) {
		viewerID = viewer.AccountID
	}
	rows, err := l.Store.ListVisibleComments(ctx, query.PostID, viewerID, afterAt, afterID, query.Limit+1)
	if err != nil {
		return CommentPage{}, err
	}
	var next *string
	if len(rows) > query.Limit {
		rows = rows[:query.Limit]
		last := rows[len(rows)-1]
		b, _ := json.Marshal(commentCursor{
			V:         1,
			PostID:    query.PostID,
			CreatedAt: last.CreatedAt.UTC(),
			CommentID: last.ID,
		})
		s := base64.RawURLEncoding.EncodeToString(b)
		next = &s
	}
	if rows == nil {
		rows = []Comment{}
	}
	return CommentPage{Items: rows, NextCursor: next}, nil
}

// CommentDeleteStore persists comment deletion (tombstoning).
type CommentDeleteStore interface {
	IsPostVisible(ctx context.Context, postID string) (bool, error)
	DeleteComment(ctx context.Context, accountID, postID, commentID string, at time.Time) error
}

// CommentDeleter deletes the requester's own comment on a visible post.
type CommentDeleter struct {
	Store CommentDeleteStore
	Now   func() time.Time
}

// Delete tombstones commentID on postID if owned by actor.
func (d CommentDeleter) Delete(ctx context.Context, actor Actor, postID, commentID string) error {
	if !Active(actor) {
		return ErrAccessDenied
	}
	if !postIDShape.MatchString(postID) {
		return ErrPostNotFound
	}
	if d.Store == nil {
		return errStoreNotConfigured
	}
	if !postIDShape.MatchString(commentID) {
		visible, err := d.Store.IsPostVisible(ctx, postID)
		if err != nil {
			return err
		}
		if !visible {
			return ErrPostNotFound
		}
		return ErrCommentNotFound
	}
	now := time.Now
	if d.Now != nil {
		now = d.Now
	}
	return d.Store.DeleteComment(ctx, actor.AccountID, postID, commentID, now().UTC())
}
