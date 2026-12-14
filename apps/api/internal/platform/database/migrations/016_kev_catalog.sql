-- KEV is a catalog: distinct CVEs legitimately share its original source URL.
-- Preserve URL uniqueness for every other source and source-entry identity for all.
ALTER TABLE articles DROP CONSTRAINT articles_source_id_original_url_key;
CREATE UNIQUE INDEX articles_non_kev_original_url_key ON articles(source_id,original_url)
    WHERE source_id <> 'cisa-kev';
ALTER TABLE articles ADD CONSTRAINT kev_article_identity CHECK (
    source_id <> 'cisa-kev' OR (
        source_entry_id ~ '^CVE-[0-9]{4}-[0-9]{4,19}$' AND
        original_url = 'https://www.cisa.gov/known-exploited-vulnerabilities-catalog'
    )
);

CREATE TABLE kev_catalog_state (
    source_id text PRIMARY KEY REFERENCES sources(id) CHECK(source_id='cisa-kev'),
    catalog_version text NOT NULL CHECK(length(catalog_version) BETWEEN 1 AND 128),
    released_at timestamptz NOT NULL,
    snapshot_hash bytea NOT NULL CHECK(octet_length(snapshot_hash)=32),
    etag text NOT NULL DEFAULT '' CHECK(octet_length(etag)<=512),
    last_modified text NOT NULL DEFAULT '' CHECK(octet_length(last_modified)<=128),
    checked_at timestamptz NOT NULL
);

CREATE TABLE kev_advisories (
    article_id bigint PRIMARY KEY REFERENCES articles(id),
    cve_id text NOT NULL UNIQUE CHECK(cve_id ~ '^CVE-[0-9]{4}-[0-9]{4,19}$'),
    content_version integer NOT NULL CHECK(content_version>0),
    content_hash bytea NOT NULL CHECK(octet_length(content_hash)=32),
    listed boolean NOT NULL,
    last_catalog_version text NOT NULL CHECK(length(last_catalog_version) BETWEEN 1 AND 128),
    last_catalog_released_at timestamptz NOT NULL,
    metadata jsonb NOT NULL CHECK(jsonb_typeof(metadata)='object' AND octet_length(metadata::text)<=100000),
    CHECK(metadata ? 'cveID' AND jsonb_typeof(metadata->'cveID')='string' AND metadata->>'cveID'=cve_id)
);
