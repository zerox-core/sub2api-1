-- Leave historical billing status and gross cost unknown.
ALTER TABLE usage_logs
    ADD COLUMN IF NOT EXISTS effective_billing_model VARCHAR(128),
    ADD COLUMN IF NOT EXISTS gross_actual_cost NUMERIC(20,8),
    ADD COLUMN IF NOT EXISTS reward_covered_cost NUMERIC(20,8) NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS reward_units_used BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS billing_status VARCHAR(32);
