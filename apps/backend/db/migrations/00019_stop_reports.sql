-- +goose Up
CREATE TABLE stop_reports (
    id uuid PRIMARY KEY,
    reporter_id uuid NOT NULL REFERENCES accounts (id),
    schedule_id uuid NOT NULL,
    revision_no bigint NOT NULL CHECK (revision_no > 0),
    stop_id uuid NOT NULL,
    reason text NOT NULL CHECK (reason IN ('closed', 'wrong_price', 'too_far', 'poor_fit')),
    reported_at timestamptz NOT NULL,
    CONSTRAINT stop_reports_stop_fkey
        FOREIGN KEY (schedule_id, revision_no, stop_id)
        REFERENCES schedule_stops (schedule_id, revision_no, stop_id),
    CONSTRAINT stop_reports_unique_per_reason
        UNIQUE (reporter_id, schedule_id, revision_no, stop_id, reason)
);

CREATE INDEX stop_reports_reporter_reported_idx
    ON stop_reports (reporter_id, reported_at DESC, id DESC);

CREATE INDEX stop_reports_schedule_reported_idx
    ON stop_reports (schedule_id, reported_at DESC, id DESC);

CREATE INDEX stop_reports_stop_reported_idx
    ON stop_reports (schedule_id, revision_no, stop_id, reported_at DESC, id DESC);

CREATE INDEX stop_reports_admin_reported_idx
    ON stop_reports (reported_at DESC, id DESC);

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM stop_reports) THEN
        RAISE EXCEPTION 'refusing to drop non-empty stop_reports';
    END IF;
    DROP TABLE stop_reports;
END $$;
-- +goose StatementEnd
