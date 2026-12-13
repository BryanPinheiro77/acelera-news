-- Mutable claim state is separate from the immutable translation intent.
CREATE TABLE translation_job_leases (
    translation_id bigint PRIMARY KEY REFERENCES translation_jobs(translation_id),
    owner_token text NOT NULL CHECK (owner_token ~ '^[A-Z2-7]{26,128}$'),
    expires_at timestamptz NOT NULL
);
