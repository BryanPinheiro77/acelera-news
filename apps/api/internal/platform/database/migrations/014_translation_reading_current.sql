-- Read-only projection. Consumers still check exact identity, publication and
-- source rights. Queue ownership and attempt history remain private.
CREATE VIEW translation_reading_current AS
SELECT t.article_id,t.content_version,t.content_hash,t.original_language,t.content_scope,t.target_language,
    CASE WHEN j.translation_id IS NULL THEN t.status
         WHEN t.current_attempt_id IS NULL
              AND NOT EXISTS (SELECT 1 FROM translation_attempts a WHERE a.translation_id=t.id) THEN 'queued'
         WHEN t.status='pending' AND (l.expires_at IS NULL OR l.expires_at<=statement_timestamp()) THEN 'unavailable'
         ELSE t.status END AS status,
    t.title,t.summary,t.translation_kind
FROM translation_current t
LEFT JOIN translation_jobs j ON j.translation_id=t.id
LEFT JOIN translation_job_leases l ON l.translation_id=j.translation_id;
