-- 245_add_reward_card_display_and_code.sql shipped on the rewards branch.
-- 246 is already checksummed elsewhere. Reconcile both paths without changing history.
ALTER TABLE user_model_token_cards
    ADD COLUMN IF NOT EXISTS display_label VARCHAR(80) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS card_code VARCHAR(32);

UPDATE user_model_token_cards SET display_label = '' WHERE display_label IS NULL;

ALTER TABLE user_model_token_cards
    ALTER COLUMN display_label SET DEFAULT '',
    ALTER COLUMN display_label SET NOT NULL;

DO $reconcile$
BEGIN
    -- Only narrow the nullable 246 variant if every existing label fits.
    IF EXISTS (
        SELECT 1 FROM pg_attribute
        WHERE attrelid = 'user_model_token_cards'::regclass
          AND attname = 'display_label' AND NOT attisdropped
          AND format_type(atttypid, atttypmod) = 'character varying(120)'
    ) AND NOT EXISTS (
        SELECT 1 FROM user_model_token_cards WHERE char_length(display_label) > 80
    ) THEN
        ALTER TABLE user_model_token_cards ALTER COLUMN display_label TYPE VARCHAR(80);
    END IF;

    -- 246 used the same name but also indexed empty strings. Leave 245's index intact.
    IF EXISTS (
        SELECT 1 FROM pg_index
        WHERE indrelid = 'user_model_token_cards'::regclass
          AND indexrelid = to_regclass('idx_model_token_cards_card_code')
          AND pg_get_expr(indpred, indrelid) IN ('(card_code IS NOT NULL)', 'card_code IS NOT NULL')
    ) THEN
        DROP INDEX idx_model_token_cards_card_code;
    END IF;
END
$reconcile$;

CREATE UNIQUE INDEX IF NOT EXISTS idx_model_token_cards_card_code
    ON user_model_token_cards (card_code) WHERE card_code IS NOT NULL AND card_code <> '';

-- Never replace a previously issued code. Unlike LPAD(..., 6, ...), keep all
-- digits for ids above 999999. The migration runner rolls back on collision.
DO $backfill$
BEGIN
    UPDATE user_model_token_cards
    SET card_code = 'RC-' || TO_CHAR(created_at AT TIME ZONE 'UTC', 'YYMM') || '-'
        || LPAD(id::text, GREATEST(6, length(id::text)), '0')
    WHERE card_code IS NULL OR card_code = '';
EXCEPTION WHEN unique_violation THEN
    RAISE EXCEPTION 'Reward card code backfill conflicts with an existing code; resolve the collision before retrying migration 247'
        USING ERRCODE = '23505';
END
$backfill$;
