-- name: ReadScheduleForStopReportWrite :one
SELECT
    s.id,
    s.creator_id,
    s.group_id,
    tg.name AS group_name,
    s.mode,
    s.current_revision_no,
    (
        (s.group_id IS NULL AND s.creator_id = sqlc.arg(actor_id)::uuid)
        OR (
            s.group_id IS NOT NULL
            AND EXISTS (
                SELECT 1
                FROM group_memberships gm
                WHERE gm.group_id = s.group_id
                  AND gm.account_id = sqlc.arg(actor_id)::uuid
            )
        )
    ) AS has_access
FROM schedules s
LEFT JOIN travel_groups tg ON tg.id = s.group_id
WHERE s.id = sqlc.arg(schedule_id)::uuid
FOR SHARE OF s;

-- name: ReadScheduleStopSummary :one
SELECT
    st.stop_id,
    st.day_date,
    st.starts_at,
    st.ends_at,
    st.place_id,
    cp.name_vi,
    cp.name AS name_en,
    cp.indoor_outdoor
FROM schedule_stops st
JOIN checked_places cp
  ON cp.release_id = st.checked_release_id
 AND cp.place_id = st.place_id
WHERE st.schedule_id = $1
  AND st.revision_no = $2
  AND st.stop_id = $3;

-- name: ReadReporterDisplayName :one
SELECT display_name
FROM accounts
WHERE id = $1;

-- name: InsertStopReport :one
INSERT INTO stop_reports (
    id, reporter_id, schedule_id, revision_no, stop_id, reason, reported_at
) VALUES (
    $1, $2, $3, $4, $5, $6, $7
)
RETURNING id, reporter_id, schedule_id, revision_no, stop_id, reason, reported_at;

-- name: CheckScheduleReadAccess :one
SELECT EXISTS (
    SELECT 1
    FROM schedules s
    WHERE s.id = sqlc.arg(schedule_id)::uuid
      AND (
          (s.group_id IS NULL AND s.creator_id = sqlc.arg(actor_id)::uuid)
          OR (
              s.group_id IS NOT NULL
              AND EXISTS (
                  SELECT 1
                  FROM group_memberships gm
                  WHERE gm.group_id = s.group_id
                    AND gm.account_id = sqlc.arg(actor_id)::uuid
              )
          )
      )
) AS has_access;

-- name: ListMyStopReports :many
SELECT
    sr.id,
    sr.reporter_id,
    sr.schedule_id,
    sr.revision_no,
    sr.stop_id,
    sr.reason,
    sr.reported_at,
    s.current_revision_no,
    s.mode,
    s.group_id,
    tg.name AS group_name,
    st.day_date,
    st.starts_at,
    st.ends_at,
    st.place_id,
    cp.name_vi,
    cp.name AS name_en,
    cp.indoor_outdoor,
    acc.display_name AS reporter_display_name
FROM stop_reports sr
JOIN schedules s ON s.id = sr.schedule_id
LEFT JOIN travel_groups tg ON tg.id = s.group_id
JOIN schedule_stops st
  ON st.schedule_id = sr.schedule_id
 AND st.revision_no = sr.revision_no
 AND st.stop_id = sr.stop_id
JOIN checked_places cp
  ON cp.release_id = st.checked_release_id
 AND cp.place_id = st.place_id
JOIN accounts acc ON acc.id = sr.reporter_id
WHERE sr.reporter_id = sqlc.arg(actor_id)::uuid
  AND (
      (s.group_id IS NULL AND s.creator_id = sqlc.arg(actor_id)::uuid)
      OR (
          s.group_id IS NOT NULL
          AND EXISTS (
              SELECT 1
              FROM group_memberships gm
              WHERE gm.group_id = s.group_id
                AND gm.account_id = sqlc.arg(actor_id)::uuid
          )
      )
  )
  AND (sqlc.narg(reason)::text IS NULL OR sr.reason = sqlc.narg(reason)::text)
  AND (
      sqlc.narg(cursor_reported_at)::timestamptz IS NULL
      OR (sr.reported_at, sr.id) < (sqlc.narg(cursor_reported_at)::timestamptz, sqlc.narg(cursor_report_id)::uuid)
  )
ORDER BY sr.reported_at DESC, sr.id DESC
LIMIT sqlc.arg(page_limit)::integer;

-- name: ListScheduleStopReports :many
SELECT
    sr.id,
    sr.reporter_id,
    sr.schedule_id,
    sr.revision_no,
    sr.stop_id,
    sr.reason,
    sr.reported_at,
    s.current_revision_no,
    s.mode,
    s.group_id,
    tg.name AS group_name,
    st.day_date,
    st.starts_at,
    st.ends_at,
    st.place_id,
    cp.name_vi,
    cp.name AS name_en,
    cp.indoor_outdoor,
    acc.display_name AS reporter_display_name
FROM stop_reports sr
JOIN schedules s ON s.id = sr.schedule_id
LEFT JOIN travel_groups tg ON tg.id = s.group_id
JOIN schedule_stops st
  ON st.schedule_id = sr.schedule_id
 AND st.revision_no = sr.revision_no
 AND st.stop_id = sr.stop_id
JOIN checked_places cp
  ON cp.release_id = st.checked_release_id
 AND cp.place_id = st.place_id
JOIN accounts acc ON acc.id = sr.reporter_id
WHERE sr.schedule_id = sqlc.arg(schedule_id)::uuid
  AND (sqlc.narg(reason)::text IS NULL OR sr.reason = sqlc.narg(reason)::text)
  AND (sqlc.narg(stop_id)::uuid IS NULL OR sr.stop_id = sqlc.narg(stop_id)::uuid)
  AND (sqlc.narg(revision_no)::bigint IS NULL OR sr.revision_no = sqlc.narg(revision_no)::bigint)
  AND (
      sqlc.narg(cursor_reported_at)::timestamptz IS NULL
      OR (sr.reported_at, sr.id) < (sqlc.narg(cursor_reported_at)::timestamptz, sqlc.narg(cursor_report_id)::uuid)
  )
ORDER BY sr.reported_at DESC, sr.id DESC
LIMIT sqlc.arg(page_limit)::integer;

-- name: ListAdminStopReports :many
SELECT
    sr.id,
    sr.reporter_id,
    sr.schedule_id,
    sr.revision_no,
    sr.stop_id,
    sr.reason,
    sr.reported_at,
    s.current_revision_no,
    s.mode,
    s.group_id,
    tg.name AS group_name,
    rev.originating_run_id,
    st.day_date,
    st.starts_at,
    st.ends_at,
    st.place_id,
    cp.name_vi,
    cp.name AS name_en,
    cp.indoor_outdoor,
    acc.display_name AS reporter_display_name
FROM stop_reports sr
JOIN schedules s ON s.id = sr.schedule_id
JOIN schedule_revisions rev
  ON rev.schedule_id = sr.schedule_id
 AND rev.revision_no = sr.revision_no
LEFT JOIN travel_groups tg ON tg.id = s.group_id
JOIN schedule_stops st
  ON st.schedule_id = sr.schedule_id
 AND st.revision_no = sr.revision_no
 AND st.stop_id = sr.stop_id
JOIN checked_places cp
  ON cp.release_id = st.checked_release_id
 AND cp.place_id = st.place_id
JOIN accounts acc ON acc.id = sr.reporter_id
WHERE (sqlc.narg(reason)::text IS NULL OR sr.reason = sqlc.narg(reason)::text)
  AND (sqlc.narg(mode)::text IS NULL OR s.mode = sqlc.narg(mode)::text)
  AND (sqlc.narg(schedule_id)::uuid IS NULL OR sr.schedule_id = sqlc.narg(schedule_id)::uuid)
  AND (sqlc.narg(run_id)::uuid IS NULL OR rev.originating_run_id = sqlc.narg(run_id)::uuid)
  AND (
      sqlc.narg(cursor_reported_at)::timestamptz IS NULL
      OR (sr.reported_at, sr.id) < (sqlc.narg(cursor_reported_at)::timestamptz, sqlc.narg(cursor_report_id)::uuid)
  )
ORDER BY sr.reported_at DESC, sr.id DESC
LIMIT sqlc.arg(page_limit)::integer;

-- name: GetAdminStopReport :one
SELECT
    sr.id,
    sr.reporter_id,
    sr.schedule_id,
    sr.revision_no,
    sr.stop_id,
    sr.reason,
    sr.reported_at,
    s.current_revision_no,
    s.mode,
    s.group_id,
    tg.name AS group_name,
    rev.originating_run_id,
    st.day_date,
    st.starts_at,
    st.ends_at,
    st.place_id,
    cp.name_vi,
    cp.name AS name_en,
    cp.indoor_outdoor,
    acc.display_name AS reporter_display_name
FROM stop_reports sr
JOIN schedules s ON s.id = sr.schedule_id
JOIN schedule_revisions rev
  ON rev.schedule_id = sr.schedule_id
 AND rev.revision_no = sr.revision_no
LEFT JOIN travel_groups tg ON tg.id = s.group_id
JOIN schedule_stops st
  ON st.schedule_id = sr.schedule_id
 AND st.revision_no = sr.revision_no
 AND st.stop_id = sr.stop_id
JOIN checked_places cp
  ON cp.release_id = st.checked_release_id
 AND cp.place_id = st.place_id
JOIN accounts acc ON acc.id = sr.reporter_id
WHERE sr.id = sqlc.arg(report_id)::uuid;

-- name: GetAdminAgentRun :one
SELECT
    id,
    state,
    tool_attempt_count,
    repair_rounds_used,
    processing_ms,
    checkpoint
FROM agent_runs
WHERE id = sqlc.arg(run_id)::uuid;

-- name: ListAdminAgentRunEvents :many
SELECT
    event_no,
    stage_revision,
    event_type,
    outcome,
    recorded_at,
    details
FROM agent_run_events
WHERE run_id = sqlc.arg(run_id)::uuid
  AND event_type IN ('tool_attempt', 'repair', 'validation')
ORDER BY event_no ASC;
