-- Durable enqueue identity only. No claim, lease, worker or dispatch is enabled.
-- translations already owns the exact article/version/hash/scope/locale key.
CREATE TABLE translation_jobs (
    translation_id bigint PRIMARY KEY REFERENCES translations(id),
    enqueued_at timestamptz NOT NULL DEFAULT clock_timestamp()
);

-- An intent is not an execution attempt. Retain it across retries/corrections;
-- future processing state must not erase or change which key was requested.
CREATE TRIGGER translation_jobs_immutable BEFORE UPDATE OR DELETE ON translation_jobs
    FOR EACH ROW EXECUTE FUNCTION reject_translation_history_mutation();
CREATE TRIGGER translation_jobs_no_truncate BEFORE TRUNCATE ON translation_jobs
    FOR EACH STATEMENT EXECUTE FUNCTION reject_translation_history_mutation();
