-- One row per Monday cutoff: paid ranking attempts and the ranked selection,
-- kept so a failed edition does not pay for the same ranking again (ADR 0053).
CREATE TABLE newsletter_rankings (
    cutoff timestamptz PRIMARY KEY,
    attempts integer NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    selection jsonb,
    updated_at timestamptz NOT NULL DEFAULT now()
);
