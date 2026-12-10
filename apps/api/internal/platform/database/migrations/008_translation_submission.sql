-- Repository completion replays compare submitted intent before any stale or
-- permission transformation. Legacy schema-only results have no replay proof.
ALTER TABLE translation_results ADD COLUMN submission_hash bytea
    CHECK (submission_hash IS NULL OR octet_length(submission_hash)=32);
