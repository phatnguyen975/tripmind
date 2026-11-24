-- +goose Up
CREATE SCHEMA trip;

-- +goose Down
DROP SCHEMA trip;
