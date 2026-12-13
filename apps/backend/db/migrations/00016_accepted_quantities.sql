-- +goose Up
-- The constant default reads existing selections as one unit without
-- rewriting the table.
ALTER TABLE schedule_stop_options
    ADD COLUMN quantity bigint NOT NULL DEFAULT 1
        CONSTRAINT schedule_stop_options_quantity_check CHECK (quantity BETWEEN 1 AND 9007199254740991);

-- The run that supplied the accepted material. Save checks that it belongs to
-- the schedule's session.
ALTER TABLE schedule_revisions
    ADD COLUMN originating_run_id uuid
        CONSTRAINT schedule_revisions_originating_run_fkey REFERENCES agent_runs (id);

-- +goose Down
LOCK TABLE schedule_revisions, schedule_stop_options IN ACCESS EXCLUSIVE MODE;
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM schedule_revisions WHERE originating_run_id IS NOT NULL)
       OR EXISTS (SELECT 1 FROM schedule_stop_options WHERE quantity <> 1) THEN
        RAISE EXCEPTION 'accepted Agent Mode data exists; retain the schema and recover forward';
    END IF;
END
$$;
-- +goose StatementEnd

ALTER TABLE schedule_revisions DROP COLUMN originating_run_id;
ALTER TABLE schedule_stop_options DROP COLUMN quantity;
