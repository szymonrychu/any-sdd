-- +goose Up
-- Stable option ids for decision trees (S-88): option_ids is a JSON array of
-- positive integers parallel to options (same length and order), unique within
-- the decision. parent_id and parent_option place a follow-up decision under
-- one option of its parent (0 for none). options keeps its string format.
ALTER TABLE decisions ADD COLUMN option_ids TEXT NOT NULL DEFAULT '[]';
ALTER TABLE decisions ADD COLUMN parent_id BIGINT NOT NULL DEFAULT 0;
ALTER TABLE decisions ADD COLUMN parent_option BIGINT NOT NULL DEFAULT 0;
UPDATE decisions d SET option_ids = (
	SELECT COALESCE(json_agg(o.n ORDER BY o.n), '[]'::json)::text
	FROM json_array_elements_text(d.options::json) WITH ORDINALITY AS o(v, n));
CREATE INDEX decisions_parent ON decisions (tenant_id, spec_id, parent_id);
