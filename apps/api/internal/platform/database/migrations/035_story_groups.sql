-- Near-duplicate stories from different sources (issue #212, ADR 0067). A row
-- hides article_id from feed lists while its primary story is published; the
-- primary's card lists the grouped sources. Rows are only added, never
-- rewritten, so a story never moves between groups once readers saw it.
CREATE TABLE story_duplicates (
    article_id bigint PRIMARY KEY REFERENCES articles (id) ON DELETE CASCADE,
    primary_id bigint NOT NULL REFERENCES articles (id) ON DELETE CASCADE,
    similarity real NOT NULL CHECK (similarity > 0 AND similarity <= 1),
    grouped_at timestamptz NOT NULL DEFAULT now(),
    CHECK (article_id <> primary_id)
);

CREATE INDEX story_duplicates_primary ON story_duplicates (primary_id);
