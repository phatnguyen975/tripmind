-- name: InsertStopReport :one
INSERT INTO stop_reports (
    id, reporter_id, schedule_id, revision_no, stop_id, reason, reported_at
) VALUES (
    $1, $2, $3, $4, $5, $6, $7
)
RETURNING id, reporter_id, schedule_id, revision_no, stop_id, reason, reported_at;
