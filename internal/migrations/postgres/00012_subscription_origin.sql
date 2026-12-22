-- +goose Up
-- Subscription origin (S-89): origin 'review' marks the subscription any-sdd
-- creates for the spec's wake agent when the spec moves to review; until the
-- spec is approved it wakes only on the approve verdict. '' is a subscription
-- an agent or approver made.
ALTER TABLE subscriptions ADD COLUMN origin TEXT NOT NULL DEFAULT '' CHECK (origin IN ('', 'review'));
