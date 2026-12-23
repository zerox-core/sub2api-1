package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
)

func (r *portalEcosystemRepository) ListMarketBroadcasts(ctx context.Context, limit int) ([]service.MarketBroadcast, error) {
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	rows, err := r.db.QueryContext(ctx, `
		SELECT
			c.id,
			COALESCE(NULLIF(c.source, ''), 'admin_grant') AS source,
			COALESCE(c.card_code, ''),
			COALESCE(c.sku_code, ''),
			COALESCE(c.title, ''),
			COALESCE(c.display_label, ''),
			COALESCE(c.theme, ''),
			COALESCE(c.total_units, 0),
			c.max_covered_cost, COALESCE(c.used_covered_cost, 0),
			COALESCE(c.created_by, 0),
			COALESCE(a.username, ''),
			COALESCE(a.email, ''),
			c.user_id,
			COALESCE(u.username, ''),
			COALESCE(u.email, ''),
			c.created_at
		FROM user_model_token_cards c
		LEFT JOIN users u ON u.id = c.user_id
		LEFT JOIN users a ON a.id = c.created_by
		WHERE COALESCE(NULLIF(c.source, ''), 'admin_grant') IN ('admin_grant', 'gacha_draw')
		  AND c.card_code IS NOT NULL AND c.card_code <> ''
		ORDER BY c.created_at DESC, c.id DESC
		LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]service.MarketBroadcast, 0, limit)
	for rows.Next() {
		var (
			item      service.MarketBroadcast
			actorID   int64
			actorName string
			actorMail string
			recipID   int64
			recipName string
			recipMail string
		)
		if err := rows.Scan(
			&item.CardID,
			&item.EventType,
			&item.CardCode,
			&item.SKUCode,
			&item.Title,
			&item.DisplayLabel,
			&item.Theme,
			&item.TotalUnits,
			&item.MaxCoveredCost, &item.UsedCoveredCost,
			&actorID,
			&actorName,
			&actorMail,
			&recipID,
			&recipName,
			&recipMail,
			&item.CreatedAt,
		); err != nil {
			return nil, err
		}
		item.ID = item.CardID
		if item.EventType == "gacha_draw" {
			item.ActorName = "星河抽卡机"
		} else {
			item.ActorName = service.MaskPublicIdentity(actorName, actorMail, actorID)
		}
		item.RecipientName = service.MaskPublicIdentity(recipName, recipMail, recipID)
		out = append(out, item)
	}
	return out, rows.Err()
}

func (r *portalEcosystemRepository) GetCardProvenance(ctx context.Context, codeOrID string) (*service.CardProvenance, error) {
	cleaned := strings.TrimSpace(codeOrID)
	if cleaned == "" {
		return nil, service.ErrPortalInvalidInput
	}
	var numericID int64
	if parsed, err := strconv.ParseInt(cleaned, 10, 64); err == nil && parsed > 0 {
		numericID = parsed
	}

	var (
		out       service.CardProvenance
		issuerID  int64
		issuerNm  string
		issuerEm  string
		recipID   int64
		recipNm   string
		recipEm   string
		claimedAt sql.NullTime
		expiresAt sql.NullTime
	)

	err := r.db.QueryRowContext(ctx, `
		SELECT
			c.id,
			COALESCE(c.card_code, ''),
			COALESCE(c.sku_code, ''),
			COALESCE(c.title, ''),
			COALESCE(c.display_label, ''),
			COALESCE(c.theme, ''),
			COALESCE(c.total_units, 0),
			c.max_covered_cost, COALESCE(c.used_covered_cost, 0),
			COALESCE(c.status, ''),
			COALESCE(NULLIF(c.source, ''), 'admin_grant'),
			COALESCE(c.created_by, 0),
			COALESCE(a.username, ''),
			COALESCE(a.email, ''),
			c.user_id,
			COALESCE(u.username, ''),
			COALESCE(u.email, ''),
			c.claimed_at,
			c.expires_at,
			c.created_at
		FROM user_model_token_cards c
		LEFT JOIN users u ON u.id = c.user_id
		LEFT JOIN users a ON a.id = c.created_by
		WHERE LOWER(COALESCE(c.card_code, '')) = LOWER($1)
		   OR ($2 > 0 AND c.id = $2)
		ORDER BY CASE WHEN LOWER(COALESCE(c.card_code, '')) = LOWER($1) THEN 0 ELSE 1 END
		LIMIT 1`, cleaned, numericID).Scan(
		&out.CardID,
		&out.CardCode,
		&out.SKUCode,
		&out.Title,
		&out.DisplayLabel,
		&out.Theme,
		&out.TotalUnits,
		&out.MaxCoveredCost, &out.UsedCoveredCost,
		&out.Status,
		&out.Source,
		&issuerID,
		&issuerNm,
		&issuerEm,
		&recipID,
		&recipNm,
		&recipEm,
		&claimedAt,
		&expiresAt,
		&out.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, service.ErrPortalNotFound
	}
	if err != nil {
		return nil, err
	}

	if expiresAt.Valid {
		t := expiresAt.Time
		out.ExpiresAt = &t
	}
	if out.Source == "gacha_draw" {
		out.IssuerName = "星河抽卡机"
	} else {
		out.IssuerName = service.MaskPublicIdentity(issuerNm, issuerEm, issuerID)
	}
	out.RecipientName = service.MaskPublicIdentity(recipNm, recipEm, recipID)

	events := make([]service.CardProvenanceEvent, 0, 8)
	issueDetail := fmt.Sprintf("管理员发放 %s（%s）", out.Title, out.SKUCode)
	if out.Source == "gacha_draw" {
		issueDetail = fmt.Sprintf("抽卡机开出 %s（%s）", out.Title, out.SKUCode)
	}
	events = append(events, service.CardProvenanceEvent{
		EventType: "issued",
		Actor:     out.IssuerName,
		Target:    out.RecipientName,
		Detail:    issueDetail,
		CreatedAt: out.CreatedAt,
	})

	// Listed events (for this single card only)
	lRows, err := r.db.QueryContext(ctx, `
		SELECT
			l.seller_id, COALESCE(u.username, ''), COALESCE(u.email, ''),
			l.price_cents, l.status, l.created_at
		FROM market_listings l
		LEFT JOIN users u ON u.id = l.seller_id
		WHERE l.card_id = $1
		ORDER BY l.created_at ASC
		LIMIT 20`, out.CardID)
	if err == nil {
		defer lRows.Close()
		for lRows.Next() {
			var (
				sid   int64
				snm   string
				sem   string
				price int64
				st    string
				ts    time.Time
			)
			if scanErr := lRows.Scan(&sid, &snm, &sem, &price, &st, &ts); scanErr == nil {
				detail := fmt.Sprintf("挂单出售 $%.2f（%s）", float64(price)/100.0, st)
				events = append(events, service.CardProvenanceEvent{
					EventType:  "listed",
					Actor:      service.MaskPublicIdentity(snm, sem, sid),
					PriceCents: price,
					Detail:     detail,
					CreatedAt:  ts,
				})
			}
		}
	}

	// Traded events (for this single card only)
	tRows, err := r.db.QueryContext(ctx, `
		SELECT
			t.seller_id, COALESCE(su.username, ''), COALESCE(su.email, ''),
			t.buyer_id, COALESCE(bu.username, ''), COALESCE(bu.email, ''),
			t.price_cents, t.created_at
		FROM market_trades t
		LEFT JOIN users su ON su.id = t.seller_id
		LEFT JOIN users bu ON bu.id = t.buyer_id
		WHERE t.card_id = $1
		ORDER BY t.created_at ASC
		LIMIT 20`, out.CardID)
	if err == nil {
		defer tRows.Close()
		for tRows.Next() {
			var (
				sid, bid int64
				snm, sem string
				bnm, bem string
				price    int64
				ts       time.Time
			)
			if scanErr := tRows.Scan(&sid, &snm, &sem, &bid, &bnm, &bem, &price, &ts); scanErr == nil {
				seller := service.MaskPublicIdentity(snm, sem, sid)
				buyer := service.MaskPublicIdentity(bnm, bem, bid)
				events = append(events, service.CardProvenanceEvent{
					EventType:  "traded",
					Actor:      seller,
					Target:     buyer,
					PriceCents: price,
					Detail:     fmt.Sprintf("市场成交 $%.2f", float64(price)/100.0),
					CreatedAt:  ts,
				})
			}
		}
	}

	if claimedAt.Valid {
		events = append(events, service.CardProvenanceEvent{
			EventType: "activated",
			Actor:     out.RecipientName,
			Detail:    "卡片已拆封激活使用",
			CreatedAt: claimedAt.Time,
		})
	}

	sort.SliceStable(events, func(i, j int) bool {
		return events[i].CreatedAt.Before(events[j].CreatedAt)
	})
	out.Events = events
	return &out, nil
}

func (r *portalEcosystemRepository) DrawGachaCard(
	ctx context.Context,
	userID int64,
	costCents int64,
	entry service.GachaPoolEntry,
	theme, cardCode string,
) (*service.GachaDrawResult, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	var currentPaid float64
	if err := tx.QueryRowContext(ctx, `
		SELECT COALESCE(balance, 0)
		FROM users
		WHERE id = $1
		FOR UPDATE`, userID).Scan(&currentPaid); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, service.ErrPortalNotFound
		}
		return nil, err
	}

	if dollarsToCents(currentPaid) < costCents {
		return nil, service.ErrPortalInsufficientFund
	}

	deltaPaid := centsToDollars(costCents)
	var paidAfter float64
	if err := tx.QueryRowContext(ctx, `
		UPDATE users
		SET balance = COALESCE(balance, 0) - $2,
		    updated_at = NOW()
		WHERE id = $1
		RETURNING COALESCE(balance, 0)`, userID, deltaPaid).Scan(&paidAfter); err != nil {
		return nil, err
	}

	patternsJSON, err := json.Marshal([]string{entry.DisplayLabel})
	if err != nil {
		return nil, err
	}
	platformsJSON := `["openai"]`

	var (
		cardID    int64
		createdAt time.Time
	)
	err = tx.QueryRowContext(ctx, `
		INSERT INTO user_model_token_cards (
			user_id, title, display_label, card_code, sku_code, theme, source,
			model_patterns, platforms, total_units, used_units, reserved_units,
			priority, status, created_by, created_at, updated_at
		) VALUES (
			$1, $2, $3, $4, $5, $6, 'gacha_draw',
			$7::jsonb, $8::jsonb, $9, 0, 0,
			0, 'sealed', NULL, NOW(), NOW()
		)
		RETURNING id, created_at`,
		userID,
		entry.Title,
		entry.DisplayLabel,
		cardCode,
		entry.SKUCode,
		theme,
		string(patternsJSON),
		platformsJSON,
		entry.TotalUnits,
	).Scan(&cardID, &createdAt)
	if err != nil {
		var pqErr *pq.Error
		if errors.As(err, &pqErr) && pqErr.Code == "23505" {
			return nil, service.ErrPortalConflict
		}
		return nil, err
	}

	detail := fmt.Sprintf("抽中 %s（%s / ID: %s）", entry.Title, entry.TierLabel, cardCode)
	if err := appendWalletLedgerTx(
		ctx, tx, userID,
		"gacha_draw",
		"星河抽卡机开箱",
		detail,
		-deltaPaid, 0, 0,
		&cardID,
	); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return &service.GachaDrawResult{
		CardID:       cardID,
		CardCode:     cardCode,
		SKUCode:      entry.SKUCode,
		Title:        entry.Title,
		DisplayLabel: entry.DisplayLabel,
		Theme:        theme,
		TotalUnits:   entry.TotalUnits,
		Tier:         entry.Tier,
		TierLabel:    entry.TierLabel,
		CostCents:    costCents,
		PaidAfter:    paidAfter,
		CreatedAt:    createdAt,
	}, nil
}
