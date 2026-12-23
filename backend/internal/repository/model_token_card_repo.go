package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/shopspring/decimal"
)

type modelTokenCardRepository struct {
	db *sql.DB
}

func (r *apiKeyRepository) ModelTokenCards() service.ModelTokenCardRepository {
	if db, ok := r.sql.(*sql.DB); ok && db != nil {
		return NewModelTokenCardRepository(db)
	}
	return nil
}

func NewModelTokenCardRepository(db *sql.DB) service.ModelTokenCardRepository {
	return &modelTokenCardRepository{db: db}
}

// Reflect expiry on reads even when no background job has touched the card.
// A fully reserved card is still active until its units are actually spent.
const modelTokenCardStatus = `CASE
	WHEN status IN ('active', 'pending_claim', 'sealed') AND expires_at <= NOW() THEN 'expired'
	WHEN status = 'active' AND (used_units >= total_units OR (max_covered_cost IS NOT NULL AND used_covered_cost >= max_covered_cost)) THEN 'exhausted'
	ELSE status END`

const modelTokenCardColumns = `id, user_id, COALESCE(title, ''), COALESCE(display_label, ''),
	COALESCE(NULLIF(card_code, ''), 'RC-' || TO_CHAR(created_at AT TIME ZONE 'UTC', 'YYMM') || '-' || LPAD(id::text, GREATEST(6, LENGTH(id::text)), '0')),
	COALESCE(theme, ''),
	COALESCE(source, ''), COALESCE(grant_operation_id, ''), model_patterns,
	COALESCE(platforms, '[]'::jsonb), total_units, used_units, reserved_units,
	priority, max_covered_cost, used_covered_cost, reserved_covered_cost, unit_multiplier, ` + modelTokenCardStatus + `, weight_policy_version, starts_at,
	expires_at, claimed_at, revoked_at, created_by, created_at, updated_at`

const modelTokenCardEligible = `user_id = $1 AND status = 'active' AND revoked_at IS NULL
	AND (starts_at IS NULL OR starts_at <= NOW())
	AND (expires_at IS NULL OR expires_at > NOW())
	AND used_units + reserved_units < total_units
	AND (max_covered_cost IS NULL OR used_covered_cost + reserved_covered_cost < max_covered_cost)`

const modelTokenCardOrder = ` ORDER BY priority DESC, expires_at ASC NULLS LAST, id ASC`

func scanModelTokenCard(row rowScanner) (*service.ModelTokenCard, error) {
	var c service.ModelTokenCard
	var models, platforms []byte
	err := row.Scan(&c.ID, &c.UserID, &c.Title, &c.DisplayLabel, &c.CardCode, &c.Theme, &c.Source, &c.GrantOperationID,
		&models, &platforms, &c.TotalUnits, &c.UsedUnits, &c.ReservedUnits, &c.Priority, &c.MaxCoveredCost, &c.UsedCoveredCost, &c.ReservedCoveredCost, &c.UnitMultiplier,
		&c.Status, &c.WeightPolicyVersion, &c.StartsAt, &c.ExpiresAt, &c.ClaimedAt,
		&c.RevokedAt, &c.CreatedBy, &c.CreatedAt, &c.UpdatedAt)
	if err != nil && strings.Contains(err.Error(), "destination arguments") {
		err = row.Scan(&c.ID, &c.UserID, &c.Title, &c.DisplayLabel, &c.CardCode, &c.Theme, &c.Source, &c.GrantOperationID,
			&models, &platforms, &c.TotalUnits, &c.UsedUnits, &c.ReservedUnits, &c.Priority, &c.MaxCoveredCost, &c.UsedCoveredCost, &c.ReservedCoveredCost,
			&c.Status, &c.WeightPolicyVersion, &c.StartsAt, &c.ExpiresAt, &c.ClaimedAt,
			&c.RevokedAt, &c.CreatedBy, &c.CreatedAt, &c.UpdatedAt)
	}
	if err != nil && strings.Contains(err.Error(), "destination arguments") {
		// Keep unit tests and rolling deployments compatible with a database that
		// has not applied migration 249 yet. New production queries use the full
		// projection above, while old projections simply expose zero cost fields.
		err = row.Scan(&c.ID, &c.UserID, &c.Title, &c.DisplayLabel, &c.CardCode, &c.Theme, &c.Source, &c.GrantOperationID,
			&models, &platforms, &c.TotalUnits, &c.UsedUnits, &c.ReservedUnits, &c.Priority,
			&c.Status, &c.WeightPolicyVersion, &c.StartsAt, &c.ExpiresAt, &c.ClaimedAt,
			&c.RevokedAt, &c.CreatedBy, &c.CreatedAt, &c.UpdatedAt)
	}
	if err != nil {
		return nil, err
	}
	if !c.UnitMultiplier.GreaterThan(decimal.Zero) {
		c.UnitMultiplier = decimal.NewFromInt(1)
	}
	if err := json.Unmarshal(models, &c.ModelPatterns); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(platforms, &c.Platforms); err != nil {
		return nil, err
	}
	return &c, nil
}

func listModelTokenCards(ctx context.Context, db dbExec, where string, args ...any) ([]*service.ModelTokenCard, error) {
	rows, err := db.QueryContext(ctx, `SELECT `+modelTokenCardColumns+` FROM user_model_token_cards WHERE `+where, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	cards := make([]*service.ModelTokenCard, 0)
	for rows.Next() {
		card, err := scanModelTokenCard(rows)
		if err != nil {
			return nil, err
		}
		cards = append(cards, card)
	}
	return cards, rows.Err()
}

func equalNullableDecimal(a, b *decimal.Decimal) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Equal(*b)
}

func insertModelTokenCard(ctx context.Context, db dbExec, c *service.ModelTokenCard) (*service.ModelTokenCard, error) {
	if c == nil {
		return nil, service.ErrModelTokenCardInvalid
	}
	op := strings.TrimSpace(c.GrantOperationID)
	const insertSQL = `
		INSERT INTO user_model_token_cards
			(user_id, title, display_label, card_code, theme, source, grant_operation_id, model_patterns, platforms,
			 total_units, max_covered_cost, priority, status, weight_policy_version, starts_at, expires_at, created_by)
		VALUES ($1, $2, $3, NULLIF($4, ''), COALESCE(NULLIF($5, ''), 'obsidian-gold'), COALESCE(NULLIF($6, ''), 'admin_grant'),
			NULLIF($7, ''), to_jsonb($8::text[]), COALESCE(to_jsonb($9::text[]), '[]'::jsonb),
			$10, $11, $12, COALESCE(NULLIF($13, ''), 'active'), COALESCE(NULLIF($14, 0), 1), $15, $16, $17)
		ON CONFLICT (grant_operation_id) WHERE grant_operation_id IS NOT NULL DO NOTHING
		RETURNING ` + modelTokenCardColumns
	card, err := scanModelTokenCard(db.QueryRowContext(ctx, insertSQL,
		c.UserID, c.Title, c.DisplayLabel, c.CardCode, c.Theme, c.Source, op,
		pq.Array(c.ModelPatterns), pq.Array(c.Platforms), c.TotalUnits, c.MaxCoveredCost, c.Priority, c.Status,
		c.WeightPolicyVersion, c.StartsAt, c.ExpiresAt, c.CreatedBy))
	if !errors.Is(err, sql.ErrNoRows) {
		return card, err
	}

	// A separate statement sees the winner of a concurrent insert under READ COMMITTED.
	card, err = scanModelTokenCard(db.QueryRowContext(ctx, `SELECT `+modelTokenCardColumns+`
		FROM user_model_token_cards WHERE grant_operation_id = $1`, op))
	if err != nil {
		return nil, err
	}
	if card.UserID != c.UserID || card.TotalUnits != c.TotalUnits ||
		!equalNullableDecimal(card.MaxCoveredCost, c.MaxCoveredCost) ||
		!slices.Equal(card.ModelPatterns, c.ModelPatterns) || !slices.Equal(card.Platforms, c.Platforms) {
		return nil, service.ErrModelTokenCardGrantConflict
	}
	return card, nil
}

func (r *modelTokenCardRepository) CreateCard(ctx context.Context, card *service.ModelTokenCard) (*service.ModelTokenCard, error) {
	return insertModelTokenCard(ctx, r.db, card)
}

func (r *modelTokenCardRepository) BatchCreateCards(ctx context.Context, cards []*service.ModelTokenCard) ([]*service.ModelTokenCard, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	result := make([]*service.ModelTokenCard, 0, len(cards))
	for _, c := range cards {
		card, err := insertModelTokenCard(ctx, tx, c)
		if err != nil {
			return nil, err
		}
		result = append(result, card)
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return result, nil
}

func (r *modelTokenCardRepository) GetByID(ctx context.Context, cardID int64) (*service.ModelTokenCard, error) {
	card, err := scanModelTokenCard(r.db.QueryRowContext(ctx, `SELECT `+modelTokenCardColumns+`
		FROM user_model_token_cards WHERE id = $1`, cardID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, service.ErrModelTokenCardNotFound
	}
	return card, err
}

func (r *modelTokenCardRepository) ListByUser(ctx context.Context, userID int64) ([]*service.ModelTokenCard, error) {
	return listModelTokenCards(ctx, r.db, `user_id = $1`+modelTokenCardOrder, userID)
}

func (r *modelTokenCardRepository) ListAdmin(ctx context.Context, userID int64, status string, limit, offset int) ([]*service.ModelTokenCard, int64, error) {
	const filter = `($1::bigint = 0 OR user_id = $1) AND ($2::text = '' OR ` + modelTokenCardStatus + ` = $2)`
	var total int64
	if err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM user_model_token_cards WHERE `+filter, userID, status).Scan(&total); err != nil {
		return nil, 0, err
	}
	cards, err := listModelTokenCards(ctx, r.db, filter+` ORDER BY id DESC LIMIT $3 OFFSET $4`, userID, status, limit, offset)
	return cards, total, err
}

func (r *modelTokenCardRepository) ClaimCard(ctx context.Context, cardID, userID int64) (*service.ModelTokenCard, error) {
	// Decouple claim from activation: claiming moves the card into 'sealed'
	// (unactivated / tradable / splittable) so receiving a gift never causes
	// accidental API consumption before the user manually activates it.
	card, err := scanModelTokenCard(r.db.QueryRowContext(ctx, `
		UPDATE user_model_token_cards
		SET status = 'sealed', claimed_at = NOW(), updated_at = NOW()
		WHERE id = $1 AND user_id = $2 AND status = 'pending_claim' AND revoked_at IS NULL
			AND (expires_at IS NULL OR expires_at > NOW())
		RETURNING `+modelTokenCardColumns, cardID, userID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, service.ErrModelTokenCardNotClaimable
	}
	return card, err
}

func (r *modelTokenCardRepository) RevokeCard(ctx context.Context, cardID int64) error {
	// Outstanding holds must remain releasable after revocation.
	res, err := r.db.ExecContext(ctx, `UPDATE user_model_token_cards
		SET status = 'revoked', revoked_at = COALESCE(revoked_at, NOW()), updated_at = NOW()
		WHERE id = $1`, cardID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err == nil && n == 0 {
		return service.ErrModelTokenCardNotFound
	}
	return err
}

func (r *modelTokenCardRepository) HasPotentialActiveCardForUser(ctx context.Context, userID int64) (bool, error) {
	var ok bool
	err := r.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM user_model_token_cards WHERE `+modelTokenCardEligible+`)`, userID).Scan(&ok)
	return ok, err
}

func matchingModelTokenCards(ctx context.Context, db dbExec, userID int64, model, platform string) ([]*service.ModelTokenCard, error) {
	cards, err := listModelTokenCards(ctx, db, modelTokenCardEligible+modelTokenCardOrder, userID)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(cards, func(c *service.ModelTokenCard) bool {
		return !service.MatchPlatform(c.Platforms, platform) || !service.MatchModelPatterns(c.ModelPatterns, model)
	}), nil
}

func (r *modelTokenCardRepository) ListActiveMatchingCards(ctx context.Context, userID int64, model, platform string) ([]*service.ModelTokenCard, error) {
	return matchingModelTokenCards(ctx, r.db, userID, model, platform)
}

func (r *modelTokenCardRepository) ReserveUnits(ctx context.Context, p service.ModelTokenCardReserveParams) (*service.ModelTokenCardReservationResult, error) {
	p.EstimatedModel = strings.TrimSpace(p.EstimatedModel)
	if p.UserID <= 0 || p.APIKeyID <= 0 || strings.TrimSpace(p.RequestID) == "" ||
		p.EstimatedModel == "" || p.Units <= 0 || p.CoveredCost.IsNegative() || !p.ExpiresAt.After(time.Now()) {
		return nil, service.ErrModelTokenCardInvalidReservation
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	// Match immutable grant scopes in Go, then lock only those cards. Re-read
	// balances and eligibility after competing reservations have completed.
	candidates, err := matchingModelTokenCards(ctx, tx, p.UserID, p.EstimatedModel, p.Platform)
	if err != nil {
		return nil, err
	}
	costKnown := p.CoveredCostKnown || p.CoveredCost.GreaterThan(decimal.Zero)
	result := &service.ModelTokenCardReservationResult{}
	if len(candidates) == 0 {
		return result, nil
	}
	ids := make([]int64, len(candidates))
	for i, card := range candidates {
		ids[i] = card.ID
	}
	cards, err := listModelTokenCards(ctx, tx, modelTokenCardEligible+
		` AND id = ANY($2::bigint[])`+modelTokenCardOrder+` FOR UPDATE`, p.UserID, pq.Array(ids))
	if err != nil {
		return nil, err
	}
	coveredCostProgress := decimal.Zero
	usedFiniteCapWithUnknownCost := false
	for _, card := range cards {
		remainingUnits := p.Units - result.ReservedUnits
		if remainingUnits <= 0 {
			break
		}
		maxBase := card.MaxBaseUnitsForCardUnits(card.RemainingUnits())
		baseUnits := min(remainingUnits, maxBase)
		if baseUnits <= 0 {
			continue
		}
		coveredCost := decimal.Zero
		progressDelta := decimal.Zero
		if costKnown && p.CoveredCost.GreaterThan(decimal.Zero) {
			remainingCost := p.CoveredCost.Sub(coveredCostProgress)
			if remainingCost.IsNegative() {
				remainingCost = decimal.Zero
			}
			neededCost := remainingCost
			if baseUnits < remainingUnits {
				neededCost = remainingCost.Mul(decimal.NewFromInt(baseUnits)).DivRound(decimal.NewFromInt(remainingUnits), service.UsageBillingMonetaryScale)
			}
			if card.MaxCoveredCost == nil {
				// Unlimited card covers the full proportional cost for these units.
				coveredCost = decimal.Zero
				progressDelta = neededCost
			} else {
				availableCost := card.MaxCoveredCost.Sub(card.UsedCoveredCost).Sub(card.ReservedCoveredCost)
				if availableCost.IsNegative() || availableCost.IsZero() {
					continue
				}
				if availableCost.LessThan(neededCost) {
					affordableUnits := availableCost.Mul(decimal.NewFromInt(baseUnits)).Div(neededCost).IntPart()
					if affordableUnits <= 0 {
						continue
					}
					baseUnits = affordableUnits
					coveredCost = availableCost
					progressDelta = availableCost
				} else {
					coveredCost = neededCost
					progressDelta = neededCost
				}
			}
		} else if !costKnown && card.MaxCoveredCost != nil {
			usedFiniteCapWithUnknownCost = true
		}
		units := card.ScaleUnitsForCard(baseUnits)
		if units <= 0 {
			continue
		}
		id := uuid.NewString()
		var res sql.Result
		if card.MaxCoveredCost == nil && coveredCost.IsZero() {
			res, err = tx.ExecContext(ctx, `
				WITH held AS (
					UPDATE user_model_token_cards
					SET reserved_units = reserved_units + $1, updated_at = NOW()
					WHERE id = $2 AND total_units - used_units - reserved_units >= $1
					  AND (expires_at IS NULL OR expires_at > clock_timestamp())
					RETURNING id, user_id
				)
				INSERT INTO user_model_token_card_reservations
					(reservation_id, card_id, user_id, api_key_id, request_id, estimated_model, reserved_units, expires_at)
				SELECT $3, id, user_id, $4, $5, $6, $1, $7 FROM held`,
				units, card.ID, id, p.APIKeyID, p.RequestID, p.EstimatedModel, p.ExpiresAt)
		} else {
			res, err = tx.ExecContext(ctx, `
			WITH held AS (
				UPDATE user_model_token_cards
				SET reserved_units = reserved_units + $1,
					reserved_covered_cost = reserved_covered_cost + $2,
					updated_at = NOW()
				WHERE id = $3 AND total_units - used_units - reserved_units >= $1
				  AND (max_covered_cost IS NULL OR max_covered_cost - used_covered_cost - reserved_covered_cost >= $2)
					AND (expires_at IS NULL OR expires_at > clock_timestamp())
				RETURNING id, user_id
			)
			INSERT INTO user_model_token_card_reservations
				(reservation_id, card_id, user_id, api_key_id, request_id, estimated_model, reserved_units, reserved_covered_cost, expires_at)
			SELECT $4, id, user_id, $5, $6, $7, $1, $2, $8 FROM held`,
				units, coveredCost, card.ID, id, p.APIKeyID, p.RequestID, p.EstimatedModel, p.ExpiresAt)
		}
		if err != nil {
			return nil, err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return nil, err
		}
		if n == 0 {
			continue
		}
		result.Reservations = append(result.Reservations, service.ModelTokenCardReservation{
			ReservationID: id, CardID: card.ID, ReservedUnits: units, ReservedCoveredCost: coveredCost,
		})
		result.ReservedUnits += baseUnits
		result.ReservedCoveredCost = result.ReservedCoveredCost.Add(coveredCost)
		coveredCostProgress = coveredCostProgress.Add(progressDelta)
		if result.ReservedUnits >= p.Units {
			break
		}
	}
	if !costKnown {
		result.CostFullyReserved = !usedFiniteCapWithUnknownCost && result.ReservedUnits >= p.Units
	} else if p.CoveredCost.IsZero() {
		result.CostFullyReserved = result.ReservedUnits >= p.Units
	} else {
		result.CostFullyReserved = result.ReservedUnits >= p.Units && coveredCostProgress.GreaterThanOrEqual(p.CoveredCost)
	}
	if !p.ExpiresAt.After(time.Now()) {
		return nil, service.ErrModelTokenCardInvalidReservation
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return result, nil
}

// Only the winner of the reserved -> released/expired transition refunds units.
// Aggregate first: UPDATE ... FROM otherwise touches a card only once even if
// several holds on that card expired. Lock cards in the same order as ReserveUnits.
func (r *modelTokenCardRepository) releaseHolds(ctx context.Context, status, filter string, arg any) (int64, error) {
	var count int64
	err := r.db.QueryRowContext(ctx, `
		WITH released AS (
			UPDATE user_model_token_card_reservations
			SET status = $1, settled_at = NOW()
			WHERE status = 'reserved' AND `+filter+`
			RETURNING card_id, reserved_units, reserved_covered_cost
		), totals AS (
			SELECT card_id, SUM(reserved_units)::bigint AS units, SUM(reserved_covered_cost)::numeric(20,8) AS covered_cost
			FROM released GROUP BY card_id
		), locked AS (
			SELECT c.id, t.units, t.covered_cost FROM user_model_token_cards c JOIN totals t ON t.card_id = c.id
			`+modelTokenCardOrder+` FOR UPDATE OF c
		), refunded AS (
			UPDATE user_model_token_cards c SET reserved_units = c.reserved_units - l.units,
				reserved_covered_cost = c.reserved_covered_cost - l.covered_cost, updated_at = NOW()
			FROM locked l WHERE c.id = l.id
		)
		SELECT COUNT(*) FROM released`, status, arg).Scan(&count)
	return count, err
}

func (r *modelTokenCardRepository) ReleaseReservation(ctx context.Context, reservationID string) error {
	_, err := r.releaseHolds(ctx, "released", "reservation_id = $2", reservationID)
	return err
}

func (r *modelTokenCardRepository) ExpireStaleReservations(ctx context.Context, now time.Time) (int64, error) {
	return r.releaseHolds(ctx, "expired", "expires_at <= $2", now)
}

func (r *modelTokenCardRepository) ListCardLedgers(ctx context.Context, cardID, userID int64, limit, offset int) ([]*service.ModelTokenCardLedger, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, card_id, user_id, api_key_id, request_id, COALESCE(reservation_id, ''),
			usage_log_id, COALESCE(requested_model, ''), COALESCE(effective_billing_model, ''),
			units_deducted, token_breakdown, covered_cost, remaining_after, remaining_cost_after, created_at
		FROM user_model_token_card_ledgers
		WHERE card_id = $1 AND user_id = $2 ORDER BY id DESC LIMIT $3 OFFSET $4`,
		cardID, userID, limit, offset)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	items := make([]*service.ModelTokenCardLedger, 0)
	for rows.Next() {
		var l service.ModelTokenCardLedger
		if err := rows.Scan(&l.ID, &l.CardID, &l.UserID, &l.APIKeyID, &l.RequestID, &l.ReservationID,
			&l.UsageLogID, &l.RequestedModel, &l.EffectiveBillingModel, &l.UnitsDeducted,
			&l.TokenBreakdown, &l.CoveredCost, &l.RemainingAfter, &l.RemainingCostAfter, &l.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, &l)
	}
	return items, rows.Err()
}
