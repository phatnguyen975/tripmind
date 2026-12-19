-- name: LockMatchingAccounts :many
SELECT
    id,
    role,
    status,
    matching_opted_in_at
FROM accounts
WHERE id = ANY(sqlc.arg(account_ids)::uuid[])
ORDER BY id ASC
FOR SHARE;

-- name: InsertMemberBlock :one
INSERT INTO member_blocks (
    blocker_id, blocked_id, blocked_at
) VALUES (
    $1, $2, $3
)
ON CONFLICT (blocker_id, blocked_id) DO NOTHING
RETURNING blocker_id, blocked_id, blocked_at;

-- name: ReadMemberBlock :one
SELECT
    mb.blocked_id,
    mb.blocked_at,
    a.display_name,
    a.avatar_url
FROM member_blocks mb
JOIN accounts a ON a.id = mb.blocked_id
WHERE mb.blocker_id = $1
  AND mb.blocked_id = $2;

-- name: DeleteMemberBlock :exec
DELETE FROM member_blocks
WHERE blocker_id = $1
  AND blocked_id = $2;

-- name: ListMemberBlocks :many
SELECT
    mb.blocked_id,
    mb.blocked_at,
    a.display_name,
    a.avatar_url
FROM member_blocks mb
JOIN accounts a ON a.id = mb.blocked_id
WHERE mb.blocker_id = sqlc.arg(blocker_id)::uuid
  AND (
      sqlc.narg(cursor_blocked_at)::timestamptz IS NULL
      OR (mb.blocked_at, mb.blocked_id) < (sqlc.narg(cursor_blocked_at)::timestamptz, sqlc.narg(cursor_blocked_id)::uuid)
  )
ORDER BY mb.blocked_at DESC, mb.blocked_id DESC
LIMIT sqlc.arg(page_limit)::integer;
