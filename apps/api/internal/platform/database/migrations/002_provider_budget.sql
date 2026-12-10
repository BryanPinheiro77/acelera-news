-- One application-wide gate serializes short budget transactions, never HTTP calls.
CREATE TABLE provider_budget_gate (
    id smallint PRIMARY KEY CHECK (id = 1)
);
INSERT INTO provider_budget_gate (id) VALUES (1);

CREATE TABLE provider_budget_runs (
    id text PRIMARY KEY CHECK (length(id) BETWEEN 1 AND 128),
    used integer NOT NULL DEFAULT 0 CHECK (used BETWEEN 0 AND 32)
);

CREATE TABLE provider_budget_days (
    day date PRIMARY KEY,
    used integer NOT NULL DEFAULT 0 CHECK (used BETWEEN 0 AND 512)
);

CREATE TABLE provider_attempts (
    id text PRIMARY KEY CHECK (length(id) BETWEEN 1 AND 128),
    run_id text NOT NULL REFERENCES provider_budget_runs(id),
    day date NOT NULL REFERENCES provider_budget_days(day),
    operation text NOT NULL CHECK (operation IN ('search', 'fetch', 'extract', 'assess')),
    state text NOT NULL DEFAULT 'reserved'
        CHECK (state IN ('reserved', 'dispatched', 'succeeded', 'failed', 'unknown', 'canceled')),
    prompt_tokens bigint,
    completion_tokens bigint,
    total_tokens bigint,
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    updated_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    CHECK (
        (prompt_tokens IS NULL AND completion_tokens IS NULL AND total_tokens IS NULL)
        OR (prompt_tokens IS NOT NULL AND completion_tokens IS NOT NULL AND total_tokens IS NOT NULL
            AND prompt_tokens >= 0 AND completion_tokens >= 0 AND total_tokens >= prompt_tokens
            AND total_tokens - prompt_tokens = completion_tokens)
    ),
    CHECK (state NOT IN ('reserved', 'dispatched', 'canceled') OR total_tokens IS NULL)
);

-- Uncertain dispatch retains capacity even across a restart or UTC day rollover.
CREATE UNIQUE INDEX provider_one_unresolved_attempt ON provider_attempts ((1))
    WHERE state IN ('reserved', 'dispatched', 'unknown');
CREATE INDEX provider_attempts_run ON provider_attempts (run_id);
CREATE INDEX provider_attempts_day ON provider_attempts (day);
