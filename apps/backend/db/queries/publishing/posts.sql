-- name: LockMemberAuthor :one
-- Takes the author's account row FOR SHARE and confirms it is still an active
-- member, so a suspension that commits first refuses the write and one that
-- waits sees the write commit. Publishing only reads accounts.
SELECT id FROM accounts WHERE id = @account_id AND role = 'member' AND status = 'active' FOR SHARE;

-- name: InsertMoment :one
-- Publishes a moment as revision 1. The creation key is bound only by this
-- insert, so a request rejected earlier binds nothing. A conflicting key
-- inserts nothing and returns no row; the caller then reads the winner in a
-- separate statement.
INSERT INTO posts (id, author_id, kind, current_revision_no, state, created_at, visible_since, create_key, create_digest)
VALUES (gen_random_uuid(), @author_id, 'moment', 1, 'published', @at, @at, @create_key, @create_digest)
ON CONFLICT (author_id, kind, create_key) WHERE create_key IS NOT NULL DO NOTHING
RETURNING id;

-- name: InsertFirstRevision :exec
INSERT INTO post_revisions (post_id, revision_no, content, submitted_at)
VALUES (@post_id, 1, @content, @at);

-- name: FindMomentByCreateKey :one
-- The moment an author's creation key is bound to, whatever its visibility.
SELECT id, create_digest FROM posts
WHERE author_id = @author_id AND kind = 'moment' AND create_key = @create_key;

-- name: GetVisiblePost :one
-- One visible post: published, with an active author. Counts include only
-- likes and visible comments of active accounts (data impact D-04).
SELECT p.id, p.kind, p.current_revision_no AS revision, p.visible_since AS published_at, p.author_id,
       r.content, r.submitted_at AS revised_at,
       a.display_name AS author_display_name, a.avatar_url AS author_avatar_url,
       (SELECT count(*) FROM post_likes l JOIN accounts la ON la.id = l.account_id
         WHERE l.post_id = p.id AND la.status = 'active')::bigint AS like_count,
       (SELECT count(*) FROM post_comments c JOIN accounts ca ON ca.id = c.author_id
         WHERE c.post_id = p.id AND c.deleted_at IS NULL AND ca.status = 'active')::bigint AS comment_count,
       EXISTS (SELECT 1 FROM post_likes v WHERE v.post_id = p.id AND v.account_id = sqlc.narg('viewer_id')) AS liked_by_viewer
FROM posts p
JOIN post_revisions r ON r.post_id = p.id AND r.revision_no = p.current_revision_no
JOIN accounts a ON a.id = p.author_id AND a.status = 'active'
WHERE p.id = @post_id AND p.state = 'published';

-- name: ListVisiblePosts :many
-- The first page of the feed: visible posts (published, with an active author)
-- in feed order, newest first and then by identifier. Columns, counts and
-- viewer state are those of GetVisiblePost, so a post reads the same in both.
SELECT p.id, p.kind, p.current_revision_no AS revision, p.visible_since AS published_at, p.author_id,
       r.content, r.submitted_at AS revised_at,
       a.display_name AS author_display_name, a.avatar_url AS author_avatar_url,
       (SELECT count(*) FROM post_likes l JOIN accounts la ON la.id = l.account_id
         WHERE l.post_id = p.id AND la.status = 'active')::bigint AS like_count,
       (SELECT count(*) FROM post_comments c JOIN accounts ca ON ca.id = c.author_id
         WHERE c.post_id = p.id AND c.deleted_at IS NULL AND ca.status = 'active')::bigint AS comment_count,
       EXISTS (SELECT 1 FROM post_likes v WHERE v.post_id = p.id AND v.account_id = sqlc.narg('viewer_id')) AS liked_by_viewer
FROM posts p
JOIN post_revisions r ON r.post_id = p.id AND r.revision_no = p.current_revision_no
JOIN accounts a ON a.id = p.author_id AND a.status = 'active'
WHERE p.state = 'published'
ORDER BY p.visible_since DESC, p.id ASC
LIMIT @page_size;

-- name: ListVisiblePostsAfter :many
-- One page of the feed after a position, with the columns of ListVisiblePosts.
-- The position is two index ranges, each read from the cursor in index order
-- and stopped after one page, so a page costs the same at any depth: posts
-- published before the cursor, and posts published at the same time with a
-- later identifier. Each leg joins the author, so a hidden author's posts are
-- skipped by position before the page is counted. The page is then read in full.
WITH page AS (
    (SELECT p.id
     FROM posts p
     JOIN accounts pa ON pa.id = p.author_id AND pa.status = 'active'
     WHERE p.state = 'published' AND p.visible_since < @after_at::timestamptz
     ORDER BY p.visible_since DESC, p.id ASC
     LIMIT @page_size)
    UNION ALL
    (SELECT p.id
     FROM posts p
     JOIN accounts pa ON pa.id = p.author_id AND pa.status = 'active'
     WHERE p.state = 'published' AND p.visible_since = @after_at::timestamptz AND p.id > @after_id::uuid
     ORDER BY p.id ASC
     LIMIT @page_size)
)
SELECT p.id, p.kind, p.current_revision_no AS revision, p.visible_since AS published_at, p.author_id,
       r.content, r.submitted_at AS revised_at,
       a.display_name AS author_display_name, a.avatar_url AS author_avatar_url,
       (SELECT count(*) FROM post_likes l JOIN accounts la ON la.id = l.account_id
         WHERE l.post_id = p.id AND la.status = 'active')::bigint AS like_count,
       (SELECT count(*) FROM post_comments c JOIN accounts ca ON ca.id = c.author_id
         WHERE c.post_id = p.id AND c.deleted_at IS NULL AND ca.status = 'active')::bigint AS comment_count,
       EXISTS (SELECT 1 FROM post_likes v WHERE v.post_id = p.id AND v.account_id = sqlc.narg('viewer_id')) AS liked_by_viewer
FROM page
JOIN posts p ON p.id = page.id
JOIN post_revisions r ON r.post_id = p.id AND r.revision_no = p.current_revision_no
JOIN accounts a ON a.id = p.author_id AND a.status = 'active'
ORDER BY p.visible_since DESC, p.id ASC
LIMIT @page_size;

-- name: AdvanceMomentRevision :one
-- Moves the editor's visible moment to its next revision, in the same statement
-- that checks the revision the edit names, so of two concurrent edits naming
-- one revision exactly one matches. It never touches the publication time,
-- the feed position or the creation key and digest. No row means the moment is
-- not visible, is not the editor's, or has moved on.
UPDATE posts SET current_revision_no = current_revision_no + 1
WHERE id = @post_id AND author_id = @editor_id AND kind = 'moment' AND state = 'published'
  AND current_revision_no = @revision
RETURNING current_revision_no;

-- name: InsertNextRevision :exec
-- Adds the revision AdvanceMomentRevision moved the moment to. The two commit
-- together, as the deferred current-revision key requires.
INSERT INTO post_revisions (post_id, revision_no, content, submitted_at)
VALUES (@post_id, @revision_no, @content, @at);

-- name: SetMomentWithdrawn :one
-- Withdraws the author's visible moment. State and visibility change in one
-- statement, as the visibility check requires; nothing else is touched, so the
-- revisions, likes and comments stay stored. A moment that is not visible, is
-- not the author's or is already withdrawn matches no row, so a concurrent
-- second withdrawal changes nothing.
UPDATE posts SET state = 'withdrawn', visible_since = NULL
WHERE id = @post_id AND author_id = @author_id AND kind = 'moment' AND state = 'published'
RETURNING id;

-- name: MomentWithdrawnBy :one
-- Whether the moment is one the member withdrew. Scoped to the member, so
-- another member's withdrawn moment answers false and stays not found.
SELECT EXISTS (
    SELECT 1 FROM posts
    WHERE id = @post_id AND author_id = @member_id AND kind = 'moment' AND state = 'withdrawn'
) AS withdrawn;


-- name: LockActiveAccount :one
-- Takes the requester's account row FOR SHARE and confirms it is still active,
-- so a suspension that commits first refuses the write.
SELECT id FROM accounts WHERE id = @account_id AND status = 'active' FOR SHARE;

-- name: LockVisiblePost :one
-- Takes a shared lock on a visible post (published, with an active author) so
-- concurrent likes and comments share the lock while a withdrawal waits.
SELECT p.id
FROM posts p
JOIN accounts a ON a.id = p.author_id AND a.status = 'active'
WHERE p.id = @post_id AND p.state = 'published'
FOR SHARE OF p;

-- name: InsertPostLike :exec
-- Records the account's like on a post. Concurrent or repeated likes from one
-- account leave one row.
INSERT INTO post_likes (post_id, account_id)
VALUES (@post_id, @account_id)
ON CONFLICT (post_id, account_id) DO NOTHING;

-- name: CountActivePostLikes :one
-- Counts likes of active accounts on the post (data impact D-04).
SELECT count(*)::bigint
FROM post_likes l
JOIN accounts la ON la.id = l.account_id
WHERE l.post_id = @post_id AND la.status = 'active';


-- name: DeletePostLike :exec
-- Removes only the requester's like from the post.
DELETE FROM post_likes
WHERE post_id = @post_id AND account_id = @account_id;


-- name: InsertPostComment :one
-- Stores a plain-text comment on a visible post. A conflicting creation key
-- inserts nothing and returns no row; the caller then reads the winner in a
-- separate statement.
INSERT INTO post_comments (id, post_id, author_id, body, created_at, create_key, create_digest)
VALUES (gen_random_uuid(), @post_id, @author_id, @body, @created_at, @create_key, @create_digest)
ON CONFLICT (author_id, create_key) DO NOTHING
RETURNING id, created_at;

-- name: FindCommentByCreateKey :one
-- The comment an author's creation key is bound to, whatever its visibility.
SELECT id, create_digest FROM post_comments
WHERE author_id = @author_id AND create_key = @create_key;

-- name: GetVisibleCommentByID :one
-- One visible comment: not deleted, active author, on a published post with an
-- active author.
SELECT c.id, c.post_id, c.author_id, c.body, c.created_at,
       a.display_name AS author_display_name, a.avatar_url AS author_avatar_url
FROM post_comments c
JOIN accounts a ON a.id = c.author_id AND a.status = 'active'
JOIN posts p ON p.id = c.post_id AND p.state = 'published'
JOIN accounts pa ON pa.id = p.author_id AND pa.status = 'active'
WHERE c.id = @comment_id AND c.deleted_at IS NULL;


-- name: ListVisibleComments :many
-- First page of visible comments on a post, oldest first then by ID.
SELECT c.id, c.author_id, c.body, c.created_at,
       a.display_name AS author_display_name, a.avatar_url AS author_avatar_url
FROM post_comments c
JOIN accounts a ON a.id = c.author_id AND a.status = 'active'
WHERE c.post_id = @post_id AND c.deleted_at IS NULL
ORDER BY c.created_at ASC, c.id ASC
LIMIT @page_size;

-- name: ListVisibleCommentsAfter :many
-- One page of visible comments after a keyset cursor, using two index ranges
-- on post_comments_list_idx so cost stays bounded at depth.
WITH page AS (
    (SELECT c.id
     FROM post_comments c
     JOIN accounts a ON a.id = c.author_id AND a.status = 'active'
     WHERE c.post_id = @post_id AND c.deleted_at IS NULL AND c.created_at > @after_at::timestamptz
     ORDER BY c.created_at ASC, c.id ASC
     LIMIT @page_size)
    UNION ALL
    (SELECT c.id
     FROM post_comments c
     JOIN accounts a ON a.id = c.author_id AND a.status = 'active'
     WHERE c.post_id = @post_id AND c.deleted_at IS NULL AND c.created_at = @after_at::timestamptz AND c.id > @after_id::uuid
     ORDER BY c.id ASC
     LIMIT @page_size)
)
SELECT c.id, c.author_id, c.body, c.created_at,
       a.display_name AS author_display_name, a.avatar_url AS author_avatar_url
FROM page
JOIN post_comments c ON c.id = page.id
JOIN accounts a ON a.id = c.author_id AND a.status = 'active'
ORDER BY c.created_at ASC, c.id ASC
LIMIT @page_size;


-- name: GetCommentForDelete :one
-- Reads a comment's author, deletion state, and writer status for deletion
-- checks on a visible post.
SELECT c.author_id, c.deleted_at, a.status AS author_status
FROM post_comments c
JOIN accounts a ON a.id = c.author_id
WHERE c.id = @comment_id AND c.post_id = @post_id;

-- name: TombstoneComment :one
-- Clears the comment text and sets deleted_at in one statement, conditioned
-- on the author and not yet deleted.
UPDATE post_comments
SET body = NULL, deleted_at = @deleted_at
WHERE id = @comment_id AND post_id = @post_id AND author_id = @author_id AND deleted_at IS NULL
RETURNING id;
