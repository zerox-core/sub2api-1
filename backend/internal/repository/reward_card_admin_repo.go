package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
)

const adminRewardCardStatusExpr = `CASE
	WHEN c.status IN ('active', 'pending_claim', 'sealed') AND c.expires_at <= NOW() THEN 'expired'
	WHEN c.status = 'active' AND c.used_units >= c.total_units THEN 'exhausted'
	ELSE c.status END`

const adminRewardCardFilterSQL = `
	($1::bigint = 0 OR c.user_id = $1)
	AND ($2::text = '' OR (` + adminRewardCardStatusExpr + `) = $2)
	AND ($3::text = '' OR COALESCE(NULLIF(c.sku_code, ''), NULLIF(c.display_label, ''), c.title, '') = $3)
	AND ($4::text = '' OR COALESCE(c.card_code, '') ILIKE $4
		OR COALESCE(c.title, '') ILIKE $4
		OR COALESCE(c.display_label, '') ILIKE $4
		OR COALESCE(c.sku_code, '') ILIKE $4
		OR COALESCE(u.username, '') ILIKE $4
		OR COALESCE(u.email, '') ILIKE $4
		OR COALESCE(u.notes, '') ILIKE $4
		OR CAST(c.id AS TEXT) = $5
		OR CAST(c.user_id AS TEXT) = $5)
	AND (NOT $6::boolean OR COALESCE(u.notes, '') <> 'seed_community_bot')`

const adminRewardCardSelectCols = `
	c.id, c.user_id, COALESCE(c.title, ''), COALESCE(c.display_label, ''),
	COALESCE(NULLIF(c.card_code, ''), 'RC-' || TO_CHAR(c.created_at AT TIME ZONE 'UTC', 'YYMM') || '-' || LPAD(c.id::text, GREATEST(6, LENGTH(c.id::text)), '0')),
	COALESCE(c.theme, ''), COALESCE(c.source, ''), COALESCE(c.grant_operation_id, ''),
	c.model_patterns, COALESCE(c.platforms, '[]'::jsonb),
	c.total_units, c.used_units, c.reserved_units, c.priority,
	` + adminRewardCardStatusExpr + `, c.weight_policy_version,
	c.starts_at, c.expires_at, c.claimed_at, c.revoked_at,
	c.created_by, c.created_at, c.updated_at,
	COALESCE(c.sku_code, ''),
	COALESCE(u.username, ''), COALESCE(u.email, ''), COALESCE(u.notes, ''),
	(COALESCE(u.notes, '') = 'seed_community_bot'),
	COALESCE(lc.cnt, 0)::bigint`

func scanAdminRewardCardItem(row rowScanner) (service.AdminRewardCardItem, error) {
	var item service.AdminRewardCardItem
	var models, platforms []byte
	err := row.Scan(
		&item.ID, &item.UserID, &item.Title, &item.DisplayLabel, &item.CardCode,
		&item.Theme, &item.Source, &item.GrantOperationID,
		&models, &platforms,
		&item.TotalUnits, &item.UsedUnits, &item.ReservedUnits, &item.Priority,
		&item.Status, &item.WeightPolicyVersion,
		&item.StartsAt, &item.ExpiresAt, &item.ClaimedAt, &item.RevokedAt,
		&item.CreatedBy, &item.CreatedAt, &item.UpdatedAt,
		&item.SKUCode, &item.Username, &item.UserEmail, &item.UserNotes,
		&item.IsSeedBot, &item.LedgerCount,
	)
	if err != nil {
		return item, err
	}
	if err := json.Unmarshal(models, &item.ModelPatterns); err != nil {
		return item, err
	}
	if err := json.Unmarshal(platforms, &item.Platforms); err != nil {
		return item, err
	}
	return item, nil
}

func adminFilterArgs(filter service.AdminRewardCardFilter) (int64, string, string, string, string, bool) {
	rawSearch := strings.TrimSpace(filter.Search)
	pattern := ""
	if rawSearch != "" {
		pattern = "%" + rawSearch + "%"
	}
	return filter.UserID, filter.Status, filter.SKUCode, pattern, rawSearch, filter.ExcludeSeedBots
}

// ActivateCard manually transitions a sealed (unactivated) card into active (consumable).
func (r *modelTokenCardRepository) ActivateCard(ctx context.Context, cardID, userID int64) (*service.ModelTokenCard, error) {
	card, err := scanModelTokenCard(r.db.QueryRowContext(ctx, `
		UPDATE user_model_token_cards
		SET status = 'active',
			claimed_at = COALESCE(claimed_at, NOW()),
			starts_at = COALESCE(starts_at, NOW()),
			updated_at = NOW()
		WHERE id = $1 AND user_id = $2 AND status = 'sealed' AND revoked_at IS NULL
			AND (expires_at IS NULL OR expires_at > NOW())
		RETURNING `+modelTokenCardColumns, cardID, userID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, service.ErrModelTokenCardNotActivatable
	}
	return card, err
}

// SplitCard splits an unactivated (sealed), untouched card into N equal sealed child cards.
// Minimum 100,000 units (10,000 eToken) per child card; clears sku_code on children because unit size changes.
func (r *modelTokenCardRepository) SplitCard(ctx context.Context, cardID, userID int64, parts int) ([]*service.ModelTokenCard, error) {
	const minSplitChildUnits = int64(100_000) // 10,000 eToken

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	parent, err := scanModelTokenCard(tx.QueryRowContext(ctx, `
		SELECT `+modelTokenCardColumns+`
		FROM user_model_token_cards
		WHERE id = $1 AND user_id = $2
		FOR UPDATE`, cardID, userID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, service.ErrModelTokenCardNotFound
	}
	if err != nil {
		return nil, err
	}

	now := time.Now()
	if parent.Status != service.ModelTokenCardStatusSealed ||
		parent.UsedUnits != 0 || parent.ReservedUnits != 0 || parent.RevokedAt != nil ||
		(parent.ExpiresAt != nil && !parent.ExpiresAt.After(now)) {
		return nil, service.ErrModelTokenCardNotSplittable
	}
	if parent.TotalUnits%int64(parts) != 0 {
		return nil, service.ErrModelTokenCardNotSplittable
	}
	childUnits := parent.TotalUnits / int64(parts)
	if childUnits < minSplitChildUnits {
		return nil, service.ErrModelTokenCardNotSplittable
	}

	res, err := tx.ExecContext(ctx, `
		UPDATE user_model_token_cards
		SET status = 'revoked', revoked_at = NOW(), updated_at = NOW()
		WHERE id = $1 AND status = 'sealed' AND used_units = 0 AND reserved_units = 0`, parent.ID)
	if err != nil {
		return nil, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, service.ErrModelTokenCardNotSplittable
	}

	children := make([]*service.ModelTokenCard, 0, parts)
	for i := 0; i < parts; i++ {
		code := service.GenerateRewardCardCode(now)
		child, err := scanModelTokenCard(tx.QueryRowContext(ctx, `
			INSERT INTO user_model_token_cards
				(user_id, title, display_label, card_code, sku_code, theme, source, model_patterns, platforms,
				 total_units, priority, status, weight_policy_version, starts_at, expires_at, claimed_at, created_by)
			VALUES ($1, $2, $3, $4, NULL, $5, 'split', to_jsonb($6::text[]), COALESCE(to_jsonb($7::text[]), '[]'::jsonb),
				$8, $9, 'sealed', $10, $11, $12, COALESCE($13, NOW()), $14)
			RETURNING `+modelTokenCardColumns,
			parent.UserID, parent.Title, parent.DisplayLabel, code, parent.Theme,
			pq.Array(parent.ModelPatterns), pq.Array(parent.Platforms),
			childUnits, parent.Priority, parent.WeightPolicyVersion,
			parent.StartsAt, parent.ExpiresAt, parent.ClaimedAt, parent.CreatedBy))
		if err != nil {
			return nil, err
		}
		children = append(children, child)
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return children, nil
}

func (r *modelTokenCardRepository) ListAdminDetailed(ctx context.Context, filter service.AdminRewardCardFilter) ([]service.AdminRewardCardItem, int64, error) {
	uID, status, sku, pattern, rawSearch, excludeBots := adminFilterArgs(filter)

	var total int64
	if err := r.db.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM user_model_token_cards c
		LEFT JOIN users u ON u.id = c.user_id
		WHERE `+adminRewardCardFilterSQL,
		uID, status, sku, pattern, rawSearch, excludeBots).Scan(&total); err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []service.AdminRewardCardItem{}, 0, nil
	}

	rows, err := r.db.QueryContext(ctx, `
		SELECT `+adminRewardCardSelectCols+`
		FROM user_model_token_cards c
		LEFT JOIN users u ON u.id = c.user_id
		LEFT JOIN (
			SELECT card_id, COUNT(*)::bigint AS cnt
			FROM user_model_token_card_ledgers
			GROUP BY card_id
		) lc ON lc.card_id = c.id
		WHERE `+adminRewardCardFilterSQL+`
		ORDER BY c.id DESC
		LIMIT $7 OFFSET $8`,
		uID, status, sku, pattern, rawSearch, excludeBots, filter.Limit, filter.Offset)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = rows.Close() }()

	items := make([]service.AdminRewardCardItem, 0, filter.Limit)
	for rows.Next() {
		item, err := scanAdminRewardCardItem(rows)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, item)
	}
	return items, total, rows.Err()
}

func (r *modelTokenCardRepository) GetAdminSummary(ctx context.Context, filter service.AdminRewardCardFilter) (*service.AdminRewardCardSummary, error) {
	uID, status, sku, pattern, rawSearch, excludeBots := adminFilterArgs(filter)

	summary := &service.AdminRewardCardSummary{
		BySKU:  []service.AdminRewardCardSKUSummary{},
		ByUser: []service.AdminRewardCardUserSummary{},
	}

	// 1. Overall KPI totals
	err := r.db.QueryRowContext(ctx, `
		WITH filtered AS (
			SELECT c.id, c.total_units, c.used_units, c.reserved_units, (`+adminRewardCardStatusExpr+`) AS eff_status
			FROM user_model_token_cards c
			LEFT JOIN users u ON u.id = c.user_id
			WHERE `+adminRewardCardFilterSQL+`
		)
		SELECT
			COUNT(*)::bigint,
			COALESCE(SUM(CASE WHEN eff_status = 'sealed' THEN 1 ELSE 0 END), 0)::bigint,
			COALESCE(SUM(CASE WHEN eff_status = 'listed' THEN 1 ELSE 0 END), 0)::bigint,
			COALESCE(SUM(CASE WHEN eff_status = 'active' THEN 1 ELSE 0 END), 0)::bigint,
			COALESCE(SUM(CASE WHEN eff_status = 'pending_claim' THEN 1 ELSE 0 END), 0)::bigint,
			COALESCE(SUM(CASE WHEN eff_status = 'exhausted' THEN 1 ELSE 0 END), 0)::bigint,
			COALESCE(SUM(CASE WHEN eff_status = 'expired' THEN 1 ELSE 0 END), 0)::bigint,
			COALESCE(SUM(CASE WHEN eff_status = 'revoked' THEN 1 ELSE 0 END), 0)::bigint,
			COALESCE(SUM(total_units), 0)::bigint,
			COALESCE(SUM(used_units), 0)::bigint,
			COALESCE(SUM(reserved_units), 0)::bigint,
			COALESCE(SUM(CASE WHEN eff_status IN ('sealed', 'listed', 'active', 'pending_claim') THEN GREATEST(0, total_units - used_units - reserved_units) ELSE 0 END), 0)::bigint,
			COALESCE((SELECT COUNT(*)::bigint FROM user_model_token_card_ledgers l JOIN filtered f ON f.id = l.card_id), 0)::bigint
		FROM filtered`,
		uID, status, sku, pattern, rawSearch, excludeBots).Scan(
		&summary.TotalCards,
		&summary.SealedCards,
		&summary.ListedCards,
		&summary.ActiveCards,
		&summary.PendingClaimCards,
		&summary.ExhaustedCards,
		&summary.ExpiredCards,
		&summary.RevokedCards,
		&summary.TotalUnits,
		&summary.UsedUnits,
		&summary.ReservedUnits,
		&summary.RemainingUnits,
		&summary.TotalLedgerEntries,
	)
	if err != nil {
		return nil, err
	}

	// 2. Breakdown by SKU / label
	skuRows, err := r.db.QueryContext(ctx, `
		WITH filtered AS (
			SELECT
				COALESCE(NULLIF(c.sku_code, ''), NULLIF(c.display_label, ''), c.title, '') AS sku_key,
				COALESCE(NULLIF(c.display_label, ''), NULLIF(c.title, ''), COALESCE(c.sku_code, '')) AS label_val,
				c.total_units, c.used_units, c.reserved_units,
				(`+adminRewardCardStatusExpr+`) AS eff_status
			FROM user_model_token_cards c
			LEFT JOIN users u ON u.id = c.user_id
			WHERE `+adminRewardCardFilterSQL+`
		)
		SELECT
			sku_key,
			MAX(label_val),
			COUNT(*)::bigint,
			COALESCE(SUM(CASE WHEN eff_status = 'sealed' THEN 1 ELSE 0 END), 0)::bigint,
			COALESCE(SUM(CASE WHEN eff_status = 'listed' THEN 1 ELSE 0 END), 0)::bigint,
			COALESCE(SUM(CASE WHEN eff_status = 'active' THEN 1 ELSE 0 END), 0)::bigint,
			COALESCE(SUM(CASE WHEN eff_status = 'pending_claim' THEN 1 ELSE 0 END), 0)::bigint,
			COALESCE(SUM(CASE WHEN eff_status = 'exhausted' THEN 1 ELSE 0 END), 0)::bigint,
			COALESCE(SUM(total_units), 0)::bigint,
			COALESCE(SUM(used_units), 0)::bigint,
			COALESCE(SUM(CASE WHEN eff_status IN ('sealed', 'listed', 'active', 'pending_claim') THEN GREATEST(0, total_units - used_units - reserved_units) ELSE 0 END), 0)::bigint
		FROM filtered
		GROUP BY sku_key
		ORDER BY COUNT(*) DESC, SUM(total_units) DESC
		LIMIT 50`,
		uID, status, sku, pattern, rawSearch, excludeBots)
	if err != nil {
		return nil, err
	}
	defer func() { _ = skuRows.Close() }()
	for skuRows.Next() {
		var row service.AdminRewardCardSKUSummary
		if err := skuRows.Scan(
			&row.SKUCode, &row.DisplayLabel,
			&row.TotalCards, &row.SealedCards, &row.ListedCards, &row.ActiveCards,
			&row.PendingCards, &row.ExhaustedCards,
			&row.TotalUnits, &row.UsedUnits, &row.RemainingUnits,
		); err != nil {
			return nil, err
		}
		summary.BySKU = append(summary.BySKU, row)
	}
	if err := skuRows.Err(); err != nil {
		return nil, err
	}

	// 3. Breakdown by user (top 50)
	userRows, err := r.db.QueryContext(ctx, `
		WITH filtered AS (
			SELECT
				c.user_id,
				COALESCE(u.username, '') AS username,
				COALESCE(u.email, '') AS user_email,
				COALESCE(u.notes, '') AS user_notes,
				(COALESCE(u.notes, '') = 'seed_community_bot') AS is_seed_bot,
				c.total_units, c.used_units, c.reserved_units, c.created_at,
				(`+adminRewardCardStatusExpr+`) AS eff_status
			FROM user_model_token_cards c
			LEFT JOIN users u ON u.id = c.user_id
			WHERE `+adminRewardCardFilterSQL+`
		)
		SELECT
			user_id, username, user_email, user_notes, is_seed_bot,
			COUNT(*)::bigint,
			COALESCE(SUM(CASE WHEN eff_status = 'sealed' THEN 1 ELSE 0 END), 0)::bigint,
			COALESCE(SUM(CASE WHEN eff_status = 'listed' THEN 1 ELSE 0 END), 0)::bigint,
			COALESCE(SUM(CASE WHEN eff_status = 'active' THEN 1 ELSE 0 END), 0)::bigint,
			COALESCE(SUM(CASE WHEN eff_status = 'pending_claim' THEN 1 ELSE 0 END), 0)::bigint,
			COALESCE(SUM(CASE WHEN eff_status = 'exhausted' THEN 1 ELSE 0 END), 0)::bigint,
			COALESCE(SUM(total_units), 0)::bigint,
			COALESCE(SUM(used_units), 0)::bigint,
			COALESCE(SUM(CASE WHEN eff_status IN ('sealed', 'listed', 'active', 'pending_claim') THEN GREATEST(0, total_units - used_units - reserved_units) ELSE 0 END), 0)::bigint,
			MAX(created_at)
		FROM filtered
		GROUP BY user_id, username, user_email, user_notes, is_seed_bot
		ORDER BY SUM(used_units) DESC, COUNT(*) DESC, user_id ASC
		LIMIT 50`,
		uID, status, sku, pattern, rawSearch, excludeBots)
	if err != nil {
		return nil, err
	}
	defer func() { _ = userRows.Close() }()
	for userRows.Next() {
		var row service.AdminRewardCardUserSummary
		var lastGranted sql.NullTime
		if err := userRows.Scan(
			&row.UserID, &row.Username, &row.UserEmail, &row.UserNotes, &row.IsSeedBot,
			&row.TotalCards, &row.SealedCards, &row.ListedCards, &row.ActiveCards,
			&row.PendingCards, &row.ExhaustedCards,
			&row.TotalUnits, &row.UsedUnits, &row.RemainingUnits, &lastGranted,
		); err != nil {
			return nil, err
		}
		if lastGranted.Valid {
			t := lastGranted.Time
			row.LastGrantedAt = &t
		}
		summary.ByUser = append(summary.ByUser, row)
	}
	return summary, userRows.Err()
}

func (r *modelTokenCardRepository) GetAdminCardLedgerDetail(ctx context.Context, cardID int64, limit, offset int) (*service.AdminRewardCardLedgerDetail, error) {
	card, err := scanAdminRewardCardItem(r.db.QueryRowContext(ctx, `
		SELECT `+adminRewardCardSelectCols+`
		FROM user_model_token_cards c
		LEFT JOIN users u ON u.id = c.user_id
		LEFT JOIN (
			SELECT card_id, COUNT(*)::bigint AS cnt
			FROM user_model_token_card_ledgers
			WHERE card_id = $1
			GROUP BY card_id
		) lc ON lc.card_id = c.id
		WHERE c.id = $1`, cardID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, service.ErrModelTokenCardNotFound
	}
	if err != nil {
		return nil, err
	}

	var totalLedgers int64
	if err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM user_model_token_card_ledgers WHERE card_id = $1`, cardID).Scan(&totalLedgers); err != nil {
		return nil, err
	}

	ledgers := make([]*service.ModelTokenCardLedger, 0)
	if totalLedgers > 0 {
		rows, err := r.db.QueryContext(ctx, `
			SELECT id, card_id, user_id, api_key_id, request_id, COALESCE(reservation_id, ''),
				usage_log_id, COALESCE(requested_model, ''), COALESCE(effective_billing_model, ''),
				units_deducted, token_breakdown, covered_cost, remaining_after, created_at
			FROM user_model_token_card_ledgers
			WHERE card_id = $1
			ORDER BY id DESC
			LIMIT $2 OFFSET $3`, cardID, limit, offset)
		if err != nil {
			return nil, err
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var l service.ModelTokenCardLedger
			if err := rows.Scan(&l.ID, &l.CardID, &l.UserID, &l.APIKeyID, &l.RequestID, &l.ReservationID,
				&l.UsageLogID, &l.RequestedModel, &l.EffectiveBillingModel, &l.UnitsDeducted,
				&l.TokenBreakdown, &l.CoveredCost, &l.RemainingAfter, &l.CreatedAt); err != nil {
				return nil, err
			}
			ledgers = append(ledgers, &l)
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}

	events := make([]service.AdminRewardCardEvent, 0, 8)
	events = append(events, service.AdminRewardCardEvent{
		Kind:      "grant",
		Status:    card.Source,
		Summary:   fmt.Sprintf("发卡（来源：%s）", card.Source),
		ActorID:   card.UserID,
		ActorName: firstNonEmpty(card.Username, card.UserEmail),
		CreatedAt: card.CreatedAt,
	})
	if card.ClaimedAt != nil {
		events = append(events, service.AdminRewardCardEvent{
			Kind:      "claim",
			Summary:   "用户领取入包",
			ActorID:   card.UserID,
			ActorName: firstNonEmpty(card.Username, card.UserEmail),
			CreatedAt: *card.ClaimedAt,
		})
	}
	if card.RevokedAt != nil {
		events = append(events, service.AdminRewardCardEvent{
			Kind:      "revoke",
			Summary:   "卡片已撤销 / 拆分失效",
			ActorID:   card.UserID,
			ActorName: firstNonEmpty(card.Username, card.UserEmail),
			CreatedAt: *card.RevokedAt,
		})
	}

	// Best-effort portal circulation events (listings, trades, P2P transfers)
	if listRows, err := r.db.QueryContext(ctx, `
		SELECT ml.status, ml.price_cents, ml.seller_id, COALESCE(su.username, su.email, ''),
			COALESCE(ml.buyer_id, 0), COALESCE(bu.username, bu.email, ''), ml.created_at
		FROM market_listings ml
		LEFT JOIN users su ON su.id = ml.seller_id
		LEFT JOIN users bu ON bu.id = ml.buyer_id
		WHERE ml.card_id = $1
		ORDER BY ml.created_at DESC
		LIMIT 30`, cardID); err == nil {
		for listRows.Next() {
			var st, sName, bName string
			var price, sID, bID int64
			var ts time.Time
			if err := listRows.Scan(&st, &price, &sID, &sName, &bID, &bName, &ts); err == nil {
				events = append(events, service.AdminRewardCardEvent{
					Kind:       "listing",
					Status:     st,
					Summary:    fmt.Sprintf("市场挂单 ($%.2f · %s)", float64(price)/100.0, st),
					ActorID:    sID,
					ActorName:  sName,
					PeerID:     bID,
					PeerName:   bName,
					PriceCents: price,
					CreatedAt:  ts,
				})
			}
		}
		_ = listRows.Close()
	}

	if tradeRows, err := r.db.QueryContext(ctx, `
		SELECT mt.price_cents, mt.seller_id, COALESCE(su.username, su.email, ''),
			mt.buyer_id, COALESCE(bu.username, bu.email, ''), mt.created_at
		FROM market_trades mt
		LEFT JOIN users su ON su.id = mt.seller_id
		LEFT JOIN users bu ON bu.id = mt.buyer_id
		WHERE mt.card_id = $1
		ORDER BY mt.created_at DESC
		LIMIT 30`, cardID); err == nil {
		for tradeRows.Next() {
			var sName, bName string
			var price, sID, bID int64
			var ts time.Time
			if err := tradeRows.Scan(&price, &sID, &sName, &bID, &bName, &ts); err == nil {
				events = append(events, service.AdminRewardCardEvent{
					Kind:       "trade",
					Status:     "filled",
					Summary:    fmt.Sprintf("市场成交 ($%.2f)", float64(price)/100.0),
					ActorID:    sID,
					ActorName:  sName,
					PeerID:     bID,
					PeerName:   bName,
					PriceCents: price,
					CreatedAt:  ts,
				})
			}
		}
		_ = tradeRows.Close()
	}

	if trRows, err := r.db.QueryContext(ctx, `
		SELECT ct.status, ct.from_user_id, COALESCE(fu.username, fu.email, ''),
			ct.to_user_id, COALESCE(tu.username, tu.email, ''), ct.created_at
		FROM card_transfer_items cti
		JOIN card_transfers ct ON ct.id = cti.transfer_id
		LEFT JOIN users fu ON fu.id = ct.from_user_id
		LEFT JOIN users tu ON tu.id = ct.to_user_id
		WHERE cti.card_id = $1
		ORDER BY ct.created_at DESC
		LIMIT 30`, cardID); err == nil {
		for trRows.Next() {
			var st, fName, tName string
			var fID, tID int64
			var ts time.Time
			if err := trRows.Scan(&st, &fID, &fName, &tID, &tName, &ts); err == nil {
				events = append(events, service.AdminRewardCardEvent{
					Kind:      "transfer",
					Status:    st,
					Summary:   fmt.Sprintf("好友赠送 (%s)", st),
					ActorID:   fID,
					ActorName: fName,
					PeerID:    tID,
					PeerName:  tName,
					CreatedAt: ts,
				})
			}
		}
		_ = trRows.Close()
	}

	sort.Slice(events, func(i, j int) bool {
		return events[i].CreatedAt.After(events[j].CreatedAt)
	})

	return &service.AdminRewardCardLedgerDetail{
		Card:         &card,
		Ledgers:      ledgers,
		TotalLedgers: totalLedgers,
		Events:       events,
	}, nil
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
