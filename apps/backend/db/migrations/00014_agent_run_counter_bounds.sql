-- +goose Up
ALTER TABLE agent_runs
    ADD CONSTRAINT agent_runs_tool_attempt_limit_check CHECK (tool_attempt_count <= 12),
    ADD CONSTRAINT agent_runs_repair_round_limit_check CHECK (repair_rounds_used <= 2),
    ADD CONSTRAINT agent_runs_processing_limit_check CHECK (processing_ms <= 90000);

-- +goose Down
ALTER TABLE agent_runs
    DROP CONSTRAINT agent_runs_processing_limit_check,
    DROP CONSTRAINT agent_runs_repair_round_limit_check,
    DROP CONSTRAINT agent_runs_tool_attempt_limit_check;
