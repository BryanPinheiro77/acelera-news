-- Near-duplicate stories from different sources (issue #212, ADR 0067). A row
-- hides article_id from feed lists while its primary story is published; the
-- primary's card lists the grouped sources. Rows are only added, never
-- rewritten, so a story never moves between groups once readers saw it.
--
-- Each row records the content version and hash both stories had when they
-- were compared. A link counts only while both still match: a story whose
-- content changed returns to the feed on its own instead of staying grouped
-- by text it no longer has.
CREATE TABLE story_duplicates (
    article_id bigint PRIMARY KEY REFERENCES articles (id) ON DELETE CASCADE,
    primary_id bigint NOT NULL REFERENCES articles (id) ON DELETE CASCADE,
    similarity real NOT NULL CHECK (similarity > 0 AND similarity <= 1),
    article_version integer NOT NULL CHECK (article_version > 0),
    article_hash bytea NOT NULL CHECK (octet_length(article_hash) = 32),
    primary_version integer NOT NULL CHECK (primary_version > 0),
    primary_hash bytea NOT NULL CHECK (octet_length(primary_hash) = 32),
    grouped_at timestamptz NOT NULL DEFAULT now(),
    CHECK (article_id <> primary_id)
);

CREATE INDEX story_duplicates_primary ON story_duplicates (primary_id);

-- story_duplicates_current holds the links whose two stories still have the
-- compared content. Readers use it; only the grouping stage reads the table.
CREATE VIEW story_duplicates_current AS
SELECT g.article_id, g.primary_id
FROM story_duplicates g
JOIN articles d ON d.id = g.article_id AND d.content_version = g.article_version AND d.content_hash = g.article_hash
JOIN articles p ON p.id = g.primary_id AND p.content_version = g.primary_version AND p.content_hash = g.primary_hash;
