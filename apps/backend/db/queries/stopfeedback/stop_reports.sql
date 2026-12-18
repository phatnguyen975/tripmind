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
