-- Account email waiting for delivery (#234). The code itself is never stored:
-- the mailer derives it from nonce with ACCOUNT_EMAIL_SECRET, and the code
-- tables keep only its hash. One pending message per kind and address; a
-- resend replaces it.
CREATE TABLE account_email_outbox (
    kind text NOT NULL CHECK (kind IN ('verification', 'password_reset')),
    email text NOT NULL,
    locale text NOT NULL CHECK (locale IN ('pt-BR', 'en', 'es')),
    nonce bytea NOT NULL UNIQUE CHECK (octet_length(nonce) = 32),
    expires_at timestamptz NOT NULL,
    attempts integer NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    next_attempt_at timestamptz NOT NULL DEFAULT statement_timestamp(),
    claimed_until timestamptz,
    PRIMARY KEY (kind, email)
);

CREATE INDEX account_email_outbox_due ON account_email_outbox (next_attempt_at);
CREATE INDEX account_email_outbox_email ON account_email_outbox (email);
