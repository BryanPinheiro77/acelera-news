-- The daily provider attempt limit rises from 2,000 to 4,000 (ADR 0061).
ALTER TABLE provider_budget_days DROP CONSTRAINT provider_budget_days_used_check;
ALTER TABLE provider_budget_days ADD CONSTRAINT provider_budget_days_used_check
    CHECK (used BETWEEN 0 AND 4000);
