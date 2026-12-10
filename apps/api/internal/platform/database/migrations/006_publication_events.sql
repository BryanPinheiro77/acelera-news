-- Capture order is monotonic per article because Begin holds the article lock.
-- Existing verification history remains immutable; this additive identity is
-- assigned by PostgreSQL without rewriting earlier migration files.
ALTER TABLE verification_attempts ADD COLUMN capture_order bigint GENERATED ALWAYS AS IDENTITY UNIQUE;

ALTER TABLE articles
    ADD COLUMN last_verification_attempt_id text REFERENCES verification_results(attempt_id),
    ADD COLUMN publication_barrier_order bigint NOT NULL DEFAULT 0 CHECK (publication_barrier_order>=0),
    ADD COLUMN publication_action_key text;

-- Do not guess an ordering for outcomes captured before this additive identity.
-- A fresh check is required before applying any pre-migration result.
UPDATE articles SET publication_barrier_order=COALESCE(
    (SELECT max(capture_order) FROM verification_attempts WHERE article_id=articles.id),0);

CREATE TABLE publication_events (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    action_key text UNIQUE CHECK (length(action_key) BETWEEN 1 AND 160),
    article_id bigint NOT NULL REFERENCES articles(id),
    verification_attempt_id text REFERENCES verification_results(attempt_id),
    kind text NOT NULL CHECK (kind IN ('content_changed','assessment_applied','withdrawn','state_changed','ignored_stale','ignored_superseded')),
    reason text NOT NULL CHECK (length(reason) BETWEEN 1 AND 128),
    from_version integer NOT NULL CHECK (from_version>0),
    to_version integer NOT NULL CHECK (to_version>0),
    from_hash bytea NOT NULL CHECK (octet_length(from_hash)=32),
    to_hash bytea NOT NULL CHECK (octet_length(to_hash)=32),
    from_status text NOT NULL CHECK (from_status IN ('withheld','published','withdrawn')),
    to_status text NOT NULL CHECK (to_status IN ('withheld','published','withdrawn')),
    from_evidence text NOT NULL CHECK (from_evidence IN ('not_checked','passed','failed','inconclusive')),
    to_evidence text NOT NULL CHECK (to_evidence IN ('not_checked','passed','failed','inconclusive')),
    occurred_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX publication_events_article ON publication_events(article_id,id);
CREATE TRIGGER publication_events_immutable BEFORE UPDATE OR DELETE ON publication_events
    FOR EACH ROW EXECUTE FUNCTION reject_verification_history_mutation();
CREATE TRIGGER publication_events_no_truncate BEFORE TRUNCATE ON publication_events
    FOR EACH STATEMENT EXECUTE FUNCTION reject_verification_history_mutation();

CREATE FUNCTION invalidate_changed_article() RETURNS trigger AS $$
BEGIN
    IF ROW(NEW.content_version,NEW.content_hash,NEW.title,NEW.summary,NEW.source_id,
        NEW.source_entry_id,NEW.original_url,NEW.author,NEW.original_language,NEW.published_at,NEW.source_updated_at)
        IS DISTINCT FROM ROW(OLD.content_version,OLD.content_hash,OLD.title,OLD.summary,OLD.source_id,
        OLD.source_entry_id,OLD.original_url,OLD.author,OLD.original_language,OLD.published_at,OLD.source_updated_at) THEN
        NEW.content_version := GREATEST(NEW.content_version,OLD.content_version+1);
        NEW.evidence_status := 'not_checked';
        NEW.publication_status := 'withheld';
        NEW.withheld_reason := 'evidence_policy_pending';
        NEW.last_verification_attempt_id := NULL;
        NEW.publication_action_key := NULL;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
CREATE TRIGGER invalidate_changed_article BEFORE UPDATE ON articles
    FOR EACH ROW EXECUTE FUNCTION invalidate_changed_article();

CREATE FUNCTION audit_article_transition() RETURNS trigger AS $$
DECLARE event_kind text; event_reason text; event_attempt text; event_key text;
BEGIN
    IF NEW.content_version IS DISTINCT FROM OLD.content_version OR NEW.content_hash IS DISTINCT FROM OLD.content_hash THEN
        event_kind := 'content_changed';
        event_reason := 'content_changed';
        event_attempt := OLD.last_verification_attempt_id;
    ELSIF ROW(NEW.publication_status,NEW.evidence_status,NEW.withheld_reason,
        NEW.last_verification_attempt_id,NEW.publication_action_key,NEW.publication_barrier_order)
        IS DISTINCT FROM ROW(OLD.publication_status,OLD.evidence_status,OLD.withheld_reason,
        OLD.last_verification_attempt_id,OLD.publication_action_key,OLD.publication_barrier_order) THEN
        event_attempt := NEW.last_verification_attempt_id;
        event_reason := CASE WHEN NEW.withheld_reason='' THEN
            CASE WHEN NEW.publication_action_key LIKE 'apply:%' THEN 'offline_policy_satisfied' ELSE 'state_changed' END
            ELSE NEW.withheld_reason END;
        IF NEW.publication_action_key IS DISTINCT FROM OLD.publication_action_key THEN
            event_key := NEW.publication_action_key;
        END IF;
        IF event_key LIKE 'withdraw:%' THEN event_kind := 'withdrawn';
        ELSIF event_key LIKE 'apply:%' THEN event_kind := 'assessment_applied';
        ELSE event_kind := 'state_changed'; END IF;
    ELSE RETURN NEW;
    END IF;
    INSERT INTO publication_events(action_key,article_id,verification_attempt_id,kind,reason,
        from_version,to_version,from_hash,to_hash,from_status,to_status,from_evidence,to_evidence)
    VALUES(event_key,NEW.id,event_attempt,event_kind,event_reason,
        OLD.content_version,NEW.content_version,OLD.content_hash,NEW.content_hash,
        OLD.publication_status,NEW.publication_status,OLD.evidence_status,NEW.evidence_status);
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
CREATE TRIGGER audit_article_transition AFTER UPDATE ON articles
    FOR EACH ROW EXECUTE FUNCTION audit_article_transition();
