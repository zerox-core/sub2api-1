package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
)

type portalEcosystemRepository struct {
	db *sql.DB
}

func NewPortalEcosystemRepository(db *sql.DB) service.PortalEcosystemRepository {
	return &portalEcosystemRepository{db: db}
}

func centsToDollars(c int64) float64 {
	return float64(c) / 100.0
}

func dollarsToCents(d float64) int64 {
	return int64(math.Round(d * 100.0))
}

func appendWalletLedgerTx(
	ctx context.Context,
	tx *sql.Tx,
	userID int64,
	bizType, title, detail string,
	deltaPaid, deltaBonus, deltaFrozen float64,
	refID *int64,
) error {
	var paid, bonus, frozen float64
	if err := tx.QueryRowContext(ctx, `
		SELECT COALESCE(balance, 0), COALESCE(bonus_balance, 0), COALESCE(frozen_share_balance, 0) + COALESCE(frozen_order_balance, 0)
		FROM users WHERE id = $1`, userID).Scan(&paid, &bonus, &frozen); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `
		INSERT INTO user_wallet_ledgers
			(user_id, biz_type, title, detail, delta_paid, delta_bonus, delta_frozen, paid_after, bonus_after, frozen_after, ref_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`,
		userID, bizType, title, detail, deltaPaid, deltaBonus, deltaFrozen, paid, bonus, frozen, refID)
	return err
}

// ==================== Wallet & Weekly Reset ====================

func (r *portalEcosystemRepository) GetWalletSummary(ctx context.Context, userID int64) (*service.WalletSummary, error) {
	var out service.WalletSummary
	out.UserID = userID
	out.WeeklyCapCents = service.WeeklyResetCapCents

	err := r.db.QueryRowContext(ctx, `
		SELECT COALESCE(balance, 0), COALESCE(bonus_balance, 0),
		       COALESCE(frozen_order_balance, 0), COALESCE(frozen_share_balance, 0),
		       COALESCE(settled_share_balance, 0)
		FROM users WHERE id = $1`, userID).Scan(
		&out.PaidBalance, &out.BonusBalance,
		&out.FrozenOrderBalance, &out.FrozenShareBalance,
		&out.SettledShareBalance,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, service.ErrPortalNotFound
	}
	if err != nil {
		return nil, err
	}

	if err := r.db.QueryRowContext(ctx, `
 SELECT COALESCE(SUM(FLOOR(100 * GREATEST(0, actual_cost - weekly_reset_refunded_cost))), 0)
 FROM usage_logs WHERE user_id = $1 AND billing_type = $2 AND created_at >= NOW() - INTERVAL '7 days'`, userID, service.BillingTypeBalance).Scan(&out.WeeklyEligibleCents); err != nil {
		return nil, err
	}
	out.WeeklyRebateCents = min(service.WeeklyResetCapCents, out.WeeklyEligibleCents)
	return &out, nil
}

func (r *portalEcosystemRepository) ListWalletLedgers(ctx context.Context, userID int64, limit, offset int) ([]service.WalletLedgerEntry, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, user_id, COALESCE(idempotency_key, ''), biz_type, title, detail,
		       delta_paid, delta_bonus, delta_frozen, paid_after, bonus_after, frozen_after, ref_id, created_at
		FROM user_wallet_ledgers
		WHERE user_id = $1
		ORDER BY id DESC LIMIT $2 OFFSET $3`, userID, limit, offset)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]service.WalletLedgerEntry, 0)
	for rows.Next() {
		var e service.WalletLedgerEntry
		if err := rows.Scan(&e.ID, &e.UserID, &e.IdempotencyKey, &e.BizType, &e.Title, &e.Detail,
			&e.DeltaPaid, &e.DeltaBonus, &e.DeltaFrozen, &e.PaidAfter, &e.BonusAfter, &e.FrozenAfter,
			&e.RefID, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (r *portalEcosystemRepository) RedeemWeeklyResetCard(ctx context.Context, userID, cardID, capCents int64) (int64, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	// Lock & atomically claim the sealed reset card
	var status string
	err = tx.QueryRowContext(ctx, `
		SELECT status FROM user_model_token_cards
		WHERE id = $1 AND user_id = $2 AND sku_code = 'weekly_reset' AND (expires_at IS NULL OR expires_at > NOW()) AND reserved_units = 0 FOR UPDATE`, cardID, userID).Scan(&status)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, service.ErrPortalNotFound
	}
	if err != nil {
		return 0, err
	}
	if status != "sealed" {
		return 0, service.ErrPortalConflict
	}

	// Lock eligible 7d usage rows in deterministic order
	rows, err := tx.QueryContext(ctx, `
		SELECT id, FLOOR(100 * (actual_cost - weekly_reset_refunded_cost))::bigint
		FROM usage_logs
		WHERE user_id = $1 AND billing_type = $2 AND created_at >= NOW() - INTERVAL '7 days'
		  AND actual_cost > COALESCE(weekly_reset_refunded_cost, 0)
		ORDER BY id ASC FOR UPDATE`, userID, service.BillingTypeBalance)
	if err != nil {
		return 0, err
	}
	usages := make([]service.WeeklyUsageRow, 0)
	for rows.Next() {
		var id int64
		var paid int64
		if err := rows.Scan(&id, &paid); err != nil {
			_ = rows.Close()
			return 0, err
		}
		usages = append(usages, service.WeeklyUsageRow{
			UsageLogID: id,
			PaidCents:  paid,
		})
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}

	allocs, totalCents := service.PlanWeeklyResetAllocation(usages, capCents)
	if totalCents <= 0 {
		return 0, service.ErrPortalInvalidInput
	}

	for _, a := range allocs {
		if _, err := tx.ExecContext(ctx, `
			UPDATE usage_logs
			SET weekly_reset_refunded_cost = COALESCE(weekly_reset_refunded_cost, 0) + $1
			WHERE id = $2`, centsToDollars(a.RefundCents), a.UsageLogID); err != nil {
			return 0, err
		}
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE user_model_token_cards SET status = 'spent', updated_at = NOW()
		WHERE id = $1`, cardID); err != nil {
		return 0, err
	}

	rebateDollars := centsToDollars(totalCents)
	if _, err := tx.ExecContext(ctx, `
		UPDATE users SET bonus_balance = COALESCE(bonus_balance, 0) + $1 WHERE id = $2`,
		rebateDollars, userID); err != nil {
		return 0, err
	}

	if err := appendWalletLedgerTx(ctx, tx, userID, "weekly_reset", "周消费重置返还",
		fmt.Sprintf("核销重置卡 #%d 返还至赠送余额", cardID), 0, rebateDollars, 0, &cardID); err != nil {
		return 0, err
	}

	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return totalCents, nil
}

// ==================== Card Priority & Vault ====================

func (r *portalEcosystemRepository) ReorderActiveCards(ctx context.Context, userID int64, orderedCardIDs []int64) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	total := len(orderedCardIDs)
	for i, cardID := range orderedCardIDs {
		priority := (total - i) * 10
		result, err := tx.ExecContext(ctx, `
			UPDATE user_model_token_cards
			SET priority = $1, updated_at = NOW()
			WHERE id = $2 AND user_id = $3 AND status = 'active'`,
			priority, cardID, userID)
		if err != nil {
			return err
		}
		if n, err := result.RowsAffected(); err != nil {
			return err
		} else if n != 1 {
			return service.ErrPortalConflict
		}
	}
	return tx.Commit()
}

func (r *portalEcosystemRepository) UnpackSealedCard(ctx context.Context, userID, cardID int64) error {
	res, err := r.db.ExecContext(ctx, `
		UPDATE user_model_token_cards
		SET status = 'active', claimed_at = COALESCE(claimed_at, NOW()),
		    starts_at = COALESCE(starts_at, NOW()), updated_at = NOW()
		WHERE id = $1 AND user_id = $2 AND status = 'sealed' AND (expires_at IS NULL OR expires_at > NOW()) AND reserved_units = 0 AND sku_code IS DISTINCT FROM 'weekly_reset'`, cardID, userID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return service.ErrPortalConflict
	}
	return nil
}

// ==================== Market: Orderbook, Listings, Concurrency-Safe Cancel & Buy ====================

func (r *portalEcosystemRepository) GetReferencePricing(ctx context.Context, skuCode string) (service.ReferencePricing, error) {
	var floorCents, bestBidCents int64
	if err := r.db.QueryRowContext(ctx, `
		SELECT COALESCE(MIN(price_cents), 0) FROM market_listings
		WHERE sku_code = $1 AND status = 'active'`, skuCode).Scan(&floorCents); err != nil {
		return service.ReferencePricing{}, err
	}
	if err := r.db.QueryRowContext(ctx, `
		SELECT COALESCE(MAX(price_cents), 0) FROM market_buy_orders
		WHERE sku_code = $1 AND status = 'open' AND qty > filled_qty`, skuCode).Scan(&bestBidCents); err != nil {
		return service.ReferencePricing{}, err
	}

	rows, err := r.db.QueryContext(ctx, `
		SELECT id, sku_code, card_id, buyer_id, seller_id, price_cents, qty, created_at
		FROM market_trades
		WHERE sku_code = $1 AND created_at >= NOW() - INTERVAL '24 hours'
		ORDER BY created_at ASC`, skuCode)
	if err != nil {
		return service.ReferencePricing{}, err
	}
	defer func() { _ = rows.Close() }()
	trades := make([]service.MarketTrade, 0)
	for rows.Next() {
		var tr service.MarketTrade
		if err := rows.Scan(&tr.ID, &tr.SKUCode, &tr.CardID, &tr.BuyerID, &tr.SellerID, &tr.PriceCents, &tr.Qty, &tr.CreatedAt); err != nil {
			return service.ReferencePricing{}, err
		}
		trades = append(trades, tr)
	}
	if err := rows.Err(); err != nil {
		return service.ReferencePricing{}, err
	}
	return service.ComputeReferencePricing(skuCode, floorCents, bestBidCents, trades), nil
}

func (r *portalEcosystemRepository) GetOrderbook(ctx context.Context, skuCode string) (*service.OrderbookSnapshot, error) {
	pricing, err := r.GetReferencePricing(ctx, skuCode)
	if err != nil {
		return nil, err
	}

	asks := make([]service.MarketListing, 0)
	askRows, err := r.db.QueryContext(ctx, `
		SELECT l.id, l.card_id, l.seller_id, COALESCE(u.username, u.email, ''), l.sku_code,
		       l.price_cents, l.status, l.version, l.created_at, l.updated_at,
		       COALESCE(c.title, ''), COALESCE(c.display_label, ''), COALESCE(c.card_code, ''),
		       COALESCE(c.theme, 'obsidian-gold'), COALESCE(c.total_units, 0), COALESCE(c.used_units, 0),
			   c.max_covered_cost, COALESCE(c.used_covered_cost, 0),
		       c.expires_at
		FROM market_listings l
		LEFT JOIN users u ON u.id = l.seller_id
		LEFT JOIN user_model_token_cards c ON c.id = l.card_id
		WHERE l.sku_code = $1 AND l.status = 'active'
		ORDER BY l.price_cents ASC, l.created_at ASC
		LIMIT 40`, skuCode)
	if err != nil {
		return nil, err
	}
	for askRows.Next() {
		var a service.MarketListing
		if err := askRows.Scan(&a.ID, &a.CardID, &a.SellerID, &a.SellerName, &a.SKUCode,
			&a.PriceCents, &a.Status, &a.Version, &a.CreatedAt, &a.UpdatedAt,
			&a.Title, &a.DisplayLabel, &a.CardCode, &a.Theme, &a.TotalUnits, &a.UsedUnits,
			&a.MaxCoveredCost, &a.UsedCoveredCost, &a.ExpiresAt); err != nil {
			_ = askRows.Close()
			return nil, err
		}
		asks = append(asks, a)
	}
	_ = askRows.Close()
	if err := askRows.Err(); err != nil {
		return nil, err
	}

	bids := make([]service.MarketBuyOrder, 0)
	bidRows, err := r.db.QueryContext(ctx, `
		SELECT b.id, b.buyer_id, COALESCE(u.username, u.email, ''), b.sku_code,
		       b.price_cents, b.qty, b.filled_qty, b.frozen_cents, b.status, b.version, b.created_at, b.updated_at
		FROM market_buy_orders b
		LEFT JOIN users u ON u.id = b.buyer_id
		WHERE b.sku_code = $1 AND b.status = 'open' AND b.qty > b.filled_qty
		ORDER BY b.price_cents DESC, b.created_at ASC
		LIMIT 20`, skuCode)
	if err != nil {
		return nil, err
	}
	for bidRows.Next() {
		var b service.MarketBuyOrder
		if err := bidRows.Scan(&b.ID, &b.BuyerID, &b.BuyerName, &b.SKUCode,
			&b.PriceCents, &b.Qty, &b.FilledQty, &b.FrozenCents, &b.Status, &b.Version, &b.CreatedAt, &b.UpdatedAt); err != nil {
			_ = bidRows.Close()
			return nil, err
		}
		bids = append(bids, b)
	}
	_ = bidRows.Close()
	if err := bidRows.Err(); err != nil {
		return nil, err
	}

	trades := make([]service.MarketTrade, 0)
	tradeRows, err := r.db.QueryContext(ctx, `
		SELECT id, sku_code, listing_id, buy_order_id, card_id, buyer_id, seller_id, price_cents, qty, created_at
		FROM market_trades
		WHERE sku_code = $1
		ORDER BY id DESC LIMIT 30`, skuCode)
	if err != nil {
		return nil, err
	}
	for tradeRows.Next() {
		var tr service.MarketTrade
		if err := tradeRows.Scan(&tr.ID, &tr.SKUCode, &tr.ListingID, &tr.BuyOrderID, &tr.CardID,
			&tr.BuyerID, &tr.SellerID, &tr.PriceCents, &tr.Qty, &tr.CreatedAt); err != nil {
			_ = tradeRows.Close()
			return nil, err
		}
		trades = append(trades, tr)
	}
	_ = tradeRows.Close()
	if err := tradeRows.Err(); err != nil {
		return nil, err
	}

	return &service.OrderbookSnapshot{
		SKUCode: skuCode,
		Pricing: pricing,
		Asks:    asks,
		Bids:    bids,
		Trades:  trades,
	}, nil
}

func (r *portalEcosystemRepository) ListMarketSKUs(ctx context.Context, userID int64) ([]service.MarketSKU, error) {
	// Only listed cards and the caller's own available inventory supply card metadata.
	rows, err := r.db.QueryContext(ctx, `
		WITH visible AS (
			SELECT sku_code, id, title, display_label, theme, total_units, max_covered_cost, used_covered_cost, status
			FROM user_model_token_cards
			WHERE sku_code <> '' AND (status = 'listed' OR
				(user_id = $1 AND status = 'sealed' AND reserved_units = 0
				 AND (expires_at IS NULL OR expires_at > NOW())))
		), codes AS (
			SELECT sku_code FROM visible
			UNION SELECT sku_code FROM market_buy_orders WHERE status = 'open'
			UNION SELECT sku_code FROM market_trades
		)
		SELECT c.sku_code, COALESCE(NULLIF(m.title, ''), c.sku_code),
		       COALESCE(m.display_label, ''), COALESCE(NULLIF(m.theme, ''), 'obsidian-gold'), COALESCE(m.total_units, 0),
		       m.max_covered_cost, COALESCE(m.used_covered_cost, 0),
		       ARRAY(SELECT id FROM visible WHERE sku_code = c.sku_code AND status = 'sealed' ORDER BY id)
		FROM codes c LEFT JOIN LATERAL (
			SELECT * FROM visible WHERE sku_code = c.sku_code ORDER BY status, id LIMIT 1
		) m ON true ORDER BY c.sku_code`, userID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]service.MarketSKU, 0)
	for rows.Next() {
		var sku service.MarketSKU
		if err := rows.Scan(&sku.Code, &sku.Title, &sku.DisplayLabel, &sku.Theme, &sku.TotalUnits, &sku.MaxCoveredCost, &sku.UsedCoveredCost, pq.Array(&sku.SealedCardIDs)); err != nil {
			return nil, err
		}
		out = append(out, sku)
	}
	return out, rows.Err()
}

func (r *portalEcosystemRepository) ListMyListings(ctx context.Context, sellerID int64) ([]service.MarketListing, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, card_id, seller_id, sku_code, price_cents, status, buyer_id, version, matched_at, created_at, updated_at
		FROM market_listings
		WHERE seller_id = $1 AND status = 'active'
		ORDER BY created_at DESC`, sellerID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]service.MarketListing, 0)
	for rows.Next() {
		var l service.MarketListing
		if err := rows.Scan(&l.ID, &l.CardID, &l.SellerID, &l.SKUCode, &l.PriceCents,
			&l.Status, &l.BuyerID, &l.Version, &l.MatchedAt, &l.CreatedAt, &l.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (r *portalEcosystemRepository) BatchListCards(ctx context.Context, sellerID int64, items []service.ListingInput) ([]service.MarketListing, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	// Sort by card_id ASC for deterministic lock order
	sorted := append([]service.ListingInput(nil), items...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].CardID < sorted[j].CardID })

	created := make([]service.MarketListing, 0, len(sorted))
	for _, it := range sorted {
		res, err := tx.ExecContext(ctx, `
			UPDATE user_model_token_cards
			SET status = 'listed', updated_at = NOW()
			WHERE id = $2 AND user_id = $3 AND status = 'sealed' AND (expires_at IS NULL OR expires_at > NOW()) AND reserved_units = 0 AND sku_code = $1`,
			it.SKUCode, it.CardID, sellerID)
		if err != nil {
			return nil, err
		}
		n, _ := res.RowsAffected()
		if n == 0 {
			return nil, service.ErrPortalInsufficientCard
		}

		var l service.MarketListing
		if err := tx.QueryRowContext(ctx, `
			INSERT INTO market_listings (card_id, seller_id, sku_code, price_cents, status)
			VALUES ($1, $2, $3, $4, 'active')
			RETURNING id, card_id, seller_id, sku_code, price_cents, status, version, created_at, updated_at`,
			it.CardID, sellerID, it.SKUCode, it.PriceCents).Scan(
			&l.ID, &l.CardID, &l.SellerID, &l.SKUCode, &l.PriceCents,
			&l.Status, &l.Version, &l.CreatedAt, &l.UpdatedAt); err != nil {
			return nil, err
		}
		created = append(created, l)
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return created, nil
}

func (r *portalEcosystemRepository) BatchRepriceListings(ctx context.Context, sellerID int64, updates []service.RepriceInput) (int, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	sorted := append([]service.RepriceInput(nil), updates...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].ListingID < sorted[j].ListingID })

	updated := 0
	for _, u := range sorted {
		res, err := tx.ExecContext(ctx, `
			UPDATE market_listings
			SET price_cents = $1, version = version + 1, updated_at = NOW()
			WHERE id = $2 AND seller_id = $3 AND status = 'active'`,
			u.PriceCents, u.ListingID, sellerID)
		if err != nil {
			return 0, err
		}
		if n, _ := res.RowsAffected(); n > 0 {
			updated++
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return updated, nil
}

// BatchCancelListings executes partial-success atomic cancellation in ascending listing_id order.
// Any listing matched by a buyer milliseconds earlier is reported as already_matched instead of failing the batch.
func (r *portalEcosystemRepository) BatchCancelListings(ctx context.Context, sellerID int64, listingIDs []int64) (*service.BatchCancelResult, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	sorted := append([]int64(nil), listingIDs...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })

	res := &service.BatchCancelResult{Items: make([]service.BatchCancelItem, 0, len(sorted))}
	for _, lid := range sorted {
		var cardID, priceCents int64
		var status string
		err := tx.QueryRowContext(ctx, `
			SELECT card_id, price_cents, status FROM market_listings
			WHERE id = $1 AND seller_id = $2 FOR UPDATE`, lid, sellerID).Scan(&cardID, &priceCents, &status)
		if errors.Is(err, sql.ErrNoRows) {
			res.Items = append(res.Items, service.BatchCancelItem{ListingID: lid, Status: "not_found"})
			continue
		}
		if err != nil {
			return nil, err
		}
		if status != "active" {
			itemStatus := status
			if status == "matched" {
				itemStatus = "already_matched"
				res.MatchedCount++
			}
			res.Items = append(res.Items, service.BatchCancelItem{
				ListingID:  lid,
				CardID:     cardID,
				Status:     itemStatus,
				PriceCents: priceCents,
			})
			continue
		}

		if _, err := tx.ExecContext(ctx, `
			UPDATE market_listings
			SET status = 'cancelled', version = version + 1, updated_at = NOW()
			WHERE id = $1 AND status = 'active'`, lid); err != nil {
			return nil, err
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE user_model_token_cards
			SET status = 'sealed', updated_at = NOW()
			WHERE id = $1 AND user_id = $2 AND status = 'listed'`, cardID, sellerID); err != nil {
			return nil, err
		}
		res.CancelledCount++
		res.Items = append(res.Items, service.BatchCancelItem{
			ListingID:  lid,
			CardID:     cardID,
			Status:     "cancelled",
			PriceCents: priceCents,
		})
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return res, nil
}

func (r *portalEcosystemRepository) CancelAllMyListings(ctx context.Context, sellerID int64) (*service.BatchCancelResult, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id FROM market_listings WHERE seller_id = $1 AND status = 'active' ORDER BY id ASC`, sellerID)
	if err != nil {
		return nil, err
	}
	ids := make([]int64, 0)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			_ = rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return &service.BatchCancelResult{Items: []service.BatchCancelItem{}}, nil
	}
	return r.BatchCancelListings(ctx, sellerID, ids)
}

func upsertCandlesTx(ctx context.Context, tx *sql.Tx, skuCode string, priceCents int64, qty int64, ts time.Time) error {
	for _, p := range []string{"15m", "1h", "4h", "1d"} {
		span, _ := service.PeriodDuration(p)
		bucket := service.CandleBucketStart(ts, span)
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO market_candles (sku_code, period, bucket_time, open_cents, high_cents, low_cents, close_cents, volume)
			VALUES ($1, $2, $3, $4, $4, $4, $4, $5)
			ON CONFLICT (sku_code, period, bucket_time) DO UPDATE SET
				high_cents = GREATEST(market_candles.high_cents, EXCLUDED.high_cents),
				low_cents = LEAST(market_candles.low_cents, EXCLUDED.low_cents),
				close_cents = EXCLUDED.close_cents,
				volume = market_candles.volume + EXCLUDED.volume`,
			skuCode, p, bucket, priceCents, qty); err != nil {
			return err
		}
	}
	return nil
}

// SweepBuy atomically locks candidate listings (ordered by price ASC, id ASC with SKIP LOCKED fallback),
// verifies buyer paid balance, transfers card ownership, settles dual-bucket balances,
// records immutable ledgers, and upserts OHLCV candles across all 4 timeframes.
func (r *portalEcosystemRepository) SweepBuy(
	ctx context.Context,
	buyerID int64,
	skuCode string,
	qty int,
	maxPriceCents int64,
	specificListingID *int64,
) (*service.SweepResult, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	// Step 1: Select and lock candidate active listings (skipping own listings)
	var rows *sql.Rows
	if specificListingID != nil {
		rows, err = tx.QueryContext(ctx, `
			SELECT id, card_id, seller_id, price_cents
			FROM market_listings
			WHERE id = $1 AND sku_code = $2 AND status = 'active' AND seller_id <> $3 AND ($4::bigint <= 0 OR price_cents <= $4)
			FOR UPDATE`, *specificListingID, skuCode, buyerID, maxPriceCents)
	} else {
		rows, err = tx.QueryContext(ctx, `
			SELECT id, card_id, seller_id, price_cents
			FROM market_listings
			WHERE sku_code = $1 AND status = 'active' AND seller_id <> $2
			  AND ($3::bigint <= 0 OR price_cents <= $3)
			ORDER BY price_cents ASC, id ASC
			LIMIT $4
			FOR UPDATE`, skuCode, buyerID, maxPriceCents, qty)
	}
	if err != nil {
		return nil, err
	}

	type fillRow struct {
		listingID  int64
		cardID     int64
		sellerID   int64
		priceCents int64
	}
	fills := make([]fillRow, 0)
	var totalCents int64
	for rows.Next() {
		var f fillRow
		if err := rows.Scan(&f.listingID, &f.cardID, &f.sellerID, &f.priceCents); err != nil {
			_ = rows.Close()
			return nil, err
		}
		fills = append(fills, f)
		if f.priceCents > math.MaxInt64-totalCents {
			_ = rows.Close()
			return nil, service.ErrPortalInvalidInput
		}
		totalCents += f.priceCents
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if len(fills) < qty {
		return nil, service.ErrPortalConflict
	}

	// Step 2: Lock buyer paid balance and deduct atomically
	var buyerBalance float64
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(balance, 0) FROM users WHERE id = $1 FOR UPDATE`, buyerID).Scan(&buyerBalance); err != nil {
		return nil, err
	}
	totalDollars := centsToDollars(totalCents)
	if dollarsToCents(buyerBalance) < totalCents {
		return nil, service.ErrPortalInsufficientFund
	}
	if _, err := tx.ExecContext(ctx, `UPDATE users SET balance = balance - $1 WHERE id = $2`, totalDollars, buyerID); err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	trades := make([]service.MarketTrade, 0, len(fills))

	// Step 3: Atomically match each listing, transfer card, credit seller, record trade & candles
	for _, f := range fills {
		res, err := tx.ExecContext(ctx, `
			UPDATE market_listings
			SET status = 'matched', buyer_id = $1, version = version + 1, matched_at = $2, updated_at = $2
			WHERE id = $3 AND status = 'active'`, buyerID, now, f.listingID)
		if err != nil {
			return nil, err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return nil, service.ErrPortalConflict
		}

		res, err = tx.ExecContext(ctx, `
			UPDATE user_model_token_cards
			SET user_id = $1, status = 'sealed', updated_at = $2
			WHERE id = $3 AND user_id = $4 AND status = 'listed' AND (expires_at IS NULL OR expires_at > NOW())`, buyerID, now, f.cardID, f.sellerID)
		if err != nil {
			return nil, err
		}

		if n, err := res.RowsAffected(); err != nil {
			return nil, err
		} else if n != 1 {
			return nil, service.ErrPortalConflict
		}
		sellerDollars := centsToDollars(f.priceCents)
		if _, err := tx.ExecContext(ctx, `UPDATE users SET balance = balance + $1 WHERE id = $2`, sellerDollars, f.sellerID); err != nil {
			return nil, err
		}
		lid := f.listingID
		if err := appendWalletLedgerTx(ctx, tx, f.sellerID, "market_sell", "市场卖出入账",
			fmt.Sprintf("%s #%d", skuCode, f.cardID), sellerDollars, 0, 0, &lid); err != nil {
			return nil, err
		}

		var tradeID int64
		if err := tx.QueryRowContext(ctx, `
			INSERT INTO market_trades (sku_code, listing_id, card_id, buyer_id, seller_id, price_cents, qty, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, 1, $7)
			RETURNING id`, skuCode, f.listingID, f.cardID, buyerID, f.sellerID, f.priceCents, now).Scan(&tradeID); err != nil {
			return nil, err
		}
		if err := upsertCandlesTx(ctx, tx, skuCode, f.priceCents, 1, now); err != nil {
			return nil, err
		}

		trades = append(trades, service.MarketTrade{
			ID:         tradeID,
			SKUCode:    skuCode,
			ListingID:  &lid,
			CardID:     f.cardID,
			BuyerID:    buyerID,
			SellerID:   f.sellerID,
			PriceCents: f.priceCents,
			Qty:        1,
			CreatedAt:  now,
		})
	}

	if err := appendWalletLedgerTx(ctx, tx, buyerID, "market_buy", "市场买入",
		fmt.Sprintf("%s × %d", skuCode, len(fills)), -totalDollars, 0, 0, nil); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &service.SweepResult{
		SKUCode:    skuCode,
		FilledQty:  len(fills),
		TotalCents: totalCents,
		Trades:     trades,
	}, nil
}

func (r *portalEcosystemRepository) PlaceBuyOrder(ctx context.Context, buyerID int64, skuCode string, priceCents int64, qty int) (*service.MarketBuyOrder, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	freezeCents := priceCents * int64(qty)
	freezeDollars := centsToDollars(freezeCents)
	var balance float64
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(balance, 0) FROM users WHERE id = $1 FOR UPDATE`, buyerID).Scan(&balance); err != nil {
		return nil, err
	}
	if dollarsToCents(balance) < freezeCents {
		return nil, service.ErrPortalInsufficientFund
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE users
		SET balance = balance - $1, frozen_order_balance = COALESCE(frozen_order_balance, 0) + $1
		WHERE id = $2`, freezeDollars, buyerID); err != nil {
		return nil, err
	}

	var ord service.MarketBuyOrder
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO market_buy_orders (buyer_id, sku_code, price_cents, qty, filled_qty, frozen_cents, status)
		VALUES ($1, $2, $3, $4, 0, $5, 'open')
		RETURNING id, buyer_id, sku_code, price_cents, qty, filled_qty, frozen_cents, status, version, created_at, updated_at`,
		buyerID, skuCode, priceCents, qty, freezeCents).Scan(
		&ord.ID, &ord.BuyerID, &ord.SKUCode, &ord.PriceCents, &ord.Qty, &ord.FilledQty,
		&ord.FrozenCents, &ord.Status, &ord.Version, &ord.CreatedAt, &ord.UpdatedAt); err != nil {
		return nil, err
	}
	if err := appendWalletLedgerTx(ctx, tx, buyerID, "buy_order_freeze", "限价买单冻结",
		fmt.Sprintf("%s $%.2f × %d", skuCode, centsToDollars(priceCents), qty), -freezeDollars, 0, freezeDollars, &ord.ID); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &ord, nil
}

func (r *portalEcosystemRepository) CancelBuyOrder(ctx context.Context, buyerID, orderID int64) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var frozenCents int64
	err = tx.QueryRowContext(ctx, `
		UPDATE market_buy_orders
		SET status = 'cancelled', version = version + 1, updated_at = NOW()
		WHERE id = $1 AND buyer_id = $2 AND status = 'open'
		RETURNING frozen_cents`, orderID, buyerID).Scan(&frozenCents)
	if errors.Is(err, sql.ErrNoRows) {
		return service.ErrPortalConflict
	}
	if err != nil {
		return err
	}

	refundDollars := centsToDollars(frozenCents)
	if _, err := tx.ExecContext(ctx, `
		UPDATE users
		SET balance = balance + $1, frozen_order_balance = GREATEST(0, COALESCE(frozen_order_balance, 0) - $1)
		WHERE id = $2`, refundDollars, buyerID); err != nil {
		return err
	}
	if err := appendWalletLedgerTx(ctx, tx, buyerID, "buy_order_cancel", "撤单解冻",
		fmt.Sprintf("撤销限价买单 #%d", orderID), refundDollars, 0, -refundDollars, &orderID); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *portalEcosystemRepository) ListMyBuyOrders(ctx context.Context, buyerID int64) ([]service.MarketBuyOrder, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, buyer_id, sku_code, price_cents, qty, filled_qty, frozen_cents, status, version, created_at, updated_at
		FROM market_buy_orders
		WHERE buyer_id = $1 AND status = 'open'
		ORDER BY created_at DESC`, buyerID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]service.MarketBuyOrder, 0)
	for rows.Next() {
		var o service.MarketBuyOrder
		if err := rows.Scan(&o.ID, &o.BuyerID, &o.SKUCode, &o.PriceCents, &o.Qty, &o.FilledQty,
			&o.FrozenCents, &o.Status, &o.Version, &o.CreatedAt, &o.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

func (r *portalEcosystemRepository) GetCandles(ctx context.Context, skuCode, period string, limit int) ([]service.CandleBar, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT bucket_time, open_cents, high_cents, low_cents, close_cents, volume
		FROM market_candles
		WHERE sku_code = $1 AND period = $2
		ORDER BY bucket_time DESC LIMIT $3`, skuCode, period, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	bars := make([]service.CandleBar, 0, limit)
	for rows.Next() {
		var b service.CandleBar
		if err := rows.Scan(&b.Time, &b.OpenCents, &b.HighCents, &b.LowCents, &b.CloseCents, &b.Volume); err != nil {
			return nil, err
		}
		bars = append(bars, b)
	}
	// Reverse to chronological ascending order
	for i, j := 0, len(bars)-1; i < j; i, j = i+1, j-1 {
		bars[i], bars[j] = bars[j], bars[i]
	}
	return bars, rows.Err()
}

// ==================== Price Alerts & Notifications ====================

func (r *portalEcosystemRepository) CreatePriceAlert(ctx context.Context, alert *service.PriceAlert) (*service.PriceAlert, error) {
	var out service.PriceAlert
	err := r.db.QueryRowContext(ctx, `
		INSERT INTO market_price_alerts (user_id, sku_code, target_price_cents, direction, notify_in_app, notify_email)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, user_id, sku_code, target_price_cents, direction, notify_in_app, notify_email, triggered_at, created_at`,
		alert.UserID, alert.SKUCode, alert.TargetPriceCents, alert.Direction, alert.NotifyInApp, alert.NotifyEmail).Scan(
		&out.ID, &out.UserID, &out.SKUCode, &out.TargetPriceCents, &out.Direction,
		&out.NotifyInApp, &out.NotifyEmail, &out.TriggeredAt, &out.CreatedAt)
	return &out, err
}

func (r *portalEcosystemRepository) ListPriceAlerts(ctx context.Context, userID int64, skuCode string) ([]service.PriceAlert, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, user_id, sku_code, target_price_cents, direction, notify_in_app, notify_email, triggered_at, created_at
		FROM market_price_alerts
		WHERE user_id = $1 AND ($2::text = '' OR sku_code = $2)
		ORDER BY id DESC LIMIT 50`, userID, skuCode)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]service.PriceAlert, 0)
	for rows.Next() {
		var a service.PriceAlert
		if err := rows.Scan(&a.ID, &a.UserID, &a.SKUCode, &a.TargetPriceCents, &a.Direction,
			&a.NotifyInApp, &a.NotifyEmail, &a.TriggeredAt, &a.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (r *portalEcosystemRepository) DeletePriceAlert(ctx context.Context, userID, alertID int64) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM market_price_alerts WHERE id = $1 AND user_id = $2`, alertID, userID)
	return err
}

func (r *portalEcosystemRepository) ListActiveAlertsBySKU(ctx context.Context, skuCode string) ([]service.PriceAlert, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, user_id, sku_code, target_price_cents, direction, notify_in_app, notify_email, triggered_at, created_at
		FROM market_price_alerts
		WHERE sku_code = $1 AND triggered_at IS NULL`, skuCode)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]service.PriceAlert, 0)
	for rows.Next() {
		var a service.PriceAlert
		if err := rows.Scan(&a.ID, &a.UserID, &a.SKUCode, &a.TargetPriceCents, &a.Direction,
			&a.NotifyInApp, &a.NotifyEmail, &a.TriggeredAt, &a.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (r *portalEcosystemRepository) MarkAlertsTriggered(ctx context.Context, alertIDs []int64, ownerID *int64) ([]service.PriceAlert, error) {
	rows, err := r.db.QueryContext(ctx, `
		UPDATE market_price_alerts
		SET triggered_at = NOW()
		WHERE id = ANY($1::bigint[]) AND triggered_at IS NULL AND ($2::bigint IS NULL OR user_id = $2)
		RETURNING id, user_id, sku_code, target_price_cents, direction, notify_in_app, notify_email, triggered_at, created_at`,
		pq.Array(alertIDs), ownerID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]service.PriceAlert, 0)
	for rows.Next() {
		var a service.PriceAlert
		if err := rows.Scan(&a.ID, &a.UserID, &a.SKUCode, &a.TargetPriceCents, &a.Direction,
			&a.NotifyInApp, &a.NotifyEmail, &a.TriggeredAt, &a.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (r *portalEcosystemRepository) GetUserEmail(ctx context.Context, userID int64) (string, error) {
	var email string
	err := r.db.QueryRowContext(ctx, `SELECT COALESCE(NULLIF(notify_email, ''), email, '') FROM users WHERE id = $1`, userID).Scan(&email)
	return email, err
}

func (r *portalEcosystemRepository) InsertUserNotification(ctx context.Context, userID int64, eventType, title, content string) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO user_notifications (user_id, event_type, title, content, notify_mode, metadata)
		VALUES ($1, $2, $3, $4, 'in_app', '{}'::jsonb)`, userID, eventType, title, content)
	return err
}

// ==================== Friends, DM & P2P Passwordless Transfers ====================

func maskEmailAddr(email string) string {
	parts := strings.SplitN(email, "@", 2)
	if len(parts) != 2 || len(parts[0]) == 0 {
		return email
	}
	prefix := parts[0]
	if len(prefix) > 2 {
		prefix = prefix[:2]
	}
	return prefix + "***@" + parts[1]
}

func (r *portalEcosystemRepository) ListFriends(ctx context.Context, userID int64) ([]service.Friendship, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT f.id, f.user_id, f.friend_id,
		       CASE WHEN f.user_id = $1 THEN COALESCE(u2.username, u2.email, '') ELSE COALESCE(u1.username, u1.email, '') END,
		       CASE WHEN f.user_id = $1 THEN COALESCE(u2.email, '') ELSE COALESCE(u1.email, '') END,
		       f.status, (f.friend_id = $1), f.created_at
		FROM user_friendships f
		LEFT JOIN users u1 ON u1.id = f.user_id
		LEFT JOIN users u2 ON u2.id = f.friend_id
		WHERE (f.user_id = $1 OR f.friend_id = $1) AND f.status IN ('accepted', 'pending')
		ORDER BY f.status ASC, f.updated_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]service.Friendship, 0)
	for rows.Next() {
		var f service.Friendship
		var rawEmail string
		if err := rows.Scan(&f.ID, &f.UserID, &f.FriendID, &f.FriendName, &rawEmail, &f.Status, &f.Incoming, &f.CreatedAt); err != nil {
			return nil, err
		}
		f.EmailMask = maskEmailAddr(rawEmail)
		out = append(out, f)
	}
	return out, rows.Err()
}

func (r *portalEcosystemRepository) SendFriendRequest(ctx context.Context, userID int64, targetQuery string) (*service.Friendship, error) {
	var targetID int64
	var name, email string
	if parsedID, err := strconv.ParseInt(targetQuery, 10, 64); err == nil && parsedID > 0 {
		err = r.db.QueryRowContext(ctx, `SELECT id, COALESCE(username, email, ''), COALESCE(email, '') FROM users WHERE id = $1`, parsedID).Scan(&targetID, &name, &email)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, service.ErrPortalNotFound
		}
		if err != nil {
			return nil, err
		}
	} else {
		err := r.db.QueryRowContext(ctx, `SELECT id, COALESCE(username, email, ''), COALESCE(email, '') FROM users WHERE LOWER(email) = LOWER($1)`, targetQuery).Scan(&targetID, &name, &email)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, service.ErrPortalNotFound
		}
		if err != nil {
			return nil, err
		}
	}
	if targetID == userID {
		return nil, service.ErrPortalSelfAction
	}

	var f service.Friendship
	err := r.db.QueryRowContext(ctx, `
		INSERT INTO user_friendships (user_id, friend_id, status)
		VALUES ($1, $2, 'pending')
		ON CONFLICT (user_id, friend_id) DO UPDATE SET status = 'pending', updated_at = NOW()
		RETURNING id, user_id, friend_id, status, created_at`, userID, targetID).Scan(
		&f.ID, &f.UserID, &f.FriendID, &f.Status, &f.CreatedAt)
	if err != nil {
		return nil, err
	}
	f.FriendName = name
	f.EmailMask = maskEmailAddr(email)
	return &f, nil
}

func (r *portalEcosystemRepository) RespondFriendRequest(ctx context.Context, userID, requestID int64, accept bool) error {
	nextStatus := "ignored"
	if accept {
		nextStatus = "accepted"
	}
	res, err := r.db.ExecContext(ctx, `
		UPDATE user_friendships SET status = $1, updated_at = NOW()
		WHERE id = $2 AND friend_id = $3 AND status = 'pending'`, nextStatus, requestID, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return service.ErrPortalNotFound
	}
	return nil
}

func (r *portalEcosystemRepository) ListTransfers(ctx context.Context, userID int64) ([]service.CardTransfer, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT t.id, t.from_user_id, t.to_user_id,
		       COALESCE(u1.username, u1.email, ''), COALESCE(u2.username, u2.email, ''),
		       t.note, t.status, t.expires_at, t.resolved_at, t.created_at,
		       COALESCE(ARRAY_AGG(i.card_id ORDER BY i.card_id) FILTER (WHERE i.card_id IS NOT NULL), '{}')
		FROM card_transfers t
		LEFT JOIN card_transfer_items i ON i.transfer_id = t.id
		LEFT JOIN users u1 ON u1.id = t.from_user_id
		LEFT JOIN users u2 ON u2.id = t.to_user_id
		WHERE t.from_user_id = $1 OR t.to_user_id = $1
		GROUP BY t.id, u1.username, u1.email, u2.username, u2.email
		ORDER BY t.id DESC LIMIT 50`, userID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]service.CardTransfer, 0)
	for rows.Next() {
		var tr service.CardTransfer
		var cardIDs pq.Int64Array
		if err := rows.Scan(&tr.ID, &tr.FromUserID, &tr.ToUserID, &tr.FromName, &tr.ToName,
			&tr.Note, &tr.Status, &tr.ExpiresAt, &tr.ResolvedAt, &tr.CreatedAt, &cardIDs); err != nil {
			return nil, err
		}
		tr.CardIDs = []int64(cardIDs)
		out = append(out, tr)
	}
	return out, rows.Err()
}

func (r *portalEcosystemRepository) CreateTransfer(ctx context.Context, fromUserID, toUserID int64, cardIDs []int64, note string, ttl time.Duration) (*service.CardTransfer, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	for _, cid := range cardIDs {
		res, err := tx.ExecContext(ctx, `
			UPDATE user_model_token_cards
			SET status = 'transfer_pending', updated_at = NOW()
			WHERE id = $1 AND user_id = $2 AND status = 'sealed' AND (expires_at IS NULL OR expires_at > NOW()) AND reserved_units = 0`, cid, fromUserID)
		if err != nil {
			return nil, err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return nil, service.ErrPortalInsufficientCard
		}
	}

	expiresAt := time.Now().UTC().Add(ttl)
	var tr service.CardTransfer
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO card_transfers (from_user_id, to_user_id, note, status, expires_at)
		VALUES ($1, $2, $3, 'pending', $4)
		RETURNING id, from_user_id, to_user_id, note, status, expires_at, created_at`,
		fromUserID, toUserID, note, expiresAt).Scan(
		&tr.ID, &tr.FromUserID, &tr.ToUserID, &tr.Note, &tr.Status, &tr.ExpiresAt, &tr.CreatedAt); err != nil {
		return nil, err
	}
	tr.CardIDs = cardIDs

	for _, cid := range cardIDs {
		if _, err := tx.ExecContext(ctx, `INSERT INTO card_transfer_items (transfer_id, card_id) VALUES ($1, $2)`, tr.ID, cid); err != nil {
			return nil, err
		}
	}

	// Automatically drop a gift-envelope message into the DM thread
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO user_dm_messages (from_user_id, to_user_id, msg_type, body, ref_id)
		VALUES ($1, $2, 'transfer_card', $3, $4)`, fromUserID, toUserID, note, tr.ID); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &tr, nil
}

func (r *portalEcosystemRepository) RespondTransfer(ctx context.Context, actorID, transferID int64, action string) (*service.CardTransfer, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	var tr service.CardTransfer
	err = tx.QueryRowContext(ctx, `
		SELECT id, from_user_id, to_user_id, note, status, expires_at, created_at
		FROM card_transfers WHERE id = $1 FOR UPDATE`, transferID).Scan(
		&tr.ID, &tr.FromUserID, &tr.ToUserID, &tr.Note, &tr.Status, &tr.ExpiresAt, &tr.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, service.ErrPortalNotFound
	}
	if err != nil {
		return nil, err
	}
	if tr.Status != "pending" {
		return nil, service.ErrPortalConflict
	}

	// Authorization check: only sender can revoke; only receiver can accept/reject
	if action == "revoked" && actorID != tr.FromUserID {
		return nil, service.ErrPortalInvalidInput
	}
	if (action == "accepted" || action == "rejected") && actorID != tr.ToUserID {
		return nil, service.ErrPortalInvalidInput
	}
	if action == "accepted" && time.Now().UTC().After(tr.ExpiresAt) {
		action = "expired"
	}

	now := time.Now().UTC()
	if _, err := tx.ExecContext(ctx, `
		UPDATE card_transfers SET status = $1, resolved_at = $2 WHERE id = $3 AND status = 'pending'`,
		action, now, transferID); err != nil {
		return nil, err
	}
	tr.Status = action
	tr.ResolvedAt = &now

	targetOwner := tr.FromUserID
	if action == "accepted" {
		targetOwner = tr.ToUserID
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE user_model_token_cards c
		SET user_id = $1, status = 'sealed', updated_at = $2
		FROM card_transfer_items i
		WHERE i.transfer_id = $3 AND c.id = i.card_id AND c.status = 'transfer_pending'`,
		targetOwner, now, transferID); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &tr, nil
}

func (r *portalEcosystemRepository) ExpirePendingTransfers(ctx context.Context, now time.Time) (int64, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	rows, err := tx.QueryContext(ctx, `
		UPDATE card_transfers
		SET status = 'expired', resolved_at = $1
		WHERE status = 'pending' AND expires_at <= $1
		RETURNING id, from_user_id`, now)
	if err != nil {
		return 0, err
	}
	type expiredRow struct {
		id         int64
		fromUserID int64
	}
	list := make([]expiredRow, 0)
	for rows.Next() {
		var er expiredRow
		if err := rows.Scan(&er.id, &er.fromUserID); err != nil {
			_ = rows.Close()
			return 0, err
		}
		list = append(list, er)
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}

	for _, er := range list {
		if _, err := tx.ExecContext(ctx, `
			UPDATE user_model_token_cards c
			SET user_id = $1, status = 'sealed', updated_at = $2
			FROM card_transfer_items i
			WHERE i.transfer_id = $3 AND c.id = i.card_id AND c.status = 'transfer_pending'`,
			er.fromUserID, now, er.id); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return int64(len(list)), nil
}

func (r *portalEcosystemRepository) ListDMMessages(ctx context.Context, userID, peerID int64, limit int) ([]service.DMMessage, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, from_user_id, to_user_id, msg_type, body, ref_id, created_at
		FROM user_dm_messages
		WHERE (from_user_id = $1 AND to_user_id = $2) OR (from_user_id = $2 AND to_user_id = $1)
		ORDER BY id DESC LIMIT $3`, userID, peerID, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]service.DMMessage, 0)
	for rows.Next() {
		var m service.DMMessage
		if err := rows.Scan(&m.ID, &m.FromUserID, &m.ToUserID, &m.MsgType, &m.Body, &m.RefID, &m.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out, rows.Err()
}

func (r *portalEcosystemRepository) SendDMMessage(ctx context.Context, fromUserID, toUserID int64, msgType, body string, refID *int64) (*service.DMMessage, error) {
	var m service.DMMessage
	err := r.db.QueryRowContext(ctx, `
		INSERT INTO user_dm_messages (from_user_id, to_user_id, msg_type, body, ref_id)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, from_user_id, to_user_id, msg_type, body, ref_id, created_at`,
		fromUserID, toUserID, msgType, body, refID).Scan(
		&m.ID, &m.FromUserID, &m.ToUserID, &m.MsgType, &m.Body, &m.RefID, &m.CreatedAt)
	return &m, err
}

// ==================== Community Feed ====================

func (r *portalEcosystemRepository) ListCommunityPosts(ctx context.Context, viewerID int64, category, sortBy, query string, limit, offset int) ([]service.CommunityPost, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT p.id, p.author_id, COALESCE(u.username, u.email, ''), p.category, p.title, p.content,
		       p.images_json, p.listing_id, p.likes_count, p.comments_count, p.bookmarks_count, p.views_count,
		       EXISTS(SELECT 1 FROM community_post_reactions r1 WHERE r1.post_id = p.id AND r1.user_id = $1 AND r1.kind = 'like'),
		       EXISTS(SELECT 1 FROM community_post_reactions r2 WHERE r2.post_id = p.id AND r2.user_id = $1 AND r2.kind = 'bookmark'),
		       p.created_at
		FROM community_posts p
		LEFT JOIN users u ON u.id = p.author_id
		WHERE ($2::text = '' OR $2 = 'all' OR p.category = $2)
		  AND ($3::text = '' OR p.title ILIKE '%' || $3 || '%' OR p.content ILIKE '%' || $3 || '%')
		  AND ($4::text <> 'images' OR CASE WHEN jsonb_typeof(p.images_json) = 'array' THEN jsonb_array_length(p.images_json) > 0 ELSE FALSE END)
		  AND ($4::text <> 'bookmarked' OR EXISTS(SELECT 1 FROM community_post_reactions r3 WHERE r3.post_id = p.id AND r3.user_id = $1 AND r3.kind = 'bookmark'))
		ORDER BY p.id DESC LIMIT $5 OFFSET $6`, viewerID, category, query, sortBy, limit, offset)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]service.CommunityPost, 0)
	for rows.Next() {
		var p service.CommunityPost
		var imgBytes []byte
		if err := rows.Scan(&p.ID, &p.AuthorID, &p.AuthorName, &p.Category, &p.Title, &p.Content,
			&imgBytes, &p.ListingID, &p.LikesCount, &p.CommentsCount, &p.BookmarksCount, &p.ViewsCount,
			&p.Liked, &p.Bookmarked, &p.CreatedAt); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(imgBytes, &p.Images); err != nil {
			return nil, err
		}
		if p.Images == nil {
			p.Images = []string{}
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (r *portalEcosystemRepository) CreateCommunityPost(ctx context.Context, authorID int64, category, title, content string, images []string, listingID *int64) (*service.CommunityPost, error) {
	if images == nil {
		images = []string{}
	}
	imgJSON, err := json.Marshal(images)
	if err != nil {
		return nil, err
	}
	var p service.CommunityPost
	err = r.db.QueryRowContext(ctx, `
		INSERT INTO community_posts (author_id, category, title, content, images_json, listing_id)
		VALUES ($1, $2, $3, $4, $5::jsonb, $6)
		RETURNING id, author_id, category, title, content, listing_id, likes_count, comments_count, bookmarks_count, views_count, created_at`,
		authorID, category, title, content, string(imgJSON), listingID).Scan(
		&p.ID, &p.AuthorID, &p.Category, &p.Title, &p.Content, &p.ListingID,
		&p.LikesCount, &p.CommentsCount, &p.BookmarksCount, &p.ViewsCount, &p.CreatedAt)
	p.Images = images
	return &p, err
}

func (r *portalEcosystemRepository) ToggleCommunityReaction(ctx context.Context, userID, postID int64, kind string) (bool, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()

	var lockedID int64
	if err := tx.QueryRowContext(ctx, `SELECT id FROM community_posts WHERE id=$1 FOR UPDATE`, postID).Scan(&lockedID); errors.Is(err, sql.ErrNoRows) {
		return false, service.ErrPortalNotFound
	} else if err != nil {
		return false, err
	}
	col := "likes_count"
	if kind == "bookmark" {
		col = "bookmarks_count"
	}
	res, err := tx.ExecContext(ctx, `
		DELETE FROM community_post_reactions WHERE post_id = $1 AND user_id = $2 AND kind = $3`,
		postID, userID, kind)
	if err != nil {
		return false, err
	}
	active := false
	if n, _ := res.RowsAffected(); n > 0 {
		_, err = tx.ExecContext(ctx, `UPDATE community_posts SET `+col+` = GREATEST(0, `+col+` - 1) WHERE id = $1`, postID)
	} else {
		active = true
		if _, err = tx.ExecContext(ctx, `
			INSERT INTO community_post_reactions (post_id, user_id, kind) VALUES ($1, $2, $3)`,
			postID, userID, kind); err == nil {
			_, err = tx.ExecContext(ctx, `UPDATE community_posts SET `+col+` = `+col+` + 1 WHERE id = $1`, postID)
		}
	}
	if err != nil {
		return false, err
	}
	return active, tx.Commit()
}

func (r *portalEcosystemRepository) ListCommunityComments(ctx context.Context, postID int64) ([]service.CommunityComment, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT c.id, c.post_id, c.author_id, COALESCE(u.username, u.email, ''), c.content, c.created_at
		FROM community_post_comments c
		LEFT JOIN users u ON u.id = c.author_id
		WHERE c.post_id = $1 ORDER BY c.id ASC`, postID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]service.CommunityComment, 0)
	for rows.Next() {
		var c service.CommunityComment
		if err := rows.Scan(&c.ID, &c.PostID, &c.AuthorID, &c.AuthorName, &c.Content, &c.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (r *portalEcosystemRepository) AddCommunityComment(ctx context.Context, authorID, postID int64, content string) (*service.CommunityComment, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	var c service.CommunityComment
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO community_post_comments (post_id, author_id, content)
		VALUES ($1, $2, $3)
		RETURNING id, post_id, author_id, content, created_at`, postID, authorID, content).Scan(
		&c.ID, &c.PostID, &c.AuthorID, &c.Content, &c.CreatedAt); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE community_posts SET comments_count = comments_count + 1 WHERE id = $1`, postID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &c, nil
}

// ==================== Self-Pool & T+7 Revenue Shares ====================

func (r *portalEcosystemRepository) ListPoolNodes(ctx context.Context, userID int64) ([]service.PoolNode, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, user_id, provider, credential_mask, online, latency_ms, share_rate_bps, created_at, updated_at
		FROM user_pool_nodes WHERE user_id = $1 ORDER BY id ASC`, userID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]service.PoolNode, 0)
	for rows.Next() {
		var n service.PoolNode
		if err := rows.Scan(&n.ID, &n.UserID, &n.Provider, &n.CredentialMask, &n.Online,
			&n.LatencyMs, &n.ShareRateBps, &n.CreatedAt, &n.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func (r *portalEcosystemRepository) UpsertPoolNode(ctx context.Context, userID int64, provider, mask, encryptedSecret string, shareRateBps int) (*service.PoolNode, error) {
	var n service.PoolNode
	err := r.db.QueryRowContext(ctx, `
		INSERT INTO user_pool_nodes (user_id, provider, credential_mask, encrypted_secret, online, latency_ms, share_rate_bps)
		VALUES ($1, $2, $3, $4, TRUE, 140, $5)
		RETURNING id, user_id, provider, credential_mask, online, latency_ms, share_rate_bps, created_at, updated_at`,
		userID, provider, mask, encryptedSecret, shareRateBps).Scan(
		&n.ID, &n.UserID, &n.Provider, &n.CredentialMask, &n.Online, &n.LatencyMs, &n.ShareRateBps, &n.CreatedAt, &n.UpdatedAt)
	return &n, err
}

func (r *portalEcosystemRepository) TogglePoolNode(ctx context.Context, userID, nodeID int64, online bool) (*service.PoolNode, error) {
	var n service.PoolNode
	err := r.db.QueryRowContext(ctx, `
		UPDATE user_pool_nodes
		SET online = $1, latency_ms = CASE WHEN $1 THEN GREATEST(latency_ms, 120) ELSE 0 END, updated_at = NOW()
		WHERE id = $2 AND user_id = $3
		RETURNING id, user_id, provider, credential_mask, online, latency_ms, share_rate_bps, created_at, updated_at`,
		online, nodeID, userID).Scan(
		&n.ID, &n.UserID, &n.Provider, &n.CredentialMask, &n.Online, &n.LatencyMs, &n.ShareRateBps, &n.CreatedAt, &n.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, service.ErrPortalNotFound
	}
	return &n, err
}

func (r *portalEcosystemRepository) ListPoolShares(ctx context.Context, ownerID int64, limit int) ([]service.PoolRevenueShare, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, owner_id, caller_id, node_id, usage_log_id, paid_cents, share_cents, refunded_cents,
		       status, settles_at, settled_at, created_at
		FROM user_pool_revenue_shares
		WHERE owner_id = $1 ORDER BY id DESC LIMIT $2`, ownerID, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]service.PoolRevenueShare, 0)
	for rows.Next() {
		var s service.PoolRevenueShare
		if err := rows.Scan(&s.ID, &s.OwnerID, &s.CallerID, &s.NodeID, &s.UsageLogID, &s.PaidCents,
			&s.ShareCents, &s.RefundedCents, &s.Status, &s.SettlesAt, &s.SettledAt, &s.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *portalEcosystemRepository) RecordPoolShare(ctx context.Context, ownerID, callerID, nodeID int64, usageLogID *int64, paidCents, shareCents int64, settlesAt time.Time) (*service.PoolRevenueShare, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	var s service.PoolRevenueShare
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO user_pool_revenue_shares (owner_id, caller_id, node_id, usage_log_id, paid_cents, share_cents, status, settles_at)
		VALUES ($1, $2, $3, $4, $5, $6, 'frozen', $7)
		RETURNING id, owner_id, caller_id, node_id, usage_log_id, paid_cents, share_cents, refunded_cents, status, settles_at, created_at`,
		ownerID, callerID, nodeID, usageLogID, paidCents, shareCents, settlesAt).Scan(
		&s.ID, &s.OwnerID, &s.CallerID, &s.NodeID, &s.UsageLogID, &s.PaidCents, &s.ShareCents,
		&s.RefundedCents, &s.Status, &s.SettlesAt, &s.CreatedAt); err != nil {
		return nil, err
	}

	shareDollars := centsToDollars(shareCents)
	if _, err := tx.ExecContext(ctx, `
		UPDATE users SET frozen_share_balance = COALESCE(frozen_share_balance, 0) + $1 WHERE id = $2`,
		shareDollars, ownerID); err != nil {
		return nil, err
	}
	if err := appendWalletLedgerTx(ctx, tx, ownerID, "pool_share_freeze", "自组分成冻结 (T+7)",
		fmt.Sprintf("节点 #%d 付费调用分成", nodeID), 0, 0, shareDollars, &s.ID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &s, nil
}

func (r *portalEcosystemRepository) ReversePoolShare(ctx context.Context, ownerID, shareID int64) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var shareCents, refundedCents int64
	err = tx.QueryRowContext(ctx, `
		SELECT share_cents, refunded_cents FROM user_pool_revenue_shares
		WHERE id = $1 AND owner_id = $2 AND status = 'frozen' FOR UPDATE`, shareID, ownerID).Scan(&shareCents, &refundedCents)
	if errors.Is(err, sql.ErrNoRows) {
		return service.ErrPortalConflict
	}
	if err != nil {
		return err
	}
	deltaCents := shareCents - refundedCents
	if deltaCents <= 0 {
		return nil
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE user_pool_revenue_shares
		SET refunded_cents = share_cents, status = 'reversed'
		WHERE id = $1`, shareID); err != nil {
		return err
	}
	deltaDollars := centsToDollars(deltaCents)
	if _, err := tx.ExecContext(ctx, `
		UPDATE users SET frozen_share_balance = GREATEST(0, COALESCE(frozen_share_balance, 0) - $1) WHERE id = $2`,
		deltaDollars, ownerID); err != nil {
		return err
	}
	if err := appendWalletLedgerTx(ctx, tx, ownerID, "pool_share_reverse", "自组分成退款冲减",
		fmt.Sprintf("冲减分成单 #%d", shareID), 0, 0, -deltaDollars, &shareID); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *portalEcosystemRepository) SettleMaturedPoolShares(ctx context.Context, now time.Time) (int64, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	rows, err := tx.QueryContext(ctx, `
		UPDATE user_pool_revenue_shares
		SET status = 'settled', settled_at = $1
		WHERE status = 'frozen' AND settles_at <= $1
		RETURNING id, owner_id, share_cents - refunded_cents`, now)
	if err != nil {
		return 0, err
	}
	type dueRow struct {
		id       int64
		ownerID  int64
		dueCents int64
	}
	list := make([]dueRow, 0)
	for rows.Next() {
		var d dueRow
		if err := rows.Scan(&d.id, &d.ownerID, &d.dueCents); err != nil {
			_ = rows.Close()
			return 0, err
		}
		list = append(list, d)
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}

	for _, d := range list {
		if d.dueCents <= 0 {
			continue
		}
		dollars := centsToDollars(d.dueCents)
		if _, err := tx.ExecContext(ctx, `
			UPDATE users
			SET frozen_share_balance = GREATEST(0, COALESCE(frozen_share_balance, 0) - $1),
			    settled_share_balance = COALESCE(settled_share_balance, 0) + $1,
			    balance = balance + $1
			WHERE id = $2`, dollars, d.ownerID); err != nil {
			return 0, err
		}
		if err := appendWalletLedgerTx(ctx, tx, d.ownerID, "pool_share_settle", "T+7 自组分成结算",
			fmt.Sprintf("分成单 #%d 到期结算入账", d.id), dollars, 0, -dollars, &d.id); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return int64(len(list)), nil
}
