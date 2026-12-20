-- +goose Up
-- A subscription wakes an agent about a spec. cursor is the last event seq
-- delivered or skipped; pending_from and pending_to (0 when none) are the batch being
-- delivered. next_attempt_at is unix milliseconds.
CREATE TABLE subscriptions (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    tenant_id       TEXT NOT NULL,
    spec_id         INTEGER NOT NULL,
    agent           TEXT NOT NULL,
    session         TEXT NOT NULL DEFAULT '',
    level           INTEGER NOT NULL DEFAULT 2 CHECK (level IN (1, 2, 3)),
    state           TEXT NOT NULL DEFAULT 'active' CHECK (state IN ('active', 'ended', 'failed')),
    cursor          INTEGER NOT NULL,
    pending_from    INTEGER NOT NULL DEFAULT 0,
    pending_to      INTEGER NOT NULL DEFAULT 0,
    attempts        INTEGER NOT NULL DEFAULT 0,
    next_attempt_at INTEGER NOT NULL DEFAULT 0,
    last_delivered_at TEXT,
    last_error      TEXT NOT NULL DEFAULT '',
    created_by      TEXT NOT NULL,
    created_at      TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    updated_at      TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    UNIQUE (tenant_id, spec_id, agent),
    FOREIGN KEY (tenant_id, spec_id) REFERENCES specs (tenant_id, id) ON DELETE CASCADE
);
CREATE INDEX subscriptions_due ON subscriptions (state, next_attempt_at);
