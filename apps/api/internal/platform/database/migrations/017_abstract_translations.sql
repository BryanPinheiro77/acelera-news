-- Add a distinct scope without rewriting immutable translation history.
ALTER TABLE translations DROP CONSTRAINT translations_content_scope_check;
ALTER TABLE translations ADD CONSTRAINT translations_content_scope_check
    CHECK(content_scope IN ('title_summary','research_abstract'));
ALTER TABLE translation_results ADD COLUMN abstract text;
ALTER TABLE translation_results DROP CONSTRAINT translation_results_check;
ALTER TABLE translation_results ADD CONSTRAINT translation_results_body_check CHECK (
 (outcome='ready' AND reason='translation_completed' AND translation_kind IS NOT NULL AND
   ((title IS NOT NULL AND summary IS NOT NULL AND abstract IS NULL
      AND length(btrim(title)) BETWEEN 1 AND 500 AND length(summary)<=1000)
    OR (title IS NULL AND summary IS NULL AND abstract IS NOT NULL
      AND length(btrim(abstract)) BETWEEN 1 AND 32000 AND octet_length(abstract)<=32768)))
 OR (outcome<>'ready' AND title IS NULL AND summary IS NULL AND abstract IS NULL AND translation_kind IS NULL)
);

-- Result shape belongs to the immutable identity, never to model-supplied scope.
CREATE FUNCTION check_translation_result_scope() RETURNS trigger AS $$
DECLARE scope text;
BEGIN
 SELECT t.content_scope INTO scope FROM translation_attempts a
 JOIN translations t ON t.id=a.translation_id WHERE a.id=NEW.attempt_id;
 IF NEW.outcome='ready' AND
    ((scope='research_abstract' AND NEW.abstract IS NULL) OR
     (scope='title_summary' AND NEW.abstract IS NOT NULL)) THEN
   RAISE EXCEPTION 'translation result does not match its scope' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END;
$$ LANGUAGE plpgsql;
CREATE TRIGGER translation_result_scope BEFORE INSERT ON translation_results
 FOR EACH ROW EXECUTE FUNCTION check_translation_result_scope();

CREATE OR REPLACE VIEW translation_current AS
SELECT t.*, a.request_id,
    CASE WHEN a.id IS NULL THEN 'unavailable'
         WHEN r.attempt_id IS NULL THEN 'pending'
         WHEN r.outcome IN ('stale','canceled') THEN 'unavailable'
         ELSE r.outcome END AS status,
    r.reason,r.translation_kind,r.title,r.summary,r.provider,r.model,r.prompt_version,r.completed_at,r.abstract
FROM translations t
LEFT JOIN translation_attempts a ON a.translation_id=t.id AND a.id=t.current_attempt_id
LEFT JOIN translation_results r ON r.attempt_id=a.id;

CREATE OR REPLACE VIEW translation_reading_current AS
SELECT t.article_id,t.content_version,t.content_hash,t.original_language,t.content_scope,t.target_language,
    CASE WHEN j.translation_id IS NULL THEN t.status
         WHEN t.current_attempt_id IS NULL
              AND NOT EXISTS (SELECT 1 FROM translation_attempts a WHERE a.translation_id=t.id) THEN 'queued'
         WHEN t.status='pending' AND (l.expires_at IS NULL OR l.expires_at<=statement_timestamp()) THEN 'unavailable'
         ELSE t.status END AS status,
    t.title,t.summary,t.translation_kind,t.abstract
FROM translation_current t
LEFT JOIN translation_jobs j ON j.translation_id=t.id
LEFT JOIN translation_job_leases l ON l.translation_id=j.translation_id;
