-- Single-operator admin panel (ADR 0060). Only SHA-256 digests of session
-- tokens are stored, so a database read yields no usable session. credential
-- is a digest of the configured password hash: changing the password ends
-- every session.
CREATE TABLE admin_sessions (
    token_hash bytea PRIMARY KEY CHECK (octet_length(token_hash) = 32),
    credential bytea NOT NULL CHECK (octet_length(credential) = 32),
    created_at timestamptz NOT NULL DEFAULT now(),
    last_seen_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL,
    CHECK (expires_at > created_at)
);
CREATE INDEX admin_sessions_expiry ON admin_sessions(expires_at);

-- Failed logins, kept one day, throttle per client address and overall.
CREATE TABLE admin_login_failures (
    client text NOT NULL CHECK (length(client) BETWEEN 1 AND 64),
    failed_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX admin_login_failures_time ON admin_login_failures(failed_at);
