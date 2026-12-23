-- AI-written article bodies (ADR 0058). Only the model's own prose and the
-- URLs it was written from are stored; fetched publisher text never is.
ALTER TABLE provider_attempts DROP CONSTRAINT provider_attempts_operation_check;
ALTER TABLE provider_attempts ADD CONSTRAINT provider_attempts_operation_check
    CHECK (operation IN ('search', 'fetch', 'extract', 'assess', 'translate', 'write'));

-- One row per try. A row without an outcome belongs to a stopped worker and
-- counts toward the retry bound like a failure. 'deferred' records a provider
-- budget refusal before anything was sent: it spaces retries but does not
-- count toward the bound.
CREATE TABLE article_body_attempts (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    article_id bigint NOT NULL REFERENCES articles(id),
    content_version integer NOT NULL CHECK (content_version > 0),
    language text NOT NULL CHECK (language IN ('pt-BR', 'en', 'es')),
    started_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    outcome text CHECK (outcome IN ('written', 'insufficient', 'unavailable', 'failed', 'deferred')),
    reason text CHECK (reason IS NULL OR reason ~ '^[a-z_]{1,64}$'),
    finished_at timestamptz,
    CHECK ((outcome IS NULL) = (finished_at IS NULL))
);
CREATE INDEX article_body_attempts_article ON article_body_attempts (article_id, content_version, language);

CREATE TABLE article_bodies (
    article_id bigint NOT NULL REFERENCES articles(id),
    content_version integer NOT NULL CHECK (content_version > 0),
    content_hash bytea NOT NULL CHECK (octet_length(content_hash) = 32),
    language text NOT NULL CHECK (language IN ('pt-BR', 'en', 'es')),
    paragraphs text[] NOT NULL CHECK (cardinality(paragraphs) BETWEEN 3 AND 8),
    -- [{"url": "...", "role": "original" | "corroborating"}], original first.
    sources jsonb NOT NULL CHECK (jsonb_typeof(sources) = 'array' AND jsonb_array_length(sources) BETWEEN 1 AND 9
        AND octet_length(sources::text) <= 40000),
    prompt_version text NOT NULL CHECK (prompt_version ~ '^[a-z0-9-]{1,64}$'),
    model text NOT NULL CHECK (length(model) BETWEEN 1 AND 200),
    attempt_id bigint NOT NULL UNIQUE REFERENCES article_body_attempts(id),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY (article_id, content_version, language),
    CHECK (octet_length(array_to_string(paragraphs, '')) <= 24000)
);
