ALTER TABLE provider_budget_gate ADD COLUMN halted boolean NOT NULL DEFAULT false;
ALTER TABLE provider_budget_runs ADD COLUMN usd_nanos bigint NOT NULL DEFAULT 0 CHECK (usd_nanos>=0);
ALTER TABLE provider_budget_days ADD COLUMN usd_nanos bigint NOT NULL DEFAULT 0 CHECK (usd_nanos>=0);
CREATE TABLE provider_budget_months (
    month date PRIMARY KEY,
    usd_nanos bigint NOT NULL DEFAULT 0 CHECK (usd_nanos>=0)
);
CREATE TABLE provider_budget_experiment (
    id smallint PRIMARY KEY CHECK (id=1),
    usd_nanos bigint NOT NULL DEFAULT 0 CHECK (usd_nanos>=0)
);
INSERT INTO provider_budget_experiment(id) VALUES(1);
ALTER TABLE provider_attempts
    ADD COLUMN month date REFERENCES provider_budget_months(month),
    ADD COLUMN price_version text,
    ADD COLUMN model text,
    ADD COLUMN input_bound bigint,
    ADD COLUMN output_bound bigint,
    ADD COLUMN input_rate bigint,
    ADD COLUMN output_rate bigint,
    ADD COLUMN fixed_rate bigint,
    ADD COLUMN reserved_nanos bigint NOT NULL DEFAULT 0 CHECK (reserved_nanos>=0),
    ADD COLUMN charged_nanos bigint NOT NULL DEFAULT 0 CHECK (charged_nanos>=0),
    ADD COLUMN price_expires_at timestamptz,
    ADD COLUMN overrun boolean NOT NULL DEFAULT false;
-- Do not silently treat legacy possible paid activity as a zero-dollar history.
UPDATE provider_budget_gate SET halted=true WHERE EXISTS (
    SELECT 1 FROM provider_attempts WHERE state NOT IN ('reserved','canceled')
);
