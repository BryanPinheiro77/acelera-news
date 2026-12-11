-- Translation shares the existing count/dollar ledger; no counters are reset.
ALTER TABLE provider_attempts DROP CONSTRAINT provider_attempts_operation_check;
ALTER TABLE provider_attempts ADD CONSTRAINT provider_attempts_operation_check
    CHECK (operation IN ('search', 'fetch', 'extract', 'assess', 'translate'));
