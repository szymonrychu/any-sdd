-- +goose Up
-- Stable option ids for decision trees (S-88): option_ids is a JSON array of
-- positive integers parallel to options (same length and order), unique within
-- the decision. parent_id and parent_option place a follow-up decision under
-- one option of its parent (0 for none). options keeps its string format.
ALTER TABLE decisions ADD COLUMN option_ids TEXT NOT NULL DEFAULT '[]';
ALTER TABLE decisions ADD COLUMN parent_id INTEGER NOT NULL DEFAULT 0;
ALTER TABLE decisions ADD COLUMN parent_option INTEGER NOT NULL DEFAULT 0;
UPDATE decisions SET option_ids = (SELECT json_group_array(j.key + 1) FROM (SELECT key FROM json_each(decisions.options) ORDER BY key) j);
CREATE INDEX decisions_parent ON decisions (tenant_id, spec_id, parent_id);
