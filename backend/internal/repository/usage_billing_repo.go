package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
	"github.com/shopspring/decimal"
)

type usageBillingRepository struct {
	db *sql.DB
}

func NewUsageBillingRepository(_ *dbent.Client, sqlDB *sql.DB) service.UsageBillingRepository {
	return &usageBillingRepository{db: sqlDB}
}

func (r *usageBillingRepository) Apply(ctx context.Context, cmd *service.UsageBillingCommand) (_ *service.UsageBillingApplyResult, err error) {
	if cmd == nil {
		return &service.UsageBillingApplyResult{}, nil
	}
	if r == nil || r.db == nil {
		return nil, errors.New("usage billing repository db is nil")
	}

	cmd.Normalize()
	if cmd.RequestID == "" {
		return nil, service.ErrUsageBillingRequestIDRequired
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() {
		if tx != nil {
			_ = tx.Rollback()
		}
	}()

	applied, err := r.claimUsageBillingKey(ctx, tx, cmd)
	if err != nil {
		return nil, err
	}
	if !applied {
		return &service.UsageBillingApplyResult{Applied: false}, nil
	}

	result := &service.UsageBillingApplyResult{Applied: true}
	// Keep the original gross command intact for retries, including retries
	// after an ambiguous Commit. Only the local copy carries residual charges.
	effects := *cmd
	if cmd.RewardHold != nil {
		if err := settleModelTokenCards(ctx, tx, &effects, result); err != nil {
			return nil, err
		}
	}
	result.SubscriptionCharged = effects.SubscriptionCost
	result.BalanceCharged = effects.BalanceCost
	if err := r.applyUsageBillingEffects(ctx, tx, &effects, result); err != nil {
		return nil, err
	}
	if cmd.RewardHold != nil && cmd.RewardLog != nil {
		log := *cmd.RewardLog
		if log.UserID != cmd.UserID || log.APIKeyID != cmd.APIKeyID || log.RequestID != cmd.RequestID {
			return nil, service.ErrModelTokenCardInvalidReservation
		}
		log.GrossActualCost = cmd.GrossActualCost
		log.EffectiveBillingModel = cmd.EffectiveBillingModel
		log.SetRewardSettlement(result)
		if _, err := (&usageLogRepository{}).createSingle(ctx, tx, &log); err != nil {
			return nil, err
		}
		if err := updateUsageBillingDetails(ctx, tx, &log); err != nil {
			return nil, err
		}
		result.RewardLogPersisted = true
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	tx = nil
	return result, nil
}

// Lock reservations before cards, just like the expiry/release path. Never
// trust a caller's order, amount, ownership, or estimated model.
func settleModelTokenCards(ctx context.Context, tx *sql.Tx, cmd *service.UsageBillingCommand, result *service.UsageBillingApplyResult) error {
	h := cmd.RewardHold
	invalid := service.ErrModelTokenCardInvalidReservation
	if h.RequestID != cmd.RequestID || len(h.Reservations) == 0 || cmd.GrossActualCost < 0 ||
		cmd.BalanceCost+cmd.SubscriptionCost != cmd.GrossActualCost || (cmd.SubscriptionCost > 0 && (cmd.SubscriptionID == nil || cmd.BalanceCost > 0)) {
		return invalid
	}
	ids := make([]string, 0, len(h.Reservations))
	byCard := make(map[int64]service.ModelTokenCardReservation, len(h.Reservations))
	for _, hold := range h.Reservations {
		if hold.ReservedUnits <= 0 || hold.ReservationID == "" || byCard[hold.CardID].ReservationID != "" {
			return invalid
		}
		ids = append(ids, hold.ReservationID)
		byCard[hold.CardID] = hold
	}
	rows, err := tx.QueryContext(ctx, `SELECT reservation_id,card_id,reserved_units,reserved_covered_cost
		FROM user_model_token_card_reservations
		WHERE reservation_id=ANY($1::text[]) AND user_id=$2 AND api_key_id=$3 AND request_id=$4
		AND estimated_model=$5 AND status='reserved' AND expires_at>NOW()
		ORDER BY id FOR UPDATE`, pq.Array(ids), cmd.UserID, cmd.APIKeyID, cmd.RequestID, h.EstimatedModel)
	if err != nil {
		return err
	}
	cardIDs := make([]int64, 0, len(ids))
	reservationColumns, _ := rows.Columns()
	legacyReservationSchema := len(reservationColumns) < 4
	for rows.Next() {
		var hold service.ModelTokenCardReservation
		var scanErr error
		if len(reservationColumns) >= 4 {
			scanErr = rows.Scan(&hold.ReservationID, &hold.CardID, &hold.ReservedUnits, &hold.ReservedCoveredCost)
		} else {
			scanErr = rows.Scan(&hold.ReservationID, &hold.CardID, &hold.ReservedUnits)
		}
		if scanErr != nil {
			_ = rows.Close()
			return scanErr
		}
		wanted := byCard[hold.CardID]
		if wanted.ReservationID != hold.ReservationID || wanted.ReservedUnits != hold.ReservedUnits || !wanted.ReservedCoveredCost.Equal(hold.ReservedCoveredCost) {
			_ = rows.Close()
			return invalid
		}
		cardIDs = append(cardIDs, hold.CardID)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	_ = rows.Close()
	if len(cardIDs) != len(ids) {
		return invalid
	}
	// Lock held cards and all currently active cards for this user together in
	// the deterministic card order. Scope matching for non-held cards is done
	// after the lock so no second card query can invert lock order.
	cards, err := listModelTokenCards(ctx, tx, "user_id=$1 AND (id=ANY($2::bigint[]) OR (status='active' AND revoked_at IS NULL AND (starts_at IS NULL OR starts_at <= NOW()) AND (expires_at IS NULL OR expires_at > NOW())))"+modelTokenCardOrder+" FOR UPDATE", cmd.UserID, pq.Array(cardIDs))
	if err != nil {
		return err
	}
	if len(cards) < len(ids) {
		return invalid
	}
	total := cmd.RewardUnits()
	totalCost := cmd.RewardCostDecimal(total)
	grossCost := decimal.NewFromFloat(cmd.GrossActualCost).Round(service.UsageBillingMonetaryScale)
	coveredTotal := decimal.Zero
	baseUnitsCovered := int64(0)
	now := time.Now()
	for _, card := range cards {
		hold, held := byCard[card.ID]
		isCardActive := card.Status == service.ModelTokenCardStatusActive &&
			card.RevokedAt == nil &&
			(card.StartsAt == nil || !card.StartsAt.After(now)) &&
			(card.ExpiresAt == nil || card.ExpiresAt.After(now))
		if !held && (!isCardActive ||
			!service.MatchPlatform(card.Platforms, h.Platform) || !service.MatchModelPatterns(card.ModelPatterns, cmd.EffectiveBillingModel)) {
			continue
		}
		if held && (card.ReservedUnits < hold.ReservedUnits || card.ReservedCoveredCost.LessThan(hold.ReservedCoveredCost)) {
			return invalid
		}
		remainingUnits := total - baseUnitsCovered
		reservedUnits, reservedCost := int64(0), decimal.Zero
		reservationID := ""
		if held {
			reservedUnits, reservedCost, reservationID = hold.ReservedUnits, hold.ReservedCoveredCost, hold.ReservationID
		}
		if held && (!service.MatchPlatform(card.Platforms, h.Platform) || !service.MatchModelPatterns(card.ModelPatterns, cmd.EffectiveBillingModel)) {
			if err := settleReservation(ctx, tx, hold, "released", 0, decimal.Zero, legacyReservationSchema); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE user_model_token_cards SET reserved_units=reserved_units-$2,reserved_covered_cost=reserved_covered_cost-$3,updated_at=NOW() WHERE id=$1 AND reserved_units >= $2 AND reserved_covered_cost >= $3`, card.ID, reservedUnits, reservedCost); err != nil {
				return err
			}
			continue
		}
		availableUnits := reservedUnits
		if isCardActive {
			availableUnits = card.RemainingUnits() + reservedUnits
		}
		maxBaseFromCard := card.MaxBaseUnitsForCardUnits(availableUnits)
		if remainingUnits <= 0 || maxBaseFromCard <= 0 {
			if held {
				if err := settleReservation(ctx, tx, hold, "released", 0, decimal.Zero, legacyReservationSchema); err != nil {
					return err
				}
				if _, err := tx.ExecContext(ctx, `UPDATE user_model_token_cards SET reserved_units=reserved_units-$2,reserved_covered_cost=reserved_covered_cost-$3,updated_at=NOW() WHERE id=$1 AND reserved_units >= $2 AND reserved_covered_cost >= $3`, card.ID, reservedUnits, reservedCost); err != nil {
					return err
				}
			}
			continue
		}
		availableCost := totalCost.Sub(coveredTotal)
		if availableCost.IsNegative() {
			availableCost = decimal.Zero
		}
		finiteCost := card.MaxCoveredCost != nil
		if finiteCost {
			if isCardActive {
				availableCost = card.MaxCoveredCost.Sub(card.UsedCoveredCost).Sub(card.ReservedCoveredCost).Add(reservedCost)
			} else {
				// Expired or revoked cards may only honor the cost already reserved by this hold.
				maxUsable := card.MaxCoveredCost.Sub(card.UsedCoveredCost)
				if reservedCost.LessThan(maxUsable) {
					availableCost = reservedCost
				} else {
					availableCost = maxUsable
				}
			}
			if availableCost.IsNegative() {
				availableCost = decimal.Zero
			}
		}
		baseUsed, covered := allocateRewardCardCoverage(cmd, baseUnitsCovered, min(maxBaseFromCard, remainingUnits), availableCost, finiteCost)
		used := card.ScaleUnitsForCard(baseUsed)
		if isCardActive && baseUsed > 0 && baseUsed == maxBaseFromCard && maxBaseFromCard < remainingUnits && availableUnits-used > 0 && availableUnits-used < card.ScaleUnitsForCard(1) {
			used = availableUnits
		}
		status := "released"
		if used > 0 || covered.GreaterThan(decimal.Zero) {
			status = "settled"
		}
		if held {
			if err := settleReservation(ctx, tx, hold, status, used, covered, legacyReservationSchema); err != nil {
				return err
			}
		}
		var remaining int64
		var remainingCost *decimal.Decimal
		var updateErr error
		if legacyReservationSchema {
			updateErr = tx.QueryRowContext(ctx, `UPDATE user_model_token_cards SET
				reserved_units=reserved_units-$2,used_units=used_units+$3,
				status=CASE WHEN used_units+$3>=total_units AND status='active' THEN 'exhausted' ELSE status END,
				updated_at=NOW() WHERE id=$1 AND reserved_units >= $2
				RETURNING total_units-used_units-reserved_units`, card.ID, reservedUnits, used).Scan(&remaining)
		} else {
			updateErr = tx.QueryRowContext(ctx, `UPDATE user_model_token_cards SET
			reserved_units=reserved_units-$2,reserved_covered_cost=reserved_covered_cost-$3,
			used_units=used_units+$4,used_covered_cost=used_covered_cost+$5,
			status=CASE WHEN status='active' AND (used_units+$4>=total_units OR (max_covered_cost IS NOT NULL AND used_covered_cost+$5>=max_covered_cost)) THEN 'exhausted' ELSE status END,
			updated_at=NOW() WHERE id=$1 AND reserved_units >= $2 AND reserved_covered_cost >= $3
			RETURNING total_units-used_units-reserved_units, CASE WHEN max_covered_cost IS NULL THEN NULL ELSE max_covered_cost-used_covered_cost-reserved_covered_cost END`, card.ID, reservedUnits, reservedCost, used, covered).Scan(&remaining, &remainingCost)
		}
		if updateErr != nil {
			return updateErr
		}
		if used == 0 && covered.IsZero() {
			continue
		}
		breakdown, _ := json.Marshal(map[string]int64{"input_tokens": int64(cmd.InputTokens), "output_tokens": int64(cmd.OutputTokens),
			"cache_creation_tokens": int64(cmd.CacheCreationTokens), "cache_read_tokens": int64(cmd.CacheReadTokens),
			"offset_units": baseUnitsCovered, "covered_units": used})
		baseUnitsCovered += baseUsed
		result.RewardUnitsUsed += used
		coveredTotal = coveredTotal.Add(covered).Round(service.UsageBillingMonetaryScale)
		result.RewardCoveredCost = coveredTotal.InexactFloat64()
		requested := cmd.Model
		if cmd.RewardLog != nil && cmd.RewardLog.RequestedModel != "" {
			requested = cmd.RewardLog.RequestedModel
		}
		var ledgerErr error
		if legacyReservationSchema {
			_, ledgerErr = tx.ExecContext(ctx, `INSERT INTO user_model_token_card_ledgers
				(card_id,user_id,api_key_id,request_id,reservation_id,requested_model,effective_billing_model,
				units_deducted,token_breakdown,covered_cost,remaining_after)
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9::jsonb,$10,$11)`, card.ID, cmd.UserID, cmd.APIKeyID, cmd.RequestID, reservationID,
				requested, cmd.EffectiveBillingModel, used, string(breakdown), covered.InexactFloat64(), remaining)
		} else {
			_, ledgerErr = tx.ExecContext(ctx, `INSERT INTO user_model_token_card_ledgers
			(card_id,user_id,api_key_id,request_id,reservation_id,requested_model,effective_billing_model,
			units_deducted,token_breakdown,covered_cost,remaining_after,remaining_cost_after)
			VALUES ($1,$2,$3,$4,NULLIF($5,''),$6,$7,$8,$9::jsonb,$10,$11,$12)`, card.ID, cmd.UserID, cmd.APIKeyID, cmd.RequestID, reservationID,
				requested, cmd.EffectiveBillingModel, used, string(breakdown), covered, remaining, remainingCost)
		}
		if ledgerErr != nil {
			return ledgerErr
		}
	}
	residualDec := grossCost.Sub(coveredTotal).Round(service.UsageBillingMonetaryScale)
	if residualDec.IsNegative() || residualDec.GreaterThan(grossCost) {
		return invalid
	}
	residual := residualDec.InexactFloat64()
	if cmd.SubscriptionCost > 0 {
		cmd.SubscriptionCost = residual
	} else {
		cmd.BalanceCost = residual
	}
	return nil
}

func settleReservation(ctx context.Context, tx *sql.Tx, hold service.ModelTokenCardReservation, status string, used int64, covered decimal.Decimal, legacy bool) error {
	if legacy {
		_, err := tx.ExecContext(ctx, `UPDATE user_model_token_card_reservations
			SET status=$2,settled_units=$3,reserved_covered_cost=0,settled_covered_cost=0,settled_at=NOW()
			WHERE reservation_id=$1 AND status='reserved'`, hold.ReservationID, status, used)
		return err
	}
	_, err := tx.ExecContext(ctx, `UPDATE user_model_token_card_reservations
		SET status=$2,settled_units=$3,reserved_covered_cost=0,settled_covered_cost=$4,settled_at=NOW()
		WHERE reservation_id=$1 AND status='reserved'`, hold.ReservationID, status, used, covered)
	return err
}

func allocateRewardCardCoverage(cmd *service.UsageBillingCommand, offset, maxUnits int64, cap decimal.Decimal, finite bool) (int64, decimal.Decimal) {
	if maxUnits <= 0 || cap.IsNegative() {
		return 0, decimal.Zero
	}
	remaining := cmd.RewardCostDecimal(cmd.RewardUnits()).Sub(cmd.RewardCostDecimal(offset))
	if cap.GreaterThan(remaining) {
		cap = remaining
	}
	if !finite {
		return maxUnits, cmd.RewardCostDecimal(offset + maxUnits).Sub(cmd.RewardCostDecimal(offset))
	}
	lo, hi := int64(0), maxUnits
	for lo < hi {
		mid := lo + (hi-lo+1)/2
		d := cmd.RewardCostDecimal(offset + mid).Sub(cmd.RewardCostDecimal(offset))
		if d.LessThanOrEqual(cap) {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	d := cmd.RewardCostDecimal(offset + lo).Sub(cmd.RewardCostDecimal(offset))
	return lo, d
}

func (r *usageBillingRepository) claimUsageBillingKey(ctx context.Context, tx *sql.Tx, cmd *service.UsageBillingCommand) (bool, error) {
	return r.claimUsageBillingRequest(ctx, tx, cmd.RequestID, cmd.APIKeyID, cmd.RequestFingerprint)
}

func (r *usageBillingRepository) claimUsageBillingRequest(ctx context.Context, tx *sql.Tx, requestID string, apiKeyID int64, requestFingerprint string) (bool, error) {
	var id int64
	err := tx.QueryRowContext(ctx, `
		INSERT INTO usage_billing_dedup (request_id, api_key_id, request_fingerprint)
		VALUES ($1, $2, $3)
		ON CONFLICT (request_id, api_key_id) DO NOTHING
		RETURNING id
	`, requestID, apiKeyID, requestFingerprint).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		var existingFingerprint string
		if err := tx.QueryRowContext(ctx, `
			SELECT request_fingerprint
			FROM usage_billing_dedup
			WHERE request_id = $1 AND api_key_id = $2
		`, requestID, apiKeyID).Scan(&existingFingerprint); err != nil {
			return false, err
		}
		if strings.TrimSpace(existingFingerprint) != strings.TrimSpace(requestFingerprint) {
			return false, service.ErrUsageBillingRequestConflict
		}
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var archivedFingerprint string
	err = tx.QueryRowContext(ctx, `
		SELECT request_fingerprint
		FROM usage_billing_dedup_archive
		WHERE request_id = $1 AND api_key_id = $2
	`, requestID, apiKeyID).Scan(&archivedFingerprint)
	if err == nil {
		if strings.TrimSpace(archivedFingerprint) != strings.TrimSpace(requestFingerprint) {
			return false, service.ErrUsageBillingRequestConflict
		}
		return false, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	return true, nil
}

func (r *usageBillingRepository) ReserveBatchImageBalance(ctx context.Context, cmd *service.BatchImageBalanceHoldCommand) (*service.BatchImageBalanceHoldResult, error) {
	return r.applyBatchImageBalanceHold(ctx, cmd, reserveUsageBillingBatchImageBalance)
}

func (r *usageBillingRepository) CaptureBatchImageBalance(ctx context.Context, cmd *service.BatchImageBalanceHoldCommand) (*service.BatchImageBalanceHoldResult, error) {
	return r.applyBatchImageBalanceHold(ctx, cmd, captureUsageBillingBatchImageBalance)
}

func (r *usageBillingRepository) ReleaseBatchImageBalance(ctx context.Context, cmd *service.BatchImageBalanceHoldCommand) (*service.BatchImageBalanceHoldResult, error) {
	return r.applyBatchImageBalanceHold(ctx, cmd, releaseUsageBillingBatchImageBalance)
}

func (r *usageBillingRepository) applyBatchImageBalanceHold(
	ctx context.Context,
	cmd *service.BatchImageBalanceHoldCommand,
	apply func(context.Context, *sql.Tx, *service.BatchImageBalanceHoldCommand) (*service.BatchImageBalanceHoldResult, error),
) (_ *service.BatchImageBalanceHoldResult, err error) {
	if cmd == nil {
		return &service.BatchImageBalanceHoldResult{}, nil
	}
	if r == nil || r.db == nil {
		return nil, errors.New("usage billing repository db is nil")
	}
	cmd.Normalize()
	if cmd.RequestID == "" {
		return nil, service.ErrUsageBillingRequestIDRequired
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() {
		if tx != nil {
			_ = tx.Rollback()
		}
	}()

	applied, err := r.claimUsageBillingRequest(ctx, tx, cmd.RequestID, cmd.APIKeyID, cmd.RequestFingerprint)
	if err != nil {
		return nil, err
	}
	if !applied {
		return &service.BatchImageBalanceHoldResult{Applied: false}, nil
	}

	result, err := apply(ctx, tx, cmd)
	if err != nil {
		return nil, err
	}
	if result == nil {
		result = &service.BatchImageBalanceHoldResult{}
	}
	result.Applied = true

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	tx = nil
	return result, nil
}

func (r *usageBillingRepository) applyUsageBillingEffects(ctx context.Context, tx *sql.Tx, cmd *service.UsageBillingCommand, result *service.UsageBillingApplyResult) error {
	if cmd.SubscriptionCost > 0 && cmd.SubscriptionID != nil {
		if err := incrementUsageBillingSubscription(ctx, tx, *cmd.SubscriptionID, cmd.SubscriptionCost); err != nil {
			return err
		}
	}

	if cmd.BalanceCost > 0 {
		newBalance, sufficient, err := deductUsageBillingBalance(ctx, tx, cmd.UserID, cmd.BalanceCost)
		if err != nil {
			return err
		}
		result.NewBalance = &newBalance
		result.BalanceOverdrafted = !sufficient
	}

	// Key 已不存在时跳过其自身的额度/限速计数，其余结算项不受影响。
	if cmd.APIKeyQuotaCost > 0 {
		exhausted, err := incrementUsageBillingAPIKeyQuota(ctx, tx, cmd.APIKeyID, cmd.APIKeyQuotaCost)
		if err != nil && !errors.Is(err, service.ErrAPIKeyNotFound) {
			return err
		}
		result.APIKeyQuotaExhausted = exhausted
	}

	if cmd.APIKeyRateLimitCost > 0 {
		if err := incrementUsageBillingAPIKeyRateLimit(ctx, tx, cmd.APIKeyID, cmd.APIKeyRateLimitCost); err != nil && !errors.Is(err, service.ErrAPIKeyNotFound) {
			return err
		}
	}

	if cmd.AccountQuotaCost > 0 && (strings.EqualFold(cmd.AccountType, service.AccountTypeAPIKey) || strings.EqualFold(cmd.AccountType, service.AccountTypeBedrock)) {
		quotaState, err := incrementUsageBillingAccountQuota(ctx, tx, cmd.AccountID, cmd.AccountQuotaCost)
		if err != nil {
			return err
		}
		result.QuotaState = quotaState
	}

	return nil
}

func incrementUsageBillingSubscription(ctx context.Context, tx *sql.Tx, subscriptionID int64, costUSD float64) error {
	const updateSQL = `
		UPDATE user_subscriptions us
		SET
			daily_usage_usd = us.daily_usage_usd + $1,
			weekly_usage_usd = us.weekly_usage_usd + $1,
			monthly_usage_usd = us.monthly_usage_usd + $1,
			updated_at = NOW()
		FROM groups g
		WHERE us.id = $2
			AND us.deleted_at IS NULL
			AND us.group_id = g.id
			AND g.deleted_at IS NULL
	`
	res, err := tx.ExecContext(ctx, updateSQL, costUSD, subscriptionID)
	if err != nil {
		return err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected > 0 {
		return nil
	}
	return service.ErrSubscriptionNotFound
}

func deductUsageBillingBalance(ctx context.Context, tx *sql.Tx, userID int64, amount float64) (float64, bool, error) {
	var newBalance float64
	err := tx.QueryRowContext(ctx, `
		UPDATE users
		SET balance = balance - $1,
			updated_at = NOW()
		WHERE id = $2 AND deleted_at IS NULL AND balance >= $1
		RETURNING balance
	`, amount, userID).Scan(&newBalance)
	if err == nil {
		return newBalance, true, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, false, err
	}

	err = tx.QueryRowContext(ctx, `
		UPDATE users
		SET balance = balance - $1,
			updated_at = NOW()
		WHERE id = $2 AND deleted_at IS NULL
		RETURNING balance
	`, amount, userID).Scan(&newBalance)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, service.ErrUserNotFound
	}
	if err != nil {
		return 0, false, err
	}
	return newBalance, false, nil
}

func reserveUsageBillingBatchImageBalance(ctx context.Context, tx *sql.Tx, cmd *service.BatchImageBalanceHoldCommand) (*service.BatchImageBalanceHoldResult, error) {
	if cmd.HoldAmount <= 0 {
		return &service.BatchImageBalanceHoldResult{}, nil
	}
	var balance, frozen float64
	err := tx.QueryRowContext(ctx, `
		UPDATE users
		SET balance = balance - $1,
			frozen_balance = COALESCE(frozen_balance, 0) + $1,
			updated_at = NOW()
		WHERE id = $2 AND deleted_at IS NULL AND balance >= $1
		RETURNING balance, frozen_balance
	`, cmd.HoldAmount, cmd.UserID).Scan(&balance, &frozen)
	if err == nil {
		return &service.BatchImageBalanceHoldResult{NewBalance: &balance, FrozenBalance: &frozen}, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if exists, existsErr := userExistsForBilling(ctx, tx, cmd.UserID); existsErr != nil {
		return nil, existsErr
	} else if !exists {
		return nil, service.ErrUserNotFound
	}
	return nil, service.ErrBatchImageInsufficientBalance
}

func captureUsageBillingBatchImageBalance(ctx context.Context, tx *sql.Tx, cmd *service.BatchImageBalanceHoldCommand) (*service.BatchImageBalanceHoldResult, error) {
	if cmd.HoldAmount <= 0 && cmd.ActualAmount <= 0 {
		return &service.BatchImageBalanceHoldResult{}, nil
	}
	if cmd.ActualAmount-cmd.HoldAmount > 0.00000001 {
		return nil, service.ErrBatchImageSettlementCostExceedsHold
	}
	var balance, frozen float64
	err := tx.QueryRowContext(ctx, `
		UPDATE users
		SET balance = balance
				+ CASE WHEN $1 > $2 THEN $1 - $2 ELSE 0 END
				- CASE WHEN $2 > $1 THEN $2 - $1 ELSE 0 END,
			frozen_balance = COALESCE(frozen_balance, 0) - $1,
			updated_at = NOW()
		WHERE id = $3 AND deleted_at IS NULL AND COALESCE(frozen_balance, 0) >= $1
		RETURNING balance, frozen_balance
	`, cmd.HoldAmount, cmd.ActualAmount, cmd.UserID).Scan(&balance, &frozen)
	if err == nil {
		return &service.BatchImageBalanceHoldResult{NewBalance: &balance, FrozenBalance: &frozen}, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if exists, existsErr := userExistsForBilling(ctx, tx, cmd.UserID); existsErr != nil {
		return nil, existsErr
	} else if !exists {
		return nil, service.ErrUserNotFound
	}
	return nil, errors.New("batch image frozen balance is insufficient")
}

func releaseUsageBillingBatchImageBalance(ctx context.Context, tx *sql.Tx, cmd *service.BatchImageBalanceHoldCommand) (*service.BatchImageBalanceHoldResult, error) {
	if cmd.HoldAmount <= 0 {
		return &service.BatchImageBalanceHoldResult{}, nil
	}
	// 释放前校验该 job 确实预留过 hold（hold request id 已被 claim），
	// 防止从未成功冻结的 job 触发"幻影释放"，从其他用户的冻结资金池中凭空生成余额。
	held, heldErr := batchImageHoldClaimExists(ctx, tx, service.BatchImageHoldRequestID(cmd.BatchID), cmd.APIKeyID)
	if heldErr != nil {
		return nil, heldErr
	}
	if !held {
		logger.LegacyPrintf("repository.usage_billing", "[BatchImage] release skipped, hold was never reserved: batch=%s", cmd.BatchID)
		return &service.BatchImageBalanceHoldResult{}, nil
	}
	var balance, frozen float64
	err := tx.QueryRowContext(ctx, `
		UPDATE users
		SET balance = balance + $1,
			frozen_balance = COALESCE(frozen_balance, 0) - $1,
			updated_at = NOW()
		WHERE id = $2 AND deleted_at IS NULL AND COALESCE(frozen_balance, 0) >= $1
		RETURNING balance, frozen_balance
	`, cmd.HoldAmount, cmd.UserID).Scan(&balance, &frozen)
	if err == nil {
		return &service.BatchImageBalanceHoldResult{NewBalance: &balance, FrozenBalance: &frozen}, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if exists, existsErr := userExistsForBilling(ctx, tx, cmd.UserID); existsErr != nil {
		return nil, existsErr
	} else if !exists {
		return nil, service.ErrUserNotFound
	}
	return nil, errors.New("batch image frozen balance is insufficient")
}

// batchImageHoldClaimExists 检查 hold request id 是否已在 dedup（或归档）表中被 claim，
// 即该 batch 的冻结操作确实成功提交过。
func batchImageHoldClaimExists(ctx context.Context, tx *sql.Tx, holdRequestID string, apiKeyID int64) (bool, error) {
	var exists int
	err := tx.QueryRowContext(ctx, `
		SELECT 1
		FROM usage_billing_dedup
		WHERE request_id = $1 AND api_key_id = $2
	`, holdRequestID, apiKeyID).Scan(&exists)
	if err == nil {
		return true, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	err = tx.QueryRowContext(ctx, `
		SELECT 1
		FROM usage_billing_dedup_archive
		WHERE request_id = $1 AND api_key_id = $2
	`, holdRequestID, apiKeyID).Scan(&exists)
	if err == nil {
		return true, nil
	}
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return false, err
}

func userExistsForBilling(ctx context.Context, tx *sql.Tx, userID int64) (bool, error) {
	var exists int
	err := tx.QueryRowContext(ctx, `
		SELECT 1
		FROM users
		WHERE id = $1 AND deleted_at IS NULL
	`, userID).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func incrementUsageBillingAPIKeyQuota(ctx context.Context, tx *sql.Tx, apiKeyID int64, amount float64) (bool, error) {
	var exhausted bool
	err := tx.QueryRowContext(ctx, `
		UPDATE api_keys
		SET quota_used = quota_used + $1,
			status = CASE
				WHEN quota > 0
					AND status = $3
					AND quota_used < quota
					AND quota_used + $1 >= quota
				THEN $4
				ELSE status
			END,
			updated_at = NOW()
		WHERE id = $2 AND deleted_at IS NULL
		RETURNING quota > 0 AND quota_used >= quota AND quota_used - $1 < quota
	`, amount, apiKeyID, service.StatusAPIKeyActive, service.StatusAPIKeyQuotaExhausted).Scan(&exhausted)
	if errors.Is(err, sql.ErrNoRows) {
		return false, service.ErrAPIKeyNotFound
	}
	if err != nil {
		return false, err
	}
	return exhausted, nil
}

func incrementUsageBillingAPIKeyRateLimit(ctx context.Context, tx *sql.Tx, apiKeyID int64, cost float64) error {
	res, err := tx.ExecContext(ctx, `
		UPDATE api_keys SET
			usage_5h = CASE WHEN window_5h_start IS NOT NULL AND window_5h_start + INTERVAL '5 hours' <= NOW() THEN $1 ELSE usage_5h + $1 END,
			usage_1d = CASE WHEN window_1d_start IS NOT NULL AND window_1d_start + INTERVAL '24 hours' <= NOW() THEN $1 ELSE usage_1d + $1 END,
			usage_7d = CASE WHEN window_7d_start IS NOT NULL AND window_7d_start + INTERVAL '7 days' <= NOW() THEN $1 ELSE usage_7d + $1 END,
			window_5h_start = CASE WHEN window_5h_start IS NULL OR window_5h_start + INTERVAL '5 hours' <= NOW() THEN NOW() ELSE window_5h_start END,
			window_1d_start = CASE WHEN window_1d_start IS NULL OR window_1d_start + INTERVAL '24 hours' <= NOW() THEN date_trunc('day', NOW()) ELSE window_1d_start END,
			window_7d_start = CASE WHEN window_7d_start IS NULL OR window_7d_start + INTERVAL '7 days' <= NOW() THEN date_trunc('day', NOW()) ELSE window_7d_start END,
			updated_at = NOW()
		WHERE id = $2 AND deleted_at IS NULL
	`, cost, apiKeyID)
	if err != nil {
		return err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return service.ErrAPIKeyNotFound
	}
	return nil
}

func incrementUsageBillingAccountQuota(ctx context.Context, tx *sql.Tx, accountID int64, amount float64) (*service.AccountQuotaState, error) {
	rows, err := tx.QueryContext(ctx,
		`UPDATE accounts SET extra = (
			COALESCE(extra, '{}'::jsonb)
			|| jsonb_build_object('quota_used', COALESCE((extra->>'quota_used')::numeric, 0) + $1)
			|| CASE WHEN COALESCE((extra->>'quota_daily_limit')::numeric, 0) > 0 THEN
				jsonb_build_object(
					'quota_daily_used',
					CASE WHEN `+dailyExpiredExpr+`
					THEN $1
					ELSE COALESCE((extra->>'quota_daily_used')::numeric, 0) + $1 END,
					'quota_daily_start',
					CASE WHEN `+dailyExpiredExpr+`
					THEN `+nowUTC+`
					ELSE COALESCE(extra->>'quota_daily_start', `+nowUTC+`) END
				)
				|| CASE WHEN `+dailyExpiredExpr+` AND `+nextDailyResetAtExpr+` IS NOT NULL
				   THEN jsonb_build_object('quota_daily_reset_at', `+nextDailyResetAtExpr+`)
				   ELSE '{}'::jsonb END
			ELSE '{}'::jsonb END
			|| CASE WHEN COALESCE((extra->>'quota_weekly_limit')::numeric, 0) > 0 THEN
				jsonb_build_object(
					'quota_weekly_used',
					CASE WHEN `+weeklyExpiredExpr+`
					THEN $1
					ELSE COALESCE((extra->>'quota_weekly_used')::numeric, 0) + $1 END,
					'quota_weekly_start',
					CASE WHEN `+weeklyExpiredExpr+`
					THEN `+nowUTC+`
					ELSE COALESCE(extra->>'quota_weekly_start', `+nowUTC+`) END
				)
				|| CASE WHEN `+weeklyExpiredExpr+` AND `+nextWeeklyResetAtExpr+` IS NOT NULL
				   THEN jsonb_build_object('quota_weekly_reset_at', `+nextWeeklyResetAtExpr+`)
				   ELSE '{}'::jsonb END
			ELSE '{}'::jsonb END
		), updated_at = NOW()
		WHERE id = $2 AND deleted_at IS NULL
		RETURNING
			COALESCE((extra->>'quota_used')::numeric, 0),
			COALESCE((extra->>'quota_limit')::numeric, 0),
			COALESCE((extra->>'quota_daily_used')::numeric, 0),
			COALESCE((extra->>'quota_daily_limit')::numeric, 0),
			COALESCE((extra->>'quota_weekly_used')::numeric, 0),
			COALESCE((extra->>'quota_weekly_limit')::numeric, 0)`,
		amount, accountID)
	if err != nil {
		return nil, err
	}

	var state service.AccountQuotaState
	if rows.Next() {
		if err := rows.Scan(
			&state.TotalUsed, &state.TotalLimit,
			&state.DailyUsed, &state.DailyLimit,
			&state.WeeklyUsed, &state.WeeklyLimit,
		); err != nil {
			_ = rows.Close()
			return nil, err
		}
	} else {
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return nil, err
		}
		_ = rows.Close()
		return nil, service.ErrAccountNotFound
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	// 必须在执行下一条 SQL 前显式关闭 rows：pq 驱动在同一连接上
	// 不允许前一条查询的结果集未耗尽时启动新查询，否则会返回
	// "unexpected Parse response" 错误。
	if err := rows.Close(); err != nil {
		return nil, err
	}
	// 任意维度额度在本次递增中从"未超"跨越到"已超"时，必须刷新调度快照，
	// 否则 Redis 中缓存的 Account 仍显示旧的 used 值，后续请求会继续选中本账号，
	// 最终观察到 daily_used / weekly_used 大幅超过配置的 limit。
	// 对于日/周额度，即使本次触发了周期重置（pre=0、post=amount），
	// 判定式 (post-amount) < limit 同样成立，逻辑与总额度保持一致。
	crossedTotal := state.TotalLimit > 0 && state.TotalUsed >= state.TotalLimit && (state.TotalUsed-amount) < state.TotalLimit
	crossedDaily := state.DailyLimit > 0 && state.DailyUsed >= state.DailyLimit && (state.DailyUsed-amount) < state.DailyLimit
	crossedWeekly := state.WeeklyLimit > 0 && state.WeeklyUsed >= state.WeeklyLimit && (state.WeeklyUsed-amount) < state.WeeklyLimit
	if crossedTotal || crossedDaily || crossedWeekly {
		if err := enqueueSchedulerOutbox(ctx, tx, service.SchedulerOutboxEventAccountChanged, &accountID, nil, nil); err != nil {
			logger.LegacyPrintf("repository.usage_billing", "[SchedulerOutbox] enqueue quota exceeded failed: account=%d err=%v", accountID, err)
			return nil, err
		}
	}
	return &state, nil
}
