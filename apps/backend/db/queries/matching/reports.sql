-- name: ReadAccountRoleStatusConsent :one
SELECT
    id,
    role,
    status,
    matching_opted_in_at
FROM accounts
WHERE id = $1;

-- name: InsertMemberReport :one
INSERT INTO member_reports (
    id, reporter_id, reported_account_id, reason, reported_at, create_key, create_digest
) VALUES (
    $1, $2, $3, $4, $5, $6, $7
)
ON CONFLICT (reporter_id, create_key) DO NOTHING
RETURNING id, reporter_id, reported_account_id, reason, reported_at, create_key, create_digest;

-- name: ReadMemberReportByCreateKey :one
SELECT
    id,
    reporter_id,
    reported_account_id,
    reason,
    reported_at,
    create_key,
    create_digest
FROM member_reports
WHERE reporter_id = $1
  AND create_key = $2;

-- name: ListAdminMemberReports :many
SELECT
    mr.id,
    mr.reason,
    mr.reported_at,
    mr.reporter_id,
    reporter.display_name AS reporter_display_name,
    mr.reported_account_id,
    reported.display_name AS reported_display_name
FROM member_reports mr
JOIN accounts reporter ON reporter.id = mr.reporter_id
JOIN accounts reported ON reported.id = mr.reported_account_id
WHERE (sqlc.narg(reporter_id)::uuid IS NULL OR mr.reporter_id = sqlc.narg(reporter_id)::uuid)
  AND (sqlc.narg(reported_account_id)::uuid IS NULL OR mr.reported_account_id = sqlc.narg(reported_account_id)::uuid)
  AND (
      sqlc.narg(cursor_reported_at)::timestamptz IS NULL
      OR (mr.reported_at, mr.id) < (sqlc.narg(cursor_reported_at)::timestamptz, sqlc.narg(cursor_report_id)::uuid)
  )
ORDER BY mr.reported_at DESC, mr.id DESC
LIMIT sqlc.arg(page_limit)::integer;
