package postgres

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres/internal/publishingsql"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/publishing"
)

var (
	_ publishing.MomentStore   = Publishing{}
	_ publishing.PostStore     = Publishing{}
	_ publishing.EditStore     = Publishing{}
	_ publishing.WithdrawStore = Publishing{}
)

// maxPublishAttempts bounds how often a publish runs again after the moment it
// lost to rolled back before the loser could read it. One retry is enough in
// practice; the bound keeps a pathological sequence from looping.
const maxPublishAttempts = 3

// errKeyWinnerGone reports that the moment a conflicting insert lost to is not
// readable: its transaction rolled back. The publish runs again.
var errKeyWinnerGone = errors.New("the moment that held the key was rolled back")

// Publishing persists moments and their revisions. Every query is scoped by the
// account the caller passes; none takes an author from request input. It reads
// accounts through scoped queries and never writes them.
type Publishing struct {
	Pool *pgxpool.Pool
}

// FindMomentByKey returns the moment the author's creation key is bound to,
// with the moment as it is now, or without a post once it is not visible.
func (p Publishing) FindMomentByKey(ctx context.Context, authorID, key string) (publishing.BoundMoment, bool, error) {
	author, err := parseUUID(authorID)
	if err != nil {
		return publishing.BoundMoment{}, false, publishing.ErrAccessDenied
	}
	queries := publishingsql.New(p.Pool)
	row, err := queries.FindMomentByCreateKey(ctx, publishingsql.FindMomentByCreateKeyParams{AuthorID: author, CreateKey: &key})
	if errors.Is(err, pgx.ErrNoRows) {
		return publishing.BoundMoment{}, false, nil
	}
	if err != nil {
		return publishing.BoundMoment{}, false, fmt.Errorf("find moment by creation key: %w", err)
	}
	bound, err := boundMoment(ctx, queries, author, row.ID, row.CreateDigest)
	return bound, err == nil, err
}

// PublishMoment publishes a moment and its revision 1 in one transaction. It
// takes the author's account row FOR SHARE and confirms the author is still an
// active member, so a suspension cannot interleave with the write. The insert
// binds the creation key and does nothing when the key is taken. In that case
// a separate statement reads the moment that holds it, which sees a concurrent
// request that committed first.
func (p Publishing) PublishMoment(ctx context.Context, moment publishing.NewMoment) (publishing.BoundMoment, bool, error) {
	author, err := parseUUID(moment.AuthorID)
	if err != nil {
		return publishing.BoundMoment{}, false, publishing.ErrAccessDenied
	}
	for attempt := 1; ; attempt++ {
		bound, created, err := p.publishOnce(ctx, author, moment)
		if errors.Is(err, errKeyWinnerGone) && attempt < maxPublishAttempts {
			continue
		}
		if err != nil {
			if errors.Is(err, publishing.ErrAccessDenied) {
				return publishing.BoundMoment{}, false, err
			}
			return publishing.BoundMoment{}, false, fmt.Errorf("publish moment: %w", err)
		}
		return bound, created, nil
	}
}

func (p Publishing) publishOnce(ctx context.Context, author pgtype.UUID, moment publishing.NewMoment) (publishing.BoundMoment, bool, error) {
	var bound publishing.BoundMoment
	var created bool
	err := pgx.BeginFunc(ctx, p.Pool, func(tx pgx.Tx) error {
		queries := publishingsql.New(tx)
		if _, err := queries.LockMemberAuthor(ctx, author); errors.Is(err, pgx.ErrNoRows) {
			return publishing.ErrAccessDenied
		} else if err != nil {
			return err
		}
		at := pgtype.Timestamptz{Time: moment.At, Valid: true}
		id, err := queries.InsertMoment(ctx, publishingsql.InsertMomentParams{
			AuthorID: author, At: at, CreateKey: &moment.CreateKey, CreateDigest: moment.Digest[:],
		})
		switch {
		case err == nil:
			if err := queries.InsertFirstRevision(ctx, publishingsql.InsertFirstRevisionParams{
				PostID: id, Content: moment.Content, At: at,
			}); err != nil {
				return err
			}
			created = true
			bound, err = boundMoment(ctx, queries, author, id, moment.Digest[:])
			return err
		case errors.Is(err, pgx.ErrNoRows):
			// The key is taken. Read its moment in a separate statement.
			existing, err := queries.FindMomentByCreateKey(ctx, publishingsql.FindMomentByCreateKeyParams{
				AuthorID: author, CreateKey: &moment.CreateKey,
			})
			if errors.Is(err, pgx.ErrNoRows) {
				return errKeyWinnerGone
			}
			if err != nil {
				return err
			}
			bound, err = boundMoment(ctx, queries, author, existing.ID, existing.CreateDigest)
			return err
		default:
			return err
		}
	})
	return bound, created, err
}

// boundMoment reads the moment as the author sees it now. A moment that is no
// longer visible has no post.
func boundMoment(ctx context.Context, queries *publishingsql.Queries, viewer, id pgtype.UUID, digest []byte) (publishing.BoundMoment, error) {
	var bound publishing.BoundMoment
	if len(digest) != sha256.Size {
		return bound, fmt.Errorf("creation digest has %d bytes, want %d", len(digest), sha256.Size)
	}
	copy(bound.Digest[:], digest)
	row, err := queries.GetVisiblePost(ctx, publishingsql.GetVisiblePostParams{PostID: id, ViewerID: viewer})
	if errors.Is(err, pgx.ErrNoRows) {
		return bound, nil
	}
	if err != nil {
		return bound, fmt.Errorf("read post: %w", err)
	}
	post := postFromRow(row, viewer)
	bound.Post = &post
	return bound, nil
}

// postFromRow maps a visible post to the module type. The viewer is the
// session account; an author may edit and withdraw their own moment.
func postFromRow(row publishingsql.GetVisiblePostRow, viewer pgtype.UUID) publishing.Post {
	post := publishing.Post{
		ID: row.ID.String(), Kind: row.Kind, Revision: row.Revision,
		Author:       publishing.Author{DisplayName: row.AuthorDisplayName, AvatarURL: row.AuthorAvatarUrl},
		Content:      row.Content,
		PublishedAt:  row.PublishedAt.Time.UTC(),
		LikeCount:    row.LikeCount,
		CommentCount: row.CommentCount,
	}
	if row.Revision > 1 {
		edited := row.RevisedAt.Time.UTC()
		post.EditedAt = &edited
	}
	if viewer.Valid {
		own := row.AuthorID == viewer && row.Kind == publishing.KindMoment
		post.Viewer = &publishing.Viewer{LikedByMe: row.LikedByViewer, CanEdit: own, CanWithdraw: own}
	}
	return post
}

// FindVisiblePost returns the visible post with its counts and the viewer's
// state, or found false when the post is unknown or hidden. The post, its
// author and the counts come from one statement that joins the author's and
// every writer's account status (data impact D-04), so a suspended author hides
// the post and a suspended liker or commenter leaves the counts, with no write.
func (p Publishing) FindVisiblePost(ctx context.Context, postID, viewerID string) (publishing.Post, bool, error) {
	var id, viewer pgtype.UUID
	if err := id.Scan(postID); err != nil {
		// An identifier that is not a UUID cannot name a post.
		return publishing.Post{}, false, nil
	}
	if viewerID != "" {
		if err := viewer.Scan(viewerID); err != nil {
			return publishing.Post{}, false, fmt.Errorf("find visible post: viewer: %w", err)
		}
	}
	queries := publishingsql.New(p.Pool)
	row, err := queries.GetVisiblePost(ctx, publishingsql.GetVisiblePostParams{PostID: id, ViewerID: viewer})
	if errors.Is(err, pgx.ErrNoRows) {
		return publishing.Post{}, false, nil
	}
	if err != nil {
		return publishing.Post{}, false, fmt.Errorf("find visible post: %w", err)
	}
	post := postFromRow(row, viewer)
	if row.Kind == publishing.KindPromotion {
		images, err := listRevisionImages(ctx, queries, row.ID, row.Revision)
		if err != nil {
			return publishing.Post{}, false, fmt.Errorf("find visible post images: %w", err)
		}
		post.Images = images
	}
	return post, true, nil
}

var _ publishing.FeedStore = Publishing{}

// ListVisiblePosts returns a page of the feed in one statement that joins the
// author's and every writer's account status like FindVisiblePost, so a hidden
// author's posts are skipped by position, leaving no gap or repeat. The first
// page and a page after a position are separate statements: the second reads
// the published-feed index from the position, so its cost does not grow with
// the position's distance from the newest post.
func (p Publishing) ListVisiblePosts(ctx context.Context, viewerID string, after *publishing.FeedPosition, limit int) ([]publishing.Post, error) {
	var viewer pgtype.UUID
	if viewerID != "" {
		if err := viewer.Scan(viewerID); err != nil {
			return nil, fmt.Errorf("list visible posts: viewer: %w", err)
		}
	}
	queries := publishingsql.New(p.Pool)
	var rows []publishingsql.ListVisiblePostsRow
	if after == nil {
		first, err := queries.ListVisiblePosts(ctx, publishingsql.ListVisiblePostsParams{ViewerID: viewer, PageSize: int32(limit)})
		if err != nil {
			return nil, fmt.Errorf("list visible posts: %w", err)
		}
		rows = first
	} else {
		params := publishingsql.ListVisiblePostsAfterParams{
			ViewerID: viewer, AfterAt: pgtype.Timestamptz{Time: after.PublishedAt, Valid: true}, PageSize: int32(limit),
		}
		if err := params.AfterID.Scan(after.PostID); err != nil {
			return nil, fmt.Errorf("list visible posts: position: %w", err)
		}
		next, err := queries.ListVisiblePostsAfter(ctx, params)
		if err != nil {
			return nil, fmt.Errorf("list visible posts: %w", err)
		}
		for _, row := range next {
			// The row types have the same columns in the same order, so the
			// conversion stops compiling if either query changes alone.
			rows = append(rows, publishingsql.ListVisiblePostsRow(row))
		}
	}
	posts := make([]publishing.Post, len(rows))
	for i, row := range rows {
		// The row types have the same columns in the same order, so the
		// conversion stops compiling if either query changes alone.
		post := postFromRow(publishingsql.GetVisiblePostRow(row), viewer)
		if row.Kind == publishing.KindPromotion {
			images, err := listRevisionImages(ctx, queries, row.ID, row.Revision)
			if err != nil {
				return nil, fmt.Errorf("list visible post images: %w", err)
			}
			post.Images = images
		}
		posts[i] = post
	}
	return posts, nil
}

// EditMoment adds the next revision of the editor's visible moment in one
// transaction. It takes the editor's account row FOR SHARE and confirms the
// editor is still an active member, so a suspension cannot interleave with the
// write. The update names the revision being replaced, so of two concurrent
// edits naming one revision only the first to lock the row matches; the other
// matches nothing once it sees the new revision and reports applied false.
func (p Publishing) EditMoment(ctx context.Context, edit publishing.NewRevision) (publishing.Post, bool, error) {
	editor, err := parseUUID(edit.EditorID)
	if err != nil {
		return publishing.Post{}, false, publishing.ErrAccessDenied
	}
	var id pgtype.UUID
	if err := id.Scan(edit.PostID); err != nil {
		// An identifier that is not a UUID cannot name a moment.
		return publishing.Post{}, false, nil
	}
	var post publishing.Post
	var applied bool
	err = pgx.BeginFunc(ctx, p.Pool, func(tx pgx.Tx) error {
		queries := publishingsql.New(tx)
		if _, err := queries.LockMemberAuthor(ctx, editor); errors.Is(err, pgx.ErrNoRows) {
			return publishing.ErrAccessDenied
		} else if err != nil {
			return err
		}
		next, err := queries.AdvanceMomentRevision(ctx, publishingsql.AdvanceMomentRevisionParams{
			PostID: id, EditorID: editor, Revision: edit.Revision,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := queries.InsertNextRevision(ctx, publishingsql.InsertNextRevisionParams{
			PostID: id, RevisionNo: next, Content: edit.Content, At: pgtype.Timestamptz{Time: edit.At, Valid: true},
		}); err != nil {
			return err
		}
		row, err := queries.GetVisiblePost(ctx, publishingsql.GetVisiblePostParams{PostID: id, ViewerID: editor})
		if err != nil {
			return fmt.Errorf("read edited post: %w", err)
		}
		post, applied = postFromRow(row, editor), true
		return nil
	})
	if err != nil {
		if errors.Is(err, publishing.ErrAccessDenied) {
			return publishing.Post{}, false, err
		}
		return publishing.Post{}, false, fmt.Errorf("edit moment: %w", err)
	}
	return post, applied, nil
}

// HasWithdrawnMoment reports whether the moment is one the member withdrew. The
// read is scoped to the member, so another member's withdrawn moment is not
// theirs and reports false.
func (p Publishing) HasWithdrawnMoment(ctx context.Context, postID, memberID string) (bool, error) {
	var id pgtype.UUID
	if err := id.Scan(postID); err != nil {
		// An identifier that is not a UUID cannot name a moment.
		return false, nil
	}
	member, err := parseUUID(memberID)
	if err != nil {
		return false, publishing.ErrAccessDenied
	}
	withdrawn, err := publishingsql.New(p.Pool).MomentWithdrawnBy(ctx, publishingsql.MomentWithdrawnByParams{PostID: id, MemberID: member})
	if err != nil {
		return false, fmt.Errorf("check withdrawn moment: %w", err)
	}
	return withdrawn, nil
}

// WithdrawMoment withdraws the member's visible moment in one transaction. It
// takes the member's account row FOR SHARE and confirms the member is still an
// active member, so a suspension cannot interleave with the write. One update
// sets the state and clears the visibility; revisions, likes and comments are
// not touched. A moment that is not visible, is not the member's or was
// withdrawn by a concurrent request matches no row and reports applied false.
func (p Publishing) WithdrawMoment(ctx context.Context, postID, memberID string) (bool, error) {
	member, err := parseUUID(memberID)
	if err != nil {
		return false, publishing.ErrAccessDenied
	}
	var id pgtype.UUID
	if err := id.Scan(postID); err != nil {
		// An identifier that is not a UUID cannot name a moment.
		return false, nil
	}
	var applied bool
	err = pgx.BeginFunc(ctx, p.Pool, func(tx pgx.Tx) error {
		queries := publishingsql.New(tx)
		if _, err := queries.LockMemberAuthor(ctx, member); errors.Is(err, pgx.ErrNoRows) {
			return publishing.ErrAccessDenied
		} else if err != nil {
			return err
		}
		_, err := queries.SetMomentWithdrawn(ctx, publishingsql.SetMomentWithdrawnParams{PostID: id, AuthorID: member})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		applied = true
		return nil
	})
	if err != nil {
		if errors.Is(err, publishing.ErrAccessDenied) {
			return false, err
		}
		return false, fmt.Errorf("withdraw moment: %w", err)
	}
	return applied, nil
}

// LikePost records the active account's like on a visible post and returns the
// updated active like count.
func (p Publishing) LikePost(ctx context.Context, accountID, postID string) (publishing.LikeState, error) {
	return p.setPostLike(ctx, accountID, postID, true)
}

// UnlikePost removes the active account's like from a visible post and returns
// the updated active like count.
func (p Publishing) UnlikePost(ctx context.Context, accountID, postID string) (publishing.LikeState, error) {
	return p.setPostLike(ctx, accountID, postID, false)
}

func (p Publishing) setPostLike(ctx context.Context, accountID, postID string, liked bool) (publishing.LikeState, error) {
	var account, post pgtype.UUID
	if err := account.Scan(accountID); err != nil {
		return publishing.LikeState{}, fmt.Errorf("post like account id: %w", err)
	}
	if err := post.Scan(postID); err != nil {
		return publishing.LikeState{}, publishing.ErrPostNotFound
	}
	var count int64
	err := pgx.BeginFunc(ctx, p.Pool, func(tx pgx.Tx) error {
		queries := publishingsql.New(tx)
		if _, err := queries.LockActiveAccount(ctx, account); errors.Is(err, pgx.ErrNoRows) {
			return publishing.ErrAccessDenied
		} else if err != nil {
			return err
		}
		if _, err := queries.LockVisiblePost(ctx, post); errors.Is(err, pgx.ErrNoRows) {
			return publishing.ErrPostNotFound
		} else if err != nil {
			return err
		}
		if liked {
			if err := queries.InsertPostLike(ctx, publishingsql.InsertPostLikeParams{PostID: post, AccountID: account}); err != nil {
				return err
			}
		} else {
			if err := queries.DeletePostLike(ctx, publishingsql.DeletePostLikeParams{PostID: post, AccountID: account}); err != nil {
				return err
			}
		}
		var err error
		count, err = queries.CountActivePostLikes(ctx, post)
		return err
	})
	if err != nil {
		if errors.Is(err, publishing.ErrAccessDenied) || errors.Is(err, publishing.ErrPostNotFound) {
			return publishing.LikeState{}, err
		}
		return publishing.LikeState{}, fmt.Errorf("set post like: %w", err)
	}
	return publishing.LikeState{
		PostID:    postID,
		LikeCount: count,
		LikedByMe: liked,
	}, nil
}

// FindCommentByKey returns the comment the author's creation key is bound to.
func (p Publishing) FindCommentByKey(ctx context.Context, authorID, key string) (publishing.BoundComment, bool, error) {
	var author pgtype.UUID
	if err := author.Scan(authorID); err != nil {
		return publishing.BoundComment{}, false, fmt.Errorf("find comment by key author id: %w", err)
	}
	row, err := publishingsql.New(p.Pool).FindCommentByCreateKey(ctx, publishingsql.FindCommentByCreateKeyParams{
		AuthorID:  author,
		CreateKey: key,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return publishing.BoundComment{}, false, nil
	}
	if err != nil {
		return publishing.BoundComment{}, false, fmt.Errorf("find comment by key: %w", err)
	}
	var digest [32]byte
	copy(digest[:], row.CreateDigest)
	comment, err := p.visibleCommentByID(ctx, p.Pool, row.ID, authorID)
	if err != nil {
		return publishing.BoundComment{}, false, err
	}
	return publishing.BoundComment{Digest: digest, Comment: comment}, true, nil
}

// AddComment stores a plain-text comment on a visible post in one transaction
// after taking a shared lock on the visible post.
func (p Publishing) AddComment(ctx context.Context, comment publishing.NewComment) (publishing.BoundComment, bool, error) {
	var account, post pgtype.UUID
	if err := account.Scan(comment.AuthorID); err != nil {
		return publishing.BoundComment{}, false, fmt.Errorf("add comment author id: %w", err)
	}
	if err := post.Scan(comment.PostID); err != nil {
		return publishing.BoundComment{}, false, publishing.ErrPostNotFound
	}
	var commentID pgtype.UUID
	var created bool
	err := pgx.BeginFunc(ctx, p.Pool, func(tx pgx.Tx) error {
		queries := publishingsql.New(tx)
		if _, err := queries.LockActiveAccount(ctx, account); errors.Is(err, pgx.ErrNoRows) {
			return publishing.ErrAccessDenied
		} else if err != nil {
			return err
		}
		if _, err := queries.LockVisiblePost(ctx, post); errors.Is(err, pgx.ErrNoRows) {
			return publishing.ErrPostNotFound
		} else if err != nil {
			return err
		}
		inserted, err := queries.InsertPostComment(ctx, publishingsql.InsertPostCommentParams{
			PostID:       post,
			AuthorID:     account,
			Body:         &comment.Text,
			CreatedAt:    pgtype.Timestamptz{Time: comment.At, Valid: true},
			CreateKey:    comment.CreateKey,
			CreateDigest: comment.Digest[:],
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		commentID = inserted.ID
		created = true
		return nil
	})
	if err != nil {
		if errors.Is(err, publishing.ErrAccessDenied) || errors.Is(err, publishing.ErrPostNotFound) {
			return publishing.BoundComment{}, false, err
		}
		return publishing.BoundComment{}, false, fmt.Errorf("add comment: %w", err)
	}
	if !created {
		bound, found, err := p.FindCommentByKey(ctx, comment.AuthorID, comment.CreateKey)
		if err != nil {
			return publishing.BoundComment{}, false, err
		}
		if !found {
			return publishing.BoundComment{}, false, publishing.ErrPostNotFound
		}
		return bound, false, nil
	}
	visible, err := p.visibleCommentByID(ctx, p.Pool, commentID, comment.AuthorID)
	if err != nil {
		return publishing.BoundComment{}, false, err
	}
	return publishing.BoundComment{Digest: comment.Digest, Comment: visible}, true, nil
}

func (p Publishing) visibleCommentByID(ctx context.Context, db publishingsql.DBTX, commentID pgtype.UUID, viewerID string) (*publishing.Comment, error) {
	row, err := publishingsql.New(db).GetVisibleCommentByID(ctx, commentID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get visible comment: %w", err)
	}
	var body string
	if row.Body != nil {
		body = *row.Body
	}
	var viewer *publishing.CommentViewer
	if viewerID != "" {
		viewer = &publishing.CommentViewer{CanDelete: row.AuthorID.String() == viewerID}
	}
	return &publishing.Comment{
		ID:   row.ID.String(),
		Text: body,
		Author: publishing.Author{
			DisplayName: row.AuthorDisplayName,
			AvatarURL:   row.AuthorAvatarUrl,
		},
		CreatedAt: row.CreatedAt.Time.UTC(),
		Viewer:    viewer,
	}, nil
}

// IsPostVisible reports whether postID is currently published with an active author.
func (p Publishing) IsPostVisible(ctx context.Context, postID string) (bool, error) {
	var post pgtype.UUID
	if err := post.Scan(postID); err != nil {
		return false, nil
	}
	var visible bool
	err := p.Pool.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM posts p
		JOIN accounts a ON a.id = p.author_id AND a.status = 'active'
		WHERE p.id = $1 AND p.state = 'published'
	)`, post).Scan(&visible)
	if err != nil {
		return false, fmt.Errorf("is post visible: %w", err)
	}
	return visible, nil
}

// ListVisibleComments returns one keyset page of visible comments on a visible post.
func (p Publishing) ListVisibleComments(ctx context.Context, postID, viewerID string, afterAt *time.Time, afterID string, limit int) ([]publishing.Comment, error) {
	visible, err := p.IsPostVisible(ctx, postID)
	if err != nil {
		return nil, err
	}
	if !visible {
		return nil, publishing.ErrPostNotFound
	}
	var post pgtype.UUID
	if err := post.Scan(postID); err != nil {
		return nil, publishing.ErrPostNotFound
	}

	queries := publishingsql.New(p.Pool)
	var out []publishing.Comment
	if afterAt == nil {
		rows, err := queries.ListVisibleComments(ctx, publishingsql.ListVisibleCommentsParams{
			PostID:   post,
			PageSize: int32(limit),
		})
		if err != nil {
			return nil, fmt.Errorf("list visible comments: %w", err)
		}
		out = make([]publishing.Comment, 0, len(rows))
		for _, r := range rows {
			out = append(out, mapListedComment(r.ID, r.AuthorID, r.Body, r.CreatedAt, r.AuthorDisplayName, r.AuthorAvatarUrl, viewerID))
		}
		return out, nil
	}

	var cursorID pgtype.UUID
	if err := cursorID.Scan(afterID); err != nil {
		return nil, publishing.ErrInvalidFeedQuery
	}
	rows, err := queries.ListVisibleCommentsAfter(ctx, publishingsql.ListVisibleCommentsAfterParams{
		PostID:   post,
		AfterAt:  pgtype.Timestamptz{Time: *afterAt, Valid: true},
		AfterID:  cursorID,
		PageSize: int32(limit),
	})
	if err != nil {
		return nil, fmt.Errorf("list visible comments after: %w", err)
	}
	out = make([]publishing.Comment, 0, len(rows))
	for _, r := range rows {
		out = append(out, mapListedComment(r.ID, r.AuthorID, r.Body, r.CreatedAt, r.AuthorDisplayName, r.AuthorAvatarUrl, viewerID))
	}
	return out, nil
}

func mapListedComment(id, authorID pgtype.UUID, body *string, createdAt pgtype.Timestamptz, displayName string, avatarURL *string, viewerID string) publishing.Comment {
	var text string
	if body != nil {
		text = *body
	}
	var viewer *publishing.CommentViewer
	if viewerID != "" {
		viewer = &publishing.CommentViewer{CanDelete: authorID.String() == viewerID}
	}
	return publishing.Comment{
		ID:   id.String(),
		Text: text,
		Author: publishing.Author{
			DisplayName: displayName,
			AvatarURL:   avatarURL,
		},
		CreatedAt: createdAt.Time.UTC(),
		Viewer:    viewer,
	}
}

// DeleteComment tombstones the requester's own comment on a visible post.
func (p Publishing) DeleteComment(ctx context.Context, accountID, postID, commentID string, at time.Time) error {
	var account, post, comment pgtype.UUID
	if err := account.Scan(accountID); err != nil {
		return fmt.Errorf("delete comment account id: %w", err)
	}
	if err := post.Scan(postID); err != nil {
		return publishing.ErrPostNotFound
	}
	if err := comment.Scan(commentID); err != nil {
		return publishing.ErrCommentNotFound
	}
	err := pgx.BeginFunc(ctx, p.Pool, func(tx pgx.Tx) error {
		queries := publishingsql.New(tx)
		if _, err := queries.LockActiveAccount(ctx, account); errors.Is(err, pgx.ErrNoRows) {
			return publishing.ErrAccessDenied
		} else if err != nil {
			return err
		}
		if _, err := queries.LockVisiblePost(ctx, post); errors.Is(err, pgx.ErrNoRows) {
			return publishing.ErrPostNotFound
		} else if err != nil {
			return err
		}
		row, err := queries.GetCommentForDelete(ctx, publishingsql.GetCommentForDeleteParams{
			CommentID: comment,
			PostID:    post,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return publishing.ErrCommentNotFound
		}
		if err != nil {
			return err
		}
		if row.AuthorID != account {
			if row.DeletedAt.Valid || row.AuthorStatus != "active" {
				return publishing.ErrCommentNotFound
			}
			return publishing.ErrNotAuthor
		}
		if row.DeletedAt.Valid {
			return nil
		}
		_, err = queries.TombstoneComment(ctx, publishingsql.TombstoneCommentParams{
			DeletedAt: pgtype.Timestamptz{Time: at, Valid: true},
			CommentID: comment,
			PostID:    post,
			AuthorID:  account,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	})
	if err != nil {
		if errors.Is(err, publishing.ErrAccessDenied) || errors.Is(err, publishing.ErrPostNotFound) ||
			errors.Is(err, publishing.ErrCommentNotFound) || errors.Is(err, publishing.ErrNotAuthor) {
			return err
		}
		return fmt.Errorf("delete comment: %w", err)
	}
	return nil
}
