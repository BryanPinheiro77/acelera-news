-- extraction-v5 adds the technology flag; a story that is not mainly about
-- technology is withheld as out_of_scope before any evidence is retrieved.
-- Earlier values stay valid for immutable history.
ALTER TABLE verification_attempts DROP CONSTRAINT verification_attempts_extraction_contract_check;
ALTER TABLE verification_attempts ADD CONSTRAINT verification_attempts_extraction_contract_check
    CHECK (extraction_contract IN ('extraction-v1','extraction-v2','extraction-v3','extraction-v4','extraction-v5'));
ALTER TABLE verification_results DROP CONSTRAINT verification_results_reason_check;
ALTER TABLE verification_results ADD CONSTRAINT verification_results_reason_check CHECK (reason IN (
    'offline_policy_satisfied','insufficient_evidence','contradictory_evidence',
    'invalid_assessment','snapshot_mismatch','incomplete_claims',
    'invalid_claim_reference','invalid_evidence_reference',
    'provider_failure','invalid_extraction_output','invalid_assessment_output',
    'budget_exhausted','canceled','retrieval_failure','out_of_scope'));
ALTER TABLE verification_results DROP CONSTRAINT verification_results_check1;
ALTER TABLE verification_results ADD CONSTRAINT verification_results_check1 CHECK (
    (policy_outcome='eligible' AND reason='offline_policy_satisfied')
    OR (policy_outcome='withheld' AND reason IN (
        'insufficient_evidence','contradictory_evidence','invalid_assessment',
        'snapshot_mismatch','incomplete_claims','invalid_claim_reference','invalid_evidence_reference',
        'out_of_scope'))
    OR (policy_outcome='failed' AND reason IN (
        'provider_failure','invalid_extraction_output','invalid_assessment_output',
        'budget_exhausted','canceled','retrieval_failure')));
