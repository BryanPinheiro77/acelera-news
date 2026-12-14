-- Offline scheduling state. A reservation owns one source until expiry, and
-- only its current owner may commit a scheduled collection outcome.
CREATE TABLE collection_schedule (
    source_id text PRIMARY KEY REFERENCES sources(id),
    feed_url text NOT NULL CHECK (length(feed_url) BETWEEN 1 AND 4096),
    next_due_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    owner_token text CHECK (length(owner_token) BETWEEN 1 AND 128),
    lease_expires_at timestamptz,
    last_attempt_at timestamptz,
    last_success_at timestamptz,
    last_changed_at timestamptz,
    consecutive_failures smallint NOT NULL DEFAULT 0 CHECK (consecutive_failures BETWEEN 0 AND 3),
    last_failure text CHECK (last_failure IN ('fetch_failed','invalid_feed','http_refused','canceled','interrupted')),
    etag text NOT NULL DEFAULT '' CHECK (octet_length(etag)<=512),
    last_modified text NOT NULL DEFAULT '' CHECK (octet_length(last_modified)<=128),
    CHECK ((owner_token IS NULL) = (lease_expires_at IS NULL)),
    CHECK (owner_token IS NULL OR last_attempt_at IS NOT NULL)
);
