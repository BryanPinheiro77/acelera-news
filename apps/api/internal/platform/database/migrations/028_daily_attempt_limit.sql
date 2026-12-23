-- The daily provider attempt limit rises from 512 to 2,000 (ADR 0056).
ALTER TABLE provider_budget_days DROP CONSTRAINT provider_budget_days_used_check;
ALTER TABLE provider_budget_days ADD CONSTRAINT provider_budget_days_used_check
    CHECK (used BETWEEN 0 AND 2000);
