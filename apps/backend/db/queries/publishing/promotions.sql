-- name: FindPromotionByCreateKey :one
SELECT
    p.id,
    p.current_revision_no,
    p.state,
    p.created_at,
    p.visible_since,
    p.create_digest,
    r.content,
    r.submitted_at
FROM posts p
JOIN post_revisions r
    ON r.post_id = p.id AND r.revision_no = p.current_revision_no
WHERE p.author_id = $1
  AND p.kind = 'promotion'
  AND p.create_key = $2;

-- name: InsertPromotionPost :execrows
INSERT INTO posts (
    id,
    author_id,
    kind,
    current_revision_no,
    state,
    created_at,
    visible_since,
    create_key,
    create_digest
) VALUES (
    $1,
    $2,
    'promotion',
    1,
    'pending_review',
    $3,
    NULL,
    $4,
    $5
)
ON CONFLICT (author_id, kind, create_key) WHERE create_key IS NOT NULL DO NOTHING;

-- name: InsertPromotionRevision :exec
INSERT INTO post_revisions (
    post_id,
    revision_no,
    content,
    submitted_at
) VALUES ($1, $2, $3, $4);

-- name: InsertPromotionRevisionImage :exec
INSERT INTO post_revision_images (
    post_id,
    revision_no,
    position,
    image_id,
    url
) VALUES ($1, $2, $3, $4, $5);

-- name: ListPromotionRevisionImages :many
SELECT image_id, url
FROM post_revision_images
WHERE post_id = $1 AND revision_no = $2
ORDER BY position ASC;

-- name: ListPromotionModerationHistory :many
SELECT id, revision_no, decision, recorded_at, reason
FROM post_moderation_events
WHERE post_id = $1
ORDER BY recorded_at DESC, id DESC;

-- name: GetMyPromotion :one
SELECT
    p.id,
    p.current_revision_no,
    p.state,
    p.created_at,
    p.visible_since,
    r.content,
    r.submitted_at
FROM posts p
JOIN post_revisions r
    ON r.post_id = p.id AND r.revision_no = p.current_revision_no
WHERE p.id = $1
  AND p.author_id = $2
  AND p.kind = 'promotion';

-- name: ListMyPromotions :many
SELECT
    p.id,
    p.current_revision_no,
    p.state,
    p.created_at,
    p.visible_since,
    r.content,
    r.submitted_at,
    e.id AS latest_decision_id,
    COALESCE(e.revision_no, 0)::bigint AS latest_decision_revision,
    COALESCE(e.decision, '')::text AS latest_decision,
    e.recorded_at AS latest_decision_recorded_at,
    e.reason AS latest_decision_reason
FROM posts p
JOIN post_revisions r
    ON r.post_id = p.id AND r.revision_no = p.current_revision_no
LEFT JOIN LATERAL (
    SELECT id, revision_no, decision, recorded_at, reason
    FROM post_moderation_events
    WHERE post_id = p.id
    ORDER BY recorded_at DESC, id DESC
    LIMIT 1
) e ON true
WHERE p.author_id = $1
  AND p.kind = 'promotion'
  AND (sqlc.narg('state')::text IS NULL OR p.state = sqlc.narg('state'))
  AND (
      sqlc.narg('before_time')::timestamptz IS NULL
      OR (p.created_at, p.id) < (sqlc.narg('before_time')::timestamptz, sqlc.narg('before_id')::uuid)
  )
ORDER BY p.created_at DESC, p.id DESC
LIMIT $2;

-- name: LockMyPromotionForUpdate :one
SELECT
    p.id,
    p.current_revision_no,
    p.state,
    p.created_at,
    p.visible_since
FROM posts p
WHERE p.id = $1
  AND p.author_id = $2
  AND p.kind = 'promotion'
FOR UPDATE;

-- name: UpdatePromotionRevision :exec
UPDATE posts
SET current_revision_no = $2,
    state = 'pending_review',
    visible_since = NULL
WHERE id = $1;

-- name: WithdrawPromotion :exec
UPDATE posts
SET state = 'withdrawn',
    visible_since = NULL
WHERE id = $1;
