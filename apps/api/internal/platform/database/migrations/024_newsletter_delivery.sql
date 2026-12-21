CREATE TABLE newsletter_subscriptions (
    id text PRIMARY KEY CHECK (length(id)=32),
    recipient_key bytea NOT NULL UNIQUE CHECK (octet_length(recipient_key)=32),
    email text CHECK (length(email) BETWEEN 3 AND 254),
    state text NOT NULL CHECK (state IN ('pending','active','canceled')),
    generation bigint NOT NULL DEFAULT 1 CHECK (generation>0),
    consent_version text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    pending_since timestamptz,
    confirmed_at timestamptz,
    confirmation_hash bytea UNIQUE CHECK (octet_length(confirmation_hash)=32),
    confirmation_expires_at timestamptz,
    CHECK ((state='pending' AND email IS NOT NULL AND pending_since IS NOT NULL AND confirmation_hash IS NOT NULL AND confirmation_expires_at IS NOT NULL)
        OR (state='active' AND email IS NOT NULL AND confirmed_at IS NOT NULL AND confirmation_hash IS NULL)
        OR (state='canceled' AND email IS NULL AND confirmation_hash IS NULL))
);
CREATE INDEX newsletter_pending_retention ON newsletter_subscriptions(pending_since) WHERE state='pending';
CREATE TABLE newsletter_editions (
    id text PRIMARY KEY CHECK (length(id)=32),
    cutoff timestamptz NOT NULL UNIQUE,
    selection jsonb NOT NULL CHECK (octet_length(selection::text)<=1048576),
    stories jsonb NOT NULL CHECK (jsonb_typeof(stories)='array' AND jsonb_array_length(stories) BETWEEN 0 AND 5 AND octet_length(stories::text)<=131072),
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE newsletter_deliveries (
    id text PRIMARY KEY CHECK (length(id)=32),
    kind text NOT NULL CHECK (kind IN ('confirmation','edition')),
    subscription_id text REFERENCES newsletter_subscriptions(id) ON DELETE SET NULL,
    recipient_key bytea NOT NULL CHECK (octet_length(recipient_key)=32),
    generation bigint NOT NULL CHECK (generation>0),
    edition_id text REFERENCES newsletter_editions(id),
    state text NOT NULL CHECK (state IN ('unknown','accepted','rejected')),
    provider_id text CHECK (length(provider_id) BETWEEN 1 AND 128),
    unsubscribe_hash bytea UNIQUE CHECK (octet_length(unsubscribe_hash)=32),
    created_at timestamptz NOT NULL DEFAULT now(),
    completed_at timestamptz,
    UNIQUE(edition_id,recipient_key),
    CHECK ((kind='edition' AND edition_id IS NOT NULL) OR (kind='confirmation' AND edition_id IS NULL)),
    CHECK ((state='unknown' AND completed_at IS NULL) OR (state<>'unknown' AND completed_at IS NOT NULL))
);
CREATE INDEX newsletter_deliveries_retention ON newsletter_deliveries(created_at);
CREATE INDEX newsletter_confirm_cooldown ON newsletter_deliveries(recipient_key,created_at) WHERE kind='confirmation';
CREATE TABLE newsletter_send_days (
    day date PRIMARY KEY,
    attempts integer NOT NULL CHECK (attempts BETWEEN 1 AND 100)
);
