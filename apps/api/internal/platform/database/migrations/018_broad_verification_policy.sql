-- ADR 0036: new captures record extraction-v2 claim kinds and the broad
-- technology policy. Earlier values stay valid for immutable history.
ALTER TABLE verification_attempts DROP CONSTRAINT verification_attempts_extraction_contract_check;
ALTER TABLE verification_attempts ADD CONSTRAINT verification_attempts_extraction_contract_check
    CHECK (extraction_contract IN ('extraction-v1','extraction-v2'));
ALTER TABLE verification_attempts DROP CONSTRAINT verification_attempts_policy_version_check;
ALTER TABLE verification_attempts ADD CONSTRAINT verification_attempts_policy_version_check
    CHECK (policy_version IN ('offline-primary-evidence-v1','broad-tech-evidence-v1'));
