-- Captured inputs and completed outcomes are separate append-only records.
-- No trigger or statement in this migration publishes or updates an article.
CREATE TABLE verification_attempts (
    id text PRIMARY KEY CHECK (id ~ '^[A-Za-z0-9_-]{1,128}$'),
    article_id bigint NOT NULL REFERENCES articles(id),
    source_id text NOT NULL REFERENCES sources(id),
    original_url text NOT NULL CHECK (length(original_url) BETWEEN 1 AND 4096),
    original_language text NOT NULL CHECK (length(original_language) BETWEEN 1 AND 64),
    source_published_at timestamptz,
    content_version integer NOT NULL CHECK (content_version>0),
    content_hash bytea NOT NULL CHECK (octet_length(content_hash)=32),
    title text NOT NULL CHECK (length(title) BETWEEN 1 AND 500),
    summary text NOT NULL CHECK (length(summary)<=1000),
    input_snapshot text NOT NULL CHECK (input_snapshot ~ '^[0-9a-f]{64}$'),
    extraction_contract text NOT NULL CHECK (extraction_contract='extraction-v1'),
    assessment_contract text NOT NULL CHECK (assessment_contract='v1'),
    policy_version text NOT NULL CHECK (policy_version='offline-primary-evidence-v1'),
    extraction_prompt text NOT NULL CHECK (extraction_prompt ~ '^[A-Za-z0-9_.-]{1,128}$'),
    assessment_prompt text NOT NULL CHECK (assessment_prompt ~ '^[A-Za-z0-9_.-]{1,128}$'),
    model text NOT NULL CHECK (model ~ '^[A-Za-z0-9_.-]{1,128}$'),
    captured_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX verification_attempts_article_version ON verification_attempts(article_id,content_version);

CREATE TABLE verification_results (
    attempt_id text PRIMARY KEY REFERENCES verification_attempts(id),
    request_snapshot text CHECK (request_snapshot ~ '^[0-9a-f]{64}$'),
    completion_hash bytea NOT NULL CHECK (octet_length(completion_hash)=32),
    policy_outcome text NOT NULL CHECK (policy_outcome IN ('eligible','withheld','failed')),
    reason text NOT NULL CHECK (reason IN (
        'offline_policy_satisfied','insufficient_evidence','contradictory_evidence',
        'invalid_assessment','snapshot_mismatch','incomplete_claims',
        'invalid_claim_reference','invalid_evidence_reference',
        'provider_failure','invalid_extraction_output','invalid_assessment_output',
        'budget_exhausted','canceled','retrieval_failure'
    )),
    applicability text NOT NULL CHECK (applicability IN ('current','stale')),
    observed_content_version integer NOT NULL CHECK (observed_content_version>0),
    observed_content_hash bytea NOT NULL CHECK (octet_length(observed_content_hash)=32),
    references_manifest jsonb NOT NULL CHECK (
        jsonb_typeof(references_manifest)='object'
        AND octet_length(references_manifest::text)<=65536
    ),
    completed_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    CHECK ((policy_outcome='failed' AND request_snapshot IS NULL)
        OR (policy_outcome IN ('eligible','withheld') AND request_snapshot IS NOT NULL)),
    CHECK ((policy_outcome='eligible' AND reason='offline_policy_satisfied')
        OR (policy_outcome='withheld' AND reason IN (
            'insufficient_evidence','contradictory_evidence','invalid_assessment',
            'snapshot_mismatch','incomplete_claims','invalid_claim_reference','invalid_evidence_reference'))
        OR (policy_outcome='failed' AND reason IN (
            'provider_failure','invalid_extraction_output','invalid_assessment_output',
            'budget_exhausted','canceled','retrieval_failure')))
);

CREATE FUNCTION reject_verification_history_mutation() RETURNS trigger AS $$
BEGIN
    RAISE EXCEPTION 'verification history is append-only' USING ERRCODE='55000';
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER verification_attempts_immutable BEFORE UPDATE OR DELETE ON verification_attempts
    FOR EACH ROW EXECUTE FUNCTION reject_verification_history_mutation();
CREATE TRIGGER verification_attempts_no_truncate BEFORE TRUNCATE ON verification_attempts
    FOR EACH STATEMENT EXECUTE FUNCTION reject_verification_history_mutation();
CREATE TRIGGER verification_results_immutable BEFORE UPDATE OR DELETE ON verification_results
    FOR EACH ROW EXECUTE FUNCTION reject_verification_history_mutation();
CREATE TRIGGER verification_results_no_truncate BEFORE TRUNCATE ON verification_results
    FOR EACH STATEMENT EXECUTE FUNCTION reject_verification_history_mutation();
