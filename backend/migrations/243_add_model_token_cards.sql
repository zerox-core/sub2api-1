-- One normal token is ten units. Holds count against the same balance as usage.
CREATE TABLE IF NOT EXISTS user_model_token_cards (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL,
    title VARCHAR(160),
    theme VARCHAR(32) DEFAULT 'obsidian-gold',
    source VARCHAR(32) DEFAULT 'admin_grant',
    grant_operation_id VARCHAR(128),
    model_patterns JSONB NOT NULL,
    platforms JSONB DEFAULT '[]'::jsonb,
    total_units BIGINT NOT NULL CHECK (total_units > 0),
    used_units BIGINT NOT NULL DEFAULT 0 CHECK (used_units >= 0),
    reserved_units BIGINT NOT NULL DEFAULT 0 CHECK (reserved_units >= 0),
    priority INT NOT NULL DEFAULT 0,
    status VARCHAR(32) NOT NULL DEFAULT 'active',
    weight_policy_version INT NOT NULL DEFAULT 1,
    starts_at TIMESTAMPTZ,
    expires_at TIMESTAMPTZ,
    claimed_at TIMESTAMPTZ,
    revoked_at TIMESTAMPTZ,
    created_by BIGINT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (used_units + reserved_units <= total_units)
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_model_token_cards_grant_operation
    ON user_model_token_cards (grant_operation_id) WHERE grant_operation_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_model_token_cards_user_status_priority
    ON user_model_token_cards (user_id, status, priority DESC, expires_at ASC);

-- A request spanning several cards holds one reservation per card.
CREATE TABLE IF NOT EXISTS user_model_token_card_reservations (
    id BIGSERIAL PRIMARY KEY,
    reservation_id VARCHAR(64) UNIQUE NOT NULL,
    card_id BIGINT NOT NULL REFERENCES user_model_token_cards(id),
    user_id BIGINT NOT NULL,
    api_key_id BIGINT NOT NULL,
    request_id VARCHAR(128) NOT NULL,
    estimated_model VARCHAR(128) NOT NULL,
    reserved_units BIGINT NOT NULL CHECK (reserved_units > 0),
    settled_units BIGINT NOT NULL DEFAULT 0,
    status VARCHAR(24) NOT NULL DEFAULT 'reserved',
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    settled_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_model_token_card_reservations_expiry
    ON user_model_token_card_reservations (status, expires_at);

CREATE TABLE IF NOT EXISTS user_model_token_card_ledgers (
    id BIGSERIAL PRIMARY KEY,
    card_id BIGINT NOT NULL REFERENCES user_model_token_cards(id),
    user_id BIGINT NOT NULL,
    api_key_id BIGINT NOT NULL,
    request_id VARCHAR(128) NOT NULL,
    reservation_id VARCHAR(64),
    usage_log_id BIGINT,
    requested_model VARCHAR(128),
    effective_billing_model VARCHAR(128),
    units_deducted BIGINT NOT NULL CHECK (units_deducted >= 0),
    token_breakdown JSONB NOT NULL DEFAULT '{}'::jsonb,
    covered_cost NUMERIC(20,8) NOT NULL DEFAULT 0,
    remaining_after BIGINT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (request_id, api_key_id, card_id)
);
