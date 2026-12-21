ALTER TABLE user_affiliates
    ADD COLUMN IF NOT EXISTS first_rebate_triggered_at TIMESTAMPTZ NULL,
    ADD COLUMN IF NOT EXISTS first_rebate_redeem_amount DECIMAL(20,8) NULL,
    ADD COLUMN IF NOT EXISTS first_rebate_card_id BIGINT NULL REFERENCES user_model_token_cards(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS rate_discount_multiplier DECIMAL(6,4) NULL,
    ADD COLUMN IF NOT EXISTS rate_discount_expires_at TIMESTAMPTZ NULL;

CREATE INDEX IF NOT EXISTS idx_user_affiliates_rate_discount_active
    ON user_affiliates (user_id, rate_discount_expires_at)
    WHERE rate_discount_expires_at IS NOT NULL;

COMMENT ON COLUMN user_affiliates.first_rebate_triggered_at IS '被邀请人首次余额兑换触发双向奖励的时间（非空则不可再次注入/触发）';
COMMENT ON COLUMN user_affiliates.first_rebate_redeem_amount IS '触发首兑返利的兑换金额';
COMMENT ON COLUMN user_affiliates.first_rebate_card_id IS '首兑返利发放给邀请方的 GPT 通用奖励卡 ID';
COMMENT ON COLUMN user_affiliates.rate_discount_multiplier IS '被邀请人限时使用倍率折扣系数（如 0.90 表示 9 折）';
COMMENT ON COLUMN user_affiliates.rate_discount_expires_at IS '被邀请人限时使用倍率折扣到期时间';
