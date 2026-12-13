CREATE TABLE paper_metadata (
    article_id bigint PRIMARY KEY REFERENCES articles(id) ON DELETE CASCADE,
    arxiv_id text NOT NULL UNIQUE CHECK(length(arxiv_id) BETWEEN 1 AND 64),
    arxiv_version integer NOT NULL CHECK(arxiv_version BETWEEN 1 AND 100000),
    content_version integer NOT NULL CHECK(content_version>0),
    content_hash bytea NOT NULL CHECK(octet_length(content_hash)=32),
    metadata jsonb NOT NULL CHECK(jsonb_typeof(metadata)='object' AND octet_length(metadata::text)<=262144),
    CHECK(metadata ?& ARRAY['abstract','id','version','feed_generated_at'] AND jsonb_typeof(metadata->'abstract')='string' AND length(metadata->>'abstract') BETWEEN 1 AND 32000),
    CHECK(jsonb_typeof(metadata->'id')='string' AND jsonb_typeof(metadata->'version')='number' AND jsonb_typeof(metadata->'feed_generated_at')='string'),
    CHECK(metadata->>'id'=arxiv_id),
    CHECK((metadata->>'version')::integer=arxiv_version)
);
