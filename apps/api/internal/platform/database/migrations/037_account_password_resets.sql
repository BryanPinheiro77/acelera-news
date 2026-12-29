CREATE TABLE account_password_resets (
    account_id bigint PRIMARY KEY REFERENCES account_passwords(account_id) ON DELETE CASCADE,
    token_hash bytea NOT NULL UNIQUE CHECK (octet_length(token_hash) = 32),
    requested_at timestamptz NOT NULL,
    expires_at timestamptz NOT NULL CHECK (expires_at > requested_at)
);
