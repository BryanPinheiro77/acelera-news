-- Discovery metadata belongs to an exact source-content snapshot. Stale rows
-- remain harmless: public queries only join the current version and hash.
CREATE TABLE article_discovery (
    article_id bigint PRIMARY KEY REFERENCES articles(id) ON DELETE CASCADE,
    content_version integer NOT NULL CHECK (content_version > 0),
    content_hash bytea NOT NULL CHECK (octet_length(content_hash) = 32),
    content_type text NOT NULL CHECK (content_type IN ('unknown','news','paper','security-advisory')),
    topics text[] NOT NULL DEFAULT '{}',
    CHECK (cardinality(topics) <= 6),
    CHECK (array_ndims(topics) IS NULL OR (array_ndims(topics) = 1 AND array_lower(topics,1) = 1)),
    CHECK (array_position(topics,NULL) IS NULL),
    CHECK (topics <@ ARRAY['ai','security','development','science','open-source','web']::text[]),
    CHECK (content_type <> 'security-advisory' OR 'security' = ANY(topics))
);
CREATE INDEX article_discovery_type ON article_discovery(content_type, article_id DESC);
CREATE INDEX article_discovery_topics ON article_discovery USING gin(topics);
