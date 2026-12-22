-- broad-tech-evidence-v2 accepts one independent trusted outlet where v1
-- required two (ADR 0055). Earlier values stay valid for immutable history.
ALTER TABLE verification_attempts DROP CONSTRAINT verification_attempts_policy_version_check;
ALTER TABLE verification_attempts ADD CONSTRAINT verification_attempts_policy_version_check
    CHECK (policy_version IN ('offline-primary-evidence-v1','broad-tech-evidence-v1','broad-tech-evidence-v2'));
