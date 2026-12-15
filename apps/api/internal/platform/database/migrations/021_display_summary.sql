-- ADR 0042: partial publication. A verification result may carry the summary
-- reduced to fully supported sentences; Go computes it, never the model.
ALTER TABLE verification_results ADD COLUMN verified_summary text
    CHECK (verified_summary IS NULL OR (policy_outcome='withheld' AND reason='insufficient_evidence'));

-- display_summary is the only summary text readers and translation see. It is
-- fixed by the first publication of a content version and cleared when the
-- content changes, so a stored translation always matches it.
ALTER TABLE articles ADD COLUMN display_summary text;
UPDATE articles SET display_summary=summary WHERE publication_status IN ('published','withdrawn');
ALTER TABLE articles ADD CONSTRAINT articles_display_summary_published
    CHECK (publication_status <> 'published' OR display_summary IS NOT NULL);

CREATE OR REPLACE FUNCTION invalidate_changed_article() RETURNS trigger AS $$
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
        NEW.display_summary := NULL;
    ELSIF NEW.display_summary IS DISTINCT FROM OLD.display_summary AND OLD.display_summary IS NOT NULL THEN
        RAISE EXCEPTION 'display_summary is fixed for a content version';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
