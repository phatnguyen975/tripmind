-- name: ReadAgentUsageLimits :many
SELECT scope, daily_limit, revision, last_changed_at
FROM agent_quota_settings
ORDER BY scope;

-- name: LockAgentUsageLimitForUpdate :one
SELECT scope, daily_limit, revision, last_changed_at
FROM agent_quota_settings
WHERE scope = sqlc.arg(scope)
FOR UPDATE;

-- name: UpdateAgentUsageLimit :one
UPDATE agent_quota_settings
SET daily_limit = sqlc.arg(daily_limit),
    revision = sqlc.arg(revision),
    last_changed_at = sqlc.arg(last_changed_at)
WHERE scope = sqlc.arg(scope)
RETURNING scope, daily_limit, revision, last_changed_at;

-- name: InsertAgentUsageLimitChange :one
INSERT INTO agent_quota_setting_changes (
    id,
    scope,
    previous_limit,
    new_limit,
    revision,
    admin_id,
    changed_at
) VALUES (
    sqlc.arg(id),
    sqlc.arg(scope),
    sqlc.arg(previous_limit),
    sqlc.arg(new_limit),
    sqlc.arg(revision),
    sqlc.arg(admin_id),
    sqlc.arg(changed_at)
)
RETURNING id;

-- name: ListAgentUsageLimitChanges :many
SELECT c.id, c.scope, c.previous_limit, c.new_limit, c.revision, c.changed_at, c.admin_id, a.display_name
FROM agent_quota_setting_changes c
JOIN accounts a ON a.id = c.admin_id
WHERE (sqlc.narg(scope)::text IS NULL OR c.scope = sqlc.narg(scope)::text)
  AND (
    sqlc.narg(cursor_changed_at)::timestamptz IS NULL
    OR (c.changed_at, c.id) < (sqlc.narg(cursor_changed_at)::timestamptz, sqlc.narg(cursor_id)::uuid)
  )
ORDER BY c.changed_at DESC, c.id DESC
LIMIT sqlc.arg(page_limit);
