package publishing

import (
	"context"
	"errors"
	"time"
)

// ErrNotAuthor reports a visible moment that another member wrote.
var ErrNotAuthor = errors.New("not the author")

// StaleRevisionError rejects an edit that names a revision that is no longer
// current. Current is the moment as it is now, for the author to rebase on.
type StaleRevisionError struct {
	Current Post
}

func (e *StaleRevisionError) Error() string { return "moment revision is stale" }

// NewRevision is the content of a moment's next revision.
type NewRevision struct {
	PostID   string
	EditorID string
	// Revision is the revision the edit replaces. The write applies only while
	// it is still current.
	Revision int64
	Content  []byte
	At       time.Time
}

// EditStore persists moment edits and reads the moment an edit targets.
type EditStore interface {
	PostStore
	// EditMoment adds the next revision of the editor's visible moment, in one
	// transaction and only while NewRevision.Revision is current. applied is
	// false, and nothing changes, when the moment is no longer visible, is not
	// the editor's or has moved on; the caller then reads it again.
	EditMoment(ctx context.Context, edit NewRevision) (post Post, applied bool, err error)
}

// MomentEditor edits moments for their authors.
type MomentEditor struct {
	Store EditStore
	Now   func() time.Time
}

// EditRequest is one edit request, as the transport layer read it.
type EditRequest struct {
	PostID string
	// Revision is the revision being replaced, or 0 when the body named no valid
	// revision, which no moment has.
	Revision int64
	// Document is the submitted content document, empty when the body had none.
	Document []byte
	// BodyRejected reports that the transport layer found the body malformed: a
	// missing or invalid revision, missing content or an undeclared field. Such
	// a request is checked against the moment like any other but can never be
	// accepted.
	BodyRejected bool
}

// errEditNotApplied reports a write that changed nothing although the moment
// still matched the edit, which no concurrent request explains.
var errEditNotApplied = errors.New("edit was not applied")

// Edit adds a revision to the actor's moment. Checks run in the contract
// order: access, the moment, its author, the revision, then the body and
// content, so a rejected body or content never hides a missing, foreign or
// stale moment. A rejected edit changes nothing.
func (e MomentEditor) Edit(ctx context.Context, actor Actor, request EditRequest) (Post, error) {
	if !Eligible(actor) {
		return Post{}, ErrAccessDenied
	}
	if !postIDShape.MatchString(request.PostID) {
		return Post{}, ErrPostNotFound
	}
	if e.Store == nil {
		return Post{}, errStoreNotConfigured
	}
	if err := e.check(ctx, actor, request); err != nil {
		return Post{}, err
	}
	// No moment has a revision below 1, so a body that named none is rejected.
	if request.BodyRejected || request.Revision < 1 {
		return Post{}, ErrInvalidRequest
	}
	content, fields := ValidateMomentContent(request.Document)
	if len(fields) > 0 {
		return Post{}, &InvalidContentError{Fields: fields}
	}

	now := time.Now
	if e.Now != nil {
		now = e.Now
	}
	post, applied, err := e.Store.EditMoment(ctx, NewRevision{
		PostID: request.PostID, EditorID: actor.AccountID, Revision: request.Revision, Content: content.Document,
		At: now().UTC().Truncate(time.Microsecond),
	})
	if err != nil {
		return Post{}, err
	}
	if applied {
		return post, nil
	}
	// A concurrent request changed the moment between the check and the write.
	// Answer from a fresh read.
	if err := e.check(ctx, actor, request); err != nil {
		return Post{}, err
	}
	return Post{}, errEditNotApplied
}

// check reads the moment as the editor sees it and reports the first rule it
// breaks: not found, not the author's, or a revision that is not current. A
// request that named no valid revision has none to compare.
func (e MomentEditor) check(ctx context.Context, actor Actor, request EditRequest) error {
	post, found, err := e.Store.FindVisiblePost(ctx, request.PostID, actor.AccountID)
	if err != nil {
		return err
	}
	if !found || post.Kind != KindMoment {
		return ErrPostNotFound
	}
	if post.Viewer == nil || !post.Viewer.CanEdit {
		return ErrNotAuthor
	}
	if request.Revision >= 1 && post.Revision != request.Revision {
		return &StaleRevisionError{Current: post}
	}
	return nil
}
