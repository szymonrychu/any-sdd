-- +goose Up
-- What proves the work of a task: required from an agent that closes it.
ALTER TABLE tasks ADD COLUMN evidence TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE tasks DROP COLUMN evidence;
