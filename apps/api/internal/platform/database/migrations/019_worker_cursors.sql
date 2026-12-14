-- Durable resume positions for bounded worker sweeps (ADR 0031). A lost or
-- reset cursor only repeats idempotent work; it never skips an article.
CREATE TABLE worker_cursors (
    name text PRIMARY KEY CHECK (name ~ '^[a-z0-9_]{1,64}$'),
    after_id bigint NOT NULL CHECK (after_id >= 0),
    through_id bigint NOT NULL CHECK (through_id >= after_id),
    sweep_started_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    updated_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
