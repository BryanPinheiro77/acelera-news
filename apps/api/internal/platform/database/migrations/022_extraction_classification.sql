-- extraction-v4 adds the model's story classification (type and topics).
-- Earlier contract values stay valid for immutable history.
ALTER TABLE verification_attempts DROP CONSTRAINT verification_attempts_extraction_contract_check;
ALTER TABLE verification_attempts ADD CONSTRAINT verification_attempts_extraction_contract_check
    CHECK (extraction_contract IN ('extraction-v1','extraction-v2','extraction-v3','extraction-v4'));
