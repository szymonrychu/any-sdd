-- +goose Up

-- Tenant-wide spec rank, 1 = highest; existing specs are ranked by id descending
-- so the board looks unchanged. New specs get max + 1 from the store.
ALTER TABLE specs ADD COLUMN priority INTEGER NOT NULL DEFAULT 0;

UPDATE specs SET priority = (
    SELECT COUNT(*) FROM specs s2 WHERE s2.tenant_id = specs.tenant_id AND s2.id >= specs.id
);
