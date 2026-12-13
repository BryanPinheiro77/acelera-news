-- Storage foundation only. No jobs, permission changes or runtime activation.
CREATE TABLE translations (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    article_id bigint NOT NULL REFERENCES articles(id),
    content_version integer NOT NULL CHECK (content_version>0),
    content_hash bytea NOT NULL CHECK (octet_length(content_hash)=32 AND content_hash<>decode(repeat('00',32),'hex')),
    original_language text NOT NULL CHECK (length(original_language) BETWEEN 1 AND 64),
    content_scope text NOT NULL CHECK (content_scope='title_summary'),
    target_language text NOT NULL CHECK (target_language IN ('pt-BR','en','es')),
    current_attempt_id bigint,
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    UNIQUE (article_id,content_version,content_hash,original_language,content_scope,target_language)
);

-- Attempt identity/provenance never changes; completion is a separate row.
CREATE TABLE translation_attempts (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    request_id text NOT NULL UNIQUE CHECK (request_id ~ '^[A-Za-z0-9_-]{1,128}$'),
    translation_id bigint NOT NULL REFERENCES translations(id),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    UNIQUE (translation_id,id)
);

-- A current pointer can only name an attempt belonging to this exact key.
ALTER TABLE translations ADD CONSTRAINT translation_current_attempt
    FOREIGN KEY (id,current_attempt_id) REFERENCES translation_attempts(translation_id,id);

CREATE TABLE translation_results (
    attempt_id bigint PRIMARY KEY REFERENCES translation_attempts(id),
    outcome text NOT NULL CHECK (outcome IN ('ready','failed','unavailable','stale','canceled')),
    reason text NOT NULL CHECK (reason IN (
        'translation_completed','provider_failure','invalid_output','permission_denied',
        'snapshot_changed','budget_denied','canceled','uncertain_execution'
    )),
    translation_kind text CHECK (translation_kind IN ('machine','human')),
    title text,
    summary text,
    provider text CHECK (provider ~ '^[A-Za-z0-9_.-]{1,128}$'),
    model text CHECK (model ~ '^[A-Za-z0-9_.-]{1,128}$'),
    prompt_version text CHECK (prompt_version ~ '^[A-Za-z0-9_.-]{1,128}$'),
    completed_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    CHECK (
        (outcome='ready' AND reason='translation_completed'
            AND translation_kind IS NOT NULL AND title IS NOT NULL AND summary IS NOT NULL
            AND length(btrim(title)) BETWEEN 1 AND 500 AND length(summary)<=1000)
        OR (outcome<>'ready' AND title IS NULL AND summary IS NULL AND translation_kind IS NULL)
    ),
    CHECK (
        (outcome='ready' AND reason='translation_completed')
        OR (outcome='failed' AND reason IN ('provider_failure','invalid_output','budget_denied','uncertain_execution'))
        OR (outcome='unavailable' AND reason='permission_denied')
        OR (outcome='stale' AND reason='snapshot_changed')
        OR (outcome='canceled' AND reason='canceled')
    ),
    CHECK (
        (provider IS NULL AND model IS NULL AND prompt_version IS NULL)
        OR (provider IS NOT NULL AND model IS NOT NULL AND prompt_version IS NOT NULL)
    ),
    CHECK (outcome<>'ready' OR translation_kind<>'machine' OR provider IS NOT NULL),
    CHECK (outcome<>'ready' OR translation_kind<>'human' OR provider IS NULL)
);

CREATE FUNCTION protect_translation_identity() RETURNS trigger AS $$
BEGIN
    IF TG_OP <> 'UPDATE' THEN
        RAISE EXCEPTION 'translation identity cannot be removed' USING ERRCODE='55000';
    END IF;
    IF ROW(NEW.id,NEW.article_id,NEW.content_version,NEW.content_hash,NEW.original_language,
        NEW.content_scope,NEW.target_language,NEW.created_at) IS DISTINCT FROM
       ROW(OLD.id,OLD.article_id,OLD.content_version,OLD.content_hash,OLD.original_language,
        OLD.content_scope,OLD.target_language,OLD.created_at) THEN
        RAISE EXCEPTION 'translation identity is immutable' USING ERRCODE='55000';
    END IF;
    IF OLD.current_attempt_id IS NOT NULL AND
        (NEW.current_attempt_id IS NULL OR NEW.current_attempt_id<OLD.current_attempt_id) THEN
        RAISE EXCEPTION 'translation attempt cannot move backwards' USING ERRCODE='55000';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER translations_identity BEFORE UPDATE OR DELETE ON translations
    FOR EACH ROW EXECUTE FUNCTION protect_translation_identity();
CREATE TRIGGER translations_no_truncate BEFORE TRUNCATE ON translations
    FOR EACH STATEMENT EXECUTE FUNCTION protect_translation_identity();

CREATE FUNCTION reject_translation_history_mutation() RETURNS trigger AS $$
BEGIN
    RAISE EXCEPTION 'translation history is append-only' USING ERRCODE='55000';
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER translation_attempts_immutable BEFORE UPDATE OR DELETE ON translation_attempts
    FOR EACH ROW EXECUTE FUNCTION reject_translation_history_mutation();
CREATE TRIGGER translation_attempts_no_truncate BEFORE TRUNCATE ON translation_attempts
    FOR EACH STATEMENT EXECUTE FUNCTION reject_translation_history_mutation();
CREATE TRIGGER translation_results_immutable BEFORE UPDATE OR DELETE ON translation_results
    FOR EACH ROW EXECUTE FUNCTION reject_translation_history_mutation();
CREATE TRIGGER translation_results_no_truncate BEFORE TRUNCATE ON translation_results
    FOR EACH STATEMENT EXECUTE FUNCTION reject_translation_history_mutation();

-- Internal projection, NOT a public/permission-filtered reading view. A missing
-- attempt is unavailable, an actual uncompleted current attempt is pending.
-- Consumers must still check publication, exact snapshot and fresh permissions.
CREATE VIEW translation_current AS
SELECT t.*, a.request_id,
    CASE WHEN a.id IS NULL THEN 'unavailable'
         WHEN r.attempt_id IS NULL THEN 'pending'
         WHEN r.outcome IN ('stale','canceled') THEN 'unavailable'
         ELSE r.outcome END AS status,
    r.reason,r.translation_kind,r.title,r.summary,r.provider,r.model,r.prompt_version,r.completed_at
FROM translations t
LEFT JOIN translation_attempts a ON a.translation_id=t.id AND a.id=t.current_attempt_id
LEFT JOIN translation_results r ON r.attempt_id=a.id;
