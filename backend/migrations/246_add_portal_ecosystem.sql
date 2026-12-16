-- 246_add_portal_ecosystem.sql
-- Full Sub2API Portal Ecosystem:
-- 1. Dual-bucket wallet & immutable ledger + weekly reset tracking
-- 2. Market listings, bid limit orders, trades, OHLCV candles & price alerts
-- 3. Friends, DM messages & passwordless P2P card transfers (24h auto-return)
-- 4. Community posts, comments & reactions
-- 5. Self-pool nodes & T+7 frozen revenue shares

-- ==================== 1. Dual-Bucket Wallet & Card Metadata ====================
ALTER TABLE users ADD COLUMN IF NOT EXISTS bonus_balance NUMERIC(20,8) NOT NULL DEFAULT 0;
ALTER TABLE users ADD COLUMN IF NOT EXISTS frozen_order_balance NUMERIC(20,8) NOT NULL DEFAULT 0;
ALTER TABLE users ADD COLUMN IF NOT EXISTS frozen_share_balance NUMERIC(20,8) NOT NULL DEFAULT 0;
ALTER TABLE users ADD COLUMN IF NOT EXISTS settled_share_balance NUMERIC(20,8) NOT NULL DEFAULT 0;

ALTER TABLE user_model_token_cards ADD COLUMN IF NOT EXISTS display_label VARCHAR(120);
ALTER TABLE user_model_token_cards ADD COLUMN IF NOT EXISTS card_code VARCHAR(32);
ALTER TABLE user_model_token_cards ADD COLUMN IF NOT EXISTS sku_code VARCHAR(64);
CREATE UNIQUE INDEX IF NOT EXISTS idx_model_token_cards_card_code
    ON user_model_token_cards (card_code) WHERE card_code IS NOT NULL;

ALTER TABLE usage_logs ADD COLUMN IF NOT EXISTS weekly_reset_refunded_cost NUMERIC(20,8) NOT NULL DEFAULT 0;

CREATE TABLE IF NOT EXISTS user_wallet_ledgers (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL,
    idempotency_key VARCHAR(128),
    biz_type VARCHAR(40) NOT NULL,
    title VARCHAR(160) NOT NULL,
    detail TEXT NOT NULL DEFAULT '',
    delta_paid NUMERIC(20,8) NOT NULL DEFAULT 0,
    delta_bonus NUMERIC(20,8) NOT NULL DEFAULT 0,
    delta_frozen NUMERIC(20,8) NOT NULL DEFAULT 0,
    paid_after NUMERIC(20,8) NOT NULL DEFAULT 0,
    bonus_after NUMERIC(20,8) NOT NULL DEFAULT 0,
    frozen_after NUMERIC(20,8) NOT NULL DEFAULT 0,
    ref_id BIGINT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_wallet_ledgers_idempotency
    ON user_wallet_ledgers (user_id, idempotency_key) WHERE idempotency_key IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_wallet_ledgers_user_created
    ON user_wallet_ledgers (user_id, created_at DESC, id DESC);

-- ==================== 2. Market, Orderbook, Trades, Candles & Alerts ====================
CREATE TABLE IF NOT EXISTS market_listings (
    id BIGSERIAL PRIMARY KEY,
    card_id BIGINT NOT NULL REFERENCES user_model_token_cards(id),
    seller_id BIGINT NOT NULL,
    sku_code VARCHAR(64) NOT NULL,
    price_cents BIGINT NOT NULL CHECK (price_cents > 0),
    status VARCHAR(24) NOT NULL DEFAULT 'active',
    buyer_id BIGINT,
    version BIGINT NOT NULL DEFAULT 1,
    matched_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_market_listings_active_card
    ON market_listings (card_id) WHERE status = 'active';
CREATE INDEX IF NOT EXISTS idx_market_listings_sku_active_price
    ON market_listings (sku_code, price_cents ASC, created_at ASC) WHERE status = 'active';
CREATE INDEX IF NOT EXISTS idx_market_listings_seller_status
    ON market_listings (seller_id, status, updated_at DESC);

CREATE TABLE IF NOT EXISTS market_buy_orders (
    id BIGSERIAL PRIMARY KEY,
    buyer_id BIGINT NOT NULL,
    sku_code VARCHAR(64) NOT NULL,
    price_cents BIGINT NOT NULL CHECK (price_cents > 0),
    qty INT NOT NULL CHECK (qty > 0),
    filled_qty INT NOT NULL DEFAULT 0 CHECK (filled_qty >= 0 AND filled_qty <= qty),
    frozen_cents BIGINT NOT NULL CHECK (frozen_cents >= 0),
    status VARCHAR(24) NOT NULL DEFAULT 'open',
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_market_buy_orders_sku_open_price
    ON market_buy_orders (sku_code, price_cents DESC, created_at ASC) WHERE status = 'open';
CREATE INDEX IF NOT EXISTS idx_market_buy_orders_buyer_status
    ON market_buy_orders (buyer_id, status, created_at DESC);

CREATE TABLE IF NOT EXISTS market_trades (
    id BIGSERIAL PRIMARY KEY,
    sku_code VARCHAR(64) NOT NULL,
    listing_id BIGINT REFERENCES market_listings(id),
    buy_order_id BIGINT REFERENCES market_buy_orders(id),
    card_id BIGINT NOT NULL REFERENCES user_model_token_cards(id),
    buyer_id BIGINT NOT NULL,
    seller_id BIGINT NOT NULL,
    price_cents BIGINT NOT NULL CHECK (price_cents > 0),
    qty INT NOT NULL DEFAULT 1 CHECK (qty > 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_market_trades_sku_time
    ON market_trades (sku_code, created_at DESC, id DESC);

CREATE TABLE IF NOT EXISTS market_candles (
    sku_code VARCHAR(64) NOT NULL,
    period VARCHAR(8) NOT NULL,
    bucket_time TIMESTAMPTZ NOT NULL,
    open_cents BIGINT NOT NULL,
    high_cents BIGINT NOT NULL,
    low_cents BIGINT NOT NULL,
    close_cents BIGINT NOT NULL,
    volume BIGINT NOT NULL DEFAULT 0,
    PRIMARY KEY (sku_code, period, bucket_time)
);

CREATE TABLE IF NOT EXISTS market_price_alerts (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL,
    sku_code VARCHAR(64) NOT NULL,
    target_price_cents BIGINT NOT NULL CHECK (target_price_cents > 0),
    direction VARCHAR(16) NOT NULL CHECK (direction IN ('above', 'below')),
    notify_in_app BOOLEAN NOT NULL DEFAULT TRUE,
    notify_email BOOLEAN NOT NULL DEFAULT TRUE,
    triggered_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_market_price_alerts_active
    ON market_price_alerts (sku_code, direction, target_price_cents) WHERE triggered_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_market_price_alerts_user
    ON market_price_alerts (user_id, created_at DESC);

-- ==================== 3. Friends, DM & P2P Passwordless Transfers ====================
CREATE TABLE IF NOT EXISTS user_friendships (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL,
    friend_id BIGINT NOT NULL,
    status VARCHAR(24) NOT NULL DEFAULT 'pending',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (user_id, friend_id),
    CHECK (user_id <> friend_id)
);

CREATE INDEX IF NOT EXISTS idx_user_friendships_friend_status
    ON user_friendships (friend_id, status);

CREATE TABLE IF NOT EXISTS card_transfers (
    id BIGSERIAL PRIMARY KEY,
    from_user_id BIGINT NOT NULL,
    to_user_id BIGINT NOT NULL,
    note VARCHAR(280) NOT NULL DEFAULT '',
    status VARCHAR(24) NOT NULL DEFAULT 'pending',
    expires_at TIMESTAMPTZ NOT NULL,
    resolved_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (from_user_id <> to_user_id)
);

CREATE INDEX IF NOT EXISTS idx_card_transfers_pending_expiry
    ON card_transfers (expires_at ASC) WHERE status = 'pending';
CREATE INDEX IF NOT EXISTS idx_card_transfers_participants
    ON card_transfers (from_user_id, to_user_id, created_at DESC);

CREATE TABLE IF NOT EXISTS card_transfer_items (
    transfer_id BIGINT NOT NULL REFERENCES card_transfers(id) ON DELETE CASCADE,
    card_id BIGINT NOT NULL REFERENCES user_model_token_cards(id),
    PRIMARY KEY (transfer_id, card_id)
);

CREATE TABLE IF NOT EXISTS user_dm_messages (
    id BIGSERIAL PRIMARY KEY,
    from_user_id BIGINT NOT NULL,
    to_user_id BIGINT NOT NULL,
    msg_type VARCHAR(24) NOT NULL DEFAULT 'text',
    body TEXT NOT NULL DEFAULT '',
    ref_id BIGINT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_user_dm_messages_pair
    ON user_dm_messages (LEAST(from_user_id, to_user_id), GREATEST(from_user_id, to_user_id), id DESC);

-- ==================== 4. Community Feed ====================
CREATE TABLE IF NOT EXISTS community_posts (
    id BIGSERIAL PRIMARY KEY,
    author_id BIGINT NOT NULL,
    category VARCHAR(32) NOT NULL DEFAULT 'discussion',
    title VARCHAR(200) NOT NULL,
    content TEXT NOT NULL,
    images_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    listing_id BIGINT,
    likes_count INT NOT NULL DEFAULT 0,
    comments_count INT NOT NULL DEFAULT 0,
    bookmarks_count INT NOT NULL DEFAULT 0,
    views_count INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_community_posts_category_created
    ON community_posts (category, created_at DESC, id DESC);

CREATE TABLE IF NOT EXISTS community_post_comments (
    id BIGSERIAL PRIMARY KEY,
    post_id BIGINT NOT NULL REFERENCES community_posts(id) ON DELETE CASCADE,
    author_id BIGINT NOT NULL,
    content TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_community_post_comments_post
    ON community_post_comments (post_id, id ASC);

CREATE TABLE IF NOT EXISTS community_post_reactions (
    post_id BIGINT NOT NULL REFERENCES community_posts(id) ON DELETE CASCADE,
    user_id BIGINT NOT NULL,
    kind VARCHAR(16) NOT NULL CHECK (kind IN ('like', 'bookmark')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (post_id, user_id, kind)
);

-- ==================== 5. Self-Pool Nodes & T+7 Revenue Shares ====================
CREATE TABLE IF NOT EXISTS user_pool_nodes (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL,
    provider VARCHAR(64) NOT NULL,
    credential_mask VARCHAR(64) NOT NULL,
    encrypted_secret TEXT NOT NULL DEFAULT '',
    online BOOLEAN NOT NULL DEFAULT TRUE,
    latency_ms INT NOT NULL DEFAULT 0,
    share_rate_bps INT NOT NULL DEFAULT 2000 CHECK (share_rate_bps >= 0 AND share_rate_bps <= 5000),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_user_pool_nodes_user
    ON user_pool_nodes (user_id, id ASC);

CREATE TABLE IF NOT EXISTS user_pool_revenue_shares (
    id BIGSERIAL PRIMARY KEY,
    owner_id BIGINT NOT NULL,
    caller_id BIGINT NOT NULL,
    node_id BIGINT NOT NULL REFERENCES user_pool_nodes(id),
    usage_log_id BIGINT,
    paid_cents BIGINT NOT NULL CHECK (paid_cents > 0),
    share_cents BIGINT NOT NULL CHECK (share_cents >= 0),
    refunded_cents BIGINT NOT NULL DEFAULT 0 CHECK (refunded_cents >= 0 AND refunded_cents <= share_cents),
    status VARCHAR(24) NOT NULL DEFAULT 'frozen',
    settles_at TIMESTAMPTZ NOT NULL,
    settled_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (owner_id <> caller_id)
);

CREATE INDEX IF NOT EXISTS idx_pool_shares_settle_due
    ON user_pool_revenue_shares (settles_at ASC) WHERE status = 'frozen';
CREATE INDEX IF NOT EXISTS idx_pool_shares_owner_created
    ON user_pool_revenue_shares (owner_id, created_at DESC);
