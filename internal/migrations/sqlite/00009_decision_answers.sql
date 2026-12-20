-- +goose Up
-- An owner's own answer (chosen stays -1) and an open request for more
-- information on a decision.
ALTER TABLE decisions ADD COLUMN answer TEXT NOT NULL DEFAULT '';
ALTER TABLE decisions ADD COLUMN info_request TEXT NOT NULL DEFAULT '';
