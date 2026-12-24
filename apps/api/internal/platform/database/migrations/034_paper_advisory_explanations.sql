-- AI explanations of papers and security advisories (ADR 0064) share the
-- article body tables. kind tells the reader which text it is; sections give
-- each explanation paragraph its part (1 what, 2 details, 3 impact,
-- 4 closing), whose headings the reader localizes. News bodies have none.
ALTER TABLE article_bodies
    ADD COLUMN kind text NOT NULL DEFAULT 'news' CHECK (kind IN ('news', 'paper', 'advisory')),
    ADD COLUMN sections smallint[],
    ADD CONSTRAINT article_bodies_sections CHECK (
        (kind = 'news' AND sections IS NULL) OR
        (kind <> 'news' AND sections IS NOT NULL AND cardinality(sections) = cardinality(paragraphs)
            AND sections <@ ARRAY[1, 2, 3, 4]::smallint[] AND array_position(sections, NULL) IS NULL));
