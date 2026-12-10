ALTER TABLE provider_attempts DROP CONSTRAINT provider_attempts_state_check;
ALTER TABLE provider_attempts ADD CONSTRAINT provider_attempts_state_check
    CHECK (state IN ('reserved','dispatched','succeeded','failed','unknown','canceled','abandoned_unknown'));
ALTER TABLE provider_attempts
    ADD COLUMN owner_token text NOT NULL DEFAULT '',
    ADD COLUMN recover_after timestamptz NOT NULL DEFAULT (clock_timestamp() + interval '5 minutes'),
    ADD COLUMN late_usage jsonb;
-- Existing attempts cannot be adopted by a restarted worker. Recovery alone
-- retires their uncertainty; operation IDs remain permanently single-use.
