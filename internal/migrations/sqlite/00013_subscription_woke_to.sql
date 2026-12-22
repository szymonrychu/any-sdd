-- +goose Up
-- Subscription woke_to (S-89): the to seq of the last batch delivered to the
-- agent (a wake), 0 before the first. A skipped batch advances the cursor but
-- not woke_to, so the decisions answered since the last wake are the ones
-- decided after it.
ALTER TABLE subscriptions ADD COLUMN woke_to INTEGER NOT NULL DEFAULT 0;
