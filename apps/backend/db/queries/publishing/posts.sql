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
