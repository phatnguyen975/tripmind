-- +goose Up
-- The current claim sets this boundary. Existing rows keep their counters and
-- get a fresh boundary when claimed by the upgraded executor.
ALTER TABLE agent_runs ADD COLUMN processing_accounted_at timestamptz;
CREATE INDEX agent_run_events_reserved_idx ON agent_run_events (run_id) WHERE outcome = 'reserved';

-- +goose Down
DROP INDEX agent_run_events_reserved_idx;
ALTER TABLE agent_runs DROP COLUMN processing_accounted_at;
