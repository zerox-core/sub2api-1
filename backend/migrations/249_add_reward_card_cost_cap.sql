-- Add an optional monetary cap to reward cards while preserving unlimited
-- historical cards (NULL max_covered_cost means no cost limit), plus an
-- internal per-card unit_multiplier (default 1.0000).
ALTER TABLE user_model_token_cards
    ADD COLUMN IF NOT EXISTS max_covered_cost NUMERIC(20,8),
    ADD COLUMN IF NOT EXISTS used_covered_cost NUMERIC(20,8) NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS reserved_covered_cost NUMERIC(20,8) NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS unit_multiplier NUMERIC(10,4) NOT NULL DEFAULT 1.0000;

UPDATE user_model_token_cards c
SET used_covered_cost = COALESCE(l.used_covered_cost, 0)
FROM (
    SELECT card_id, SUM(COALESCE(covered_cost, 0))::NUMERIC(20,8) AS used_covered_cost
    FROM user_model_token_card_ledgers
    GROUP BY card_id
) l
WHERE c.id = l.card_id
  AND c.used_covered_cost = 0;

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'user_model_token_cards_max_covered_cost_positive' AND conrelid = 'user_model_token_cards'::regclass) THEN
        ALTER TABLE user_model_token_cards
            ADD CONSTRAINT user_model_token_cards_max_covered_cost_positive
            CHECK (max_covered_cost IS NULL OR max_covered_cost > 0);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'user_model_token_cards_used_covered_cost_nonnegative' AND conrelid = 'user_model_token_cards'::regclass) THEN
        ALTER TABLE user_model_token_cards
            ADD CONSTRAINT user_model_token_cards_used_covered_cost_nonnegative
            CHECK (used_covered_cost >= 0);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'user_model_token_cards_reserved_covered_cost_nonnegative' AND conrelid = 'user_model_token_cards'::regclass) THEN
        ALTER TABLE user_model_token_cards
            ADD CONSTRAINT user_model_token_cards_reserved_covered_cost_nonnegative
            CHECK (reserved_covered_cost >= 0);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'user_model_token_cards_covered_cost_within_cap' AND conrelid = 'user_model_token_cards'::regclass) THEN
        ALTER TABLE user_model_token_cards
            ADD CONSTRAINT user_model_token_cards_covered_cost_within_cap
            CHECK (max_covered_cost IS NULL OR used_covered_cost + reserved_covered_cost <= max_covered_cost);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'user_model_token_cards_unit_multiplier_positive' AND conrelid = 'user_model_token_cards'::regclass) THEN
        ALTER TABLE user_model_token_cards
            ADD CONSTRAINT user_model_token_cards_unit_multiplier_positive
            CHECK (unit_multiplier > 0);
    END IF;
END $$;

ALTER TABLE user_model_token_card_reservations
    ADD COLUMN IF NOT EXISTS reserved_covered_cost NUMERIC(20,8) NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS settled_covered_cost NUMERIC(20,8) NOT NULL DEFAULT 0;

ALTER TABLE user_model_token_card_ledgers
    ADD COLUMN IF NOT EXISTS remaining_cost_after NUMERIC(20,8);

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'user_model_token_card_reservations_cost_nonnegative' AND conrelid = 'user_model_token_card_reservations'::regclass) THEN
        ALTER TABLE user_model_token_card_reservations
            ADD CONSTRAINT user_model_token_card_reservations_cost_nonnegative
            CHECK (reserved_covered_cost >= 0 AND settled_covered_cost >= 0);
    END IF;
END $$;
