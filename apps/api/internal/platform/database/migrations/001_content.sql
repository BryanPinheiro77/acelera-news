CREATE TABLE sources (
    id text PRIMARY KEY,
    name text NOT NULL,
    feed_url text NOT NULL UNIQUE,
    website_url text NOT NULL,
    permission_url text NOT NULL,
    content_scope text NOT NULL CHECK (content_scope = 'metadata_and_summary'),
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE articles (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    source_id text NOT NULL REFERENCES sources(id),
    source_entry_id text NOT NULL,
    original_url text NOT NULL,
    title text NOT NULL CHECK (length(title) BETWEEN 1 AND 500),
    summary text NOT NULL CHECK (length(summary) <= 1000),
    author text NOT NULL,
    original_language text NOT NULL,
    language_evidence text NOT NULL DEFAULT 'source_default',
    published_at timestamptz,
    source_updated_at timestamptz,
    collected_at timestamptz NOT NULL,
    last_seen_at timestamptz NOT NULL,
    content_hash bytea NOT NULL,
    content_version integer NOT NULL DEFAULT 1,
    technical_validation text NOT NULL DEFAULT 'passed' CHECK (technical_validation = 'passed'),
    evidence_status text NOT NULL DEFAULT 'not_checked' CHECK (evidence_status IN ('not_checked', 'passed', 'failed', 'inconclusive')),
    publication_status text NOT NULL DEFAULT 'withheld' CHECK (publication_status IN ('withheld', 'published', 'withdrawn')),
    withheld_reason text NOT NULL DEFAULT 'evidence_policy_pending',
    UNIQUE (source_id, source_entry_id),
    UNIQUE (source_id, original_url),
    CHECK (publication_status <> 'published' OR evidence_status = 'passed')
);

CREATE INDEX articles_public_order ON articles (id DESC)
    WHERE publication_status = 'published';

CREATE TABLE collection_runs (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    source_id text NOT NULL REFERENCES sources(id),
    started_at timestamptz NOT NULL,
    finished_at timestamptz NOT NULL DEFAULT now(),
    status text NOT NULL CHECK (status IN ('completed', 'failed')),
    fetched integer NOT NULL DEFAULT 0,
    rejected integer NOT NULL DEFAULT 0,
    duplicates integer NOT NULL DEFAULT 0,
    inserted integer NOT NULL DEFAULT 0,
    updated integer NOT NULL DEFAULT 0,
    unchanged integer NOT NULL DEFAULT 0,
    failure_code text
);
