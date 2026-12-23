package service

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"math"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/shopspring/decimal"
)

const (
	RewardUnitsPerToken          = 10
	RewardUnitsPerOutputToken    = 20
	RewardUnitsPerCacheReadToken = 3

	ModelTokenCardStatusPendingClaim = "pending_claim"
	ModelTokenCardStatusSealed       = "sealed"
	ModelTokenCardStatusListed       = "listed"
	ModelTokenCardStatusActive       = "active"
	ModelTokenCardStatusExhausted    = "exhausted"
	ModelTokenCardStatusExpired      = "expired"
	ModelTokenCardStatusRevoked      = "revoked"
)

var (
	ErrModelTokenCardInvalid            = infraerrors.BadRequest("MODEL_TOKEN_CARD_INVALID", "invalid reward card")
	ErrModelTokenCardInvalidStatus      = infraerrors.BadRequest("MODEL_TOKEN_CARD_INVALID_STATUS", "invalid reward card status")
	ErrModelTokenCardNotFound           = infraerrors.NotFound("MODEL_TOKEN_CARD_NOT_FOUND", "reward card not found")
	ErrModelTokenCardNotClaimable       = infraerrors.Conflict("MODEL_TOKEN_CARD_NOT_CLAIMABLE", "reward card cannot be claimed")
	ErrModelTokenCardNotActivatable     = infraerrors.Conflict("MODEL_TOKEN_CARD_NOT_ACTIVATABLE", "reward card cannot be activated")
	ErrModelTokenCardGrantConflict      = infraerrors.Conflict("MODEL_TOKEN_CARD_GRANT_CONFLICT", "grant operation already used for another card")
	ErrModelTokenCardInvalidReservation = infraerrors.BadRequest("MODEL_TOKEN_CARD_INVALID_RESERVATION", "invalid reward card reservation")
)

// ComputeTokenUnits ignores negative counters and saturates on overflow so an
// invalid estimate cannot cancel valid charges or wrap into a small hold.
func ComputeTokenUnits(inputTokens, outputTokens, cacheCreateTokens, cacheReadTokens int64) int64 {
	var units int64
	for _, bucket := range [...]struct {
		tokens int64
		weight int64
	}{
		{cacheReadTokens, RewardUnitsPerCacheReadToken},
		{outputTokens, RewardUnitsPerOutputToken},
		{inputTokens, RewardUnitsPerToken},
		{cacheCreateTokens, RewardUnitsPerToken},
	} {
		if bucket.tokens <= 0 {
			continue
		}
		if bucket.tokens > (math.MaxInt64-units)/bucket.weight {
			return math.MaxInt64
		}
		units += bucket.tokens * bucket.weight
	}
	return units
}

const rewardCardCodeAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

// GenerateRewardCardCode builds a readable unique card serial such as RC-2612-K8M4P2.
func GenerateRewardCardCode(now time.Time) string {
	var raw [6]byte
	_, _ = rand.Read(raw[:])
	suffix := make([]byte, len(raw))
	for i, b := range raw {
		suffix[i] = rewardCardCodeAlphabet[int(b)%len(rewardCardCodeAlphabet)]
	}
	return "RC-" + now.UTC().Format("0601") + "-" + string(suffix)
}

type ModelTokenCard struct {
	ID                  int64            `json:"id"`
	UserID              int64            `json:"user_id"`
	Title               string           `json:"title"`
	DisplayLabel        string           `json:"display_label,omitempty"`
	CardCode            string           `json:"card_code"`
	Theme               string           `json:"theme"`
	Source              string           `json:"source"`
	GrantOperationID    string           `json:"grant_operation_id,omitempty"`
	ModelPatterns       []string         `json:"model_patterns"`
	Platforms           []string         `json:"platforms"`
	TotalUnits          int64            `json:"total_units"`
	UsedUnits           int64            `json:"used_units"`
	ReservedUnits       int64            `json:"reserved_units"`
	MaxCoveredCost      *decimal.Decimal `json:"max_covered_cost,omitempty"`
	UsedCoveredCost     decimal.Decimal  `json:"used_covered_cost"`
	ReservedCoveredCost decimal.Decimal  `json:"reserved_covered_cost"`
	UnitMultiplier      decimal.Decimal  `json:"-"`
	Priority            int              `json:"priority"`
	Status              string           `json:"status"`
	WeightPolicyVersion int              `json:"weight_policy_version"`
	StartsAt            *time.Time       `json:"starts_at"`
	ExpiresAt           *time.Time       `json:"expires_at"`
	ClaimedAt           *time.Time       `json:"claimed_at"`
	RevokedAt           *time.Time       `json:"revoked_at"`
	CreatedBy           *int64           `json:"created_by,omitempty"`
	CreatedAt           time.Time        `json:"created_at"`
	UpdatedAt           time.Time        `json:"updated_at"`
}

func (c *ModelTokenCard) RemainingUnits() int64 {
	if c == nil || c.UsedUnits >= c.TotalUnits || c.ReservedUnits >= c.TotalUnits-c.UsedUnits {
		return 0
	}
	return c.TotalUnits - c.UsedUnits - c.ReservedUnits
}

// RemainingTokens is for display only. A fraction can still pay for cache reads.
func (c *ModelTokenCard) RemainingTokens() int64 {
	return c.RemainingUnits() / RewardUnitsPerToken
}

// RemainingCoveredCost returns the monetary balance available on capped cards.
// Unlimited historical cards return nil.
func (c *ModelTokenCard) RemainingCoveredCost() *decimal.Decimal {
	if c == nil || c.MaxCoveredCost == nil {
		return nil
	}
	remaining := c.MaxCoveredCost.Sub(c.UsedCoveredCost).Sub(c.ReservedCoveredCost)
	if remaining.IsNegative() {
		remaining = decimal.Zero
	}
	return &remaining
}

// ValidateMaxCoveredCost enforces positive values fitting PostgreSQL NUMERIC(20,8) (< 10^12, <= 8 decimal places).
func ValidateMaxCoveredCost(v *decimal.Decimal) bool {
	if v == nil {
		return true
	}
	return v.GreaterThan(decimal.Zero) && v.LessThan(decimal.New(1, 12)) && v.Exponent() >= -8
}

// EffectiveUnitMultiplier returns the card's positive internal unit consumption
// multiplier, defaulting to 1 when unset or non-positive.
func (c *ModelTokenCard) EffectiveUnitMultiplier() decimal.Decimal {
	if c == nil || !c.UnitMultiplier.GreaterThan(decimal.Zero) {
		return decimal.NewFromInt(1)
	}
	return c.UnitMultiplier
}

// ScaleUnitsForCard converts base request units into the units charged against
// this card using ceiling rounding.
func (c *ModelTokenCard) ScaleUnitsForCard(baseUnits int64) int64 {
	if baseUnits <= 0 {
		return 0
	}
	m := c.EffectiveUnitMultiplier()
	if m.Equal(decimal.NewFromInt(1)) {
		return baseUnits
	}
	scaled := decimal.NewFromInt(baseUnits).Mul(m).Ceil()
	if !scaled.IsInteger() || scaled.GreaterThan(decimal.NewFromInt(math.MaxInt64)) {
		return math.MaxInt64
	}
	return scaled.IntPart()
}

// MaxBaseUnitsForCardUnits converts available card units back into the maximum
// base request units that fit within cardUnits (guaranteeing ScaleUnitsForCard(res) <= cardUnits).
func (c *ModelTokenCard) MaxBaseUnitsForCardUnits(cardUnits int64) int64 {
	if cardUnits <= 0 {
		return 0
	}
	m := c.EffectiveUnitMultiplier()
	if m.Equal(decimal.NewFromInt(1)) {
		return cardUnits
	}
	base := decimal.NewFromInt(cardUnits).Div(m).Floor()
	if base.LessThanOrEqual(decimal.Zero) {
		return 0
	}
	if base.GreaterThan(decimal.NewFromInt(math.MaxInt64)) {
		return math.MaxInt64
	}
	res := base.IntPart()
	for res > 0 && c.ScaleUnitsForCard(res) > cardUnits {
		res--
	}
	return res
}

type ModelTokenCardReserveParams struct {
	UserID           int64
	APIKeyID         int64
	RequestID        string
	EstimatedModel   string
	Platform         string
	Units            int64
	CoveredCost      decimal.Decimal
	CoveredCostKnown bool
	ExpiresAt        time.Time
}

type ModelTokenCardReservation struct {
	ReservationID       string
	CardID              int64
	ReservedUnits       int64
	ReservedCoveredCost decimal.Decimal
	SettledUnits        int64
	SettledCoveredCost  decimal.Decimal
	Status              string
}

// A hold can cover less than requested. Release each reservation by its own ID.
type ModelTokenCardReservationResult struct {
	ReservedUnits       int64
	ReservedCoveredCost decimal.Decimal
	CostFullyReserved   bool
	Reservations        []ModelTokenCardReservation
}

type ModelTokenCardLedger struct {
	ID                    int64            `json:"id"`
	CardID                int64            `json:"card_id"`
	UserID                int64            `json:"user_id"`
	APIKeyID              int64            `json:"api_key_id"`
	RequestID             string           `json:"request_id"`
	ReservationID         string           `json:"reservation_id,omitempty"`
	UsageLogID            *int64           `json:"usage_log_id,omitempty"`
	RequestedModel        string           `json:"requested_model"`
	EffectiveBillingModel string           `json:"effective_billing_model"`
	UnitsDeducted         int64            `json:"units_deducted"`
	TokenBreakdown        json.RawMessage  `json:"token_breakdown"`
	CoveredCost           float64          `json:"covered_cost"`
	RemainingCostAfter    *decimal.Decimal `json:"remaining_cost_after,omitempty"`
	RemainingAfter        int64            `json:"remaining_after"`
	CreatedAt             time.Time        `json:"created_at"`
}

type ModelTokenCardRepository interface {
	CreateCard(ctx context.Context, card *ModelTokenCard) (*ModelTokenCard, error)
	BatchCreateCards(ctx context.Context, cards []*ModelTokenCard) ([]*ModelTokenCard, error)
	GetByID(ctx context.Context, cardID int64) (*ModelTokenCard, error)
	ListByUser(ctx context.Context, userID int64) ([]*ModelTokenCard, error)
	ListAdmin(ctx context.Context, userID int64, status string, limit, offset int) ([]*ModelTokenCard, int64, error)
	ClaimCard(ctx context.Context, cardID, userID int64) (*ModelTokenCard, error)
	RevokeCard(ctx context.Context, cardID int64) error
	HasPotentialActiveCardForUser(ctx context.Context, userID int64) (bool, error)
	ListActiveMatchingCards(ctx context.Context, userID int64, model, platform string) ([]*ModelTokenCard, error)
	ReserveUnits(ctx context.Context, params ModelTokenCardReserveParams) (*ModelTokenCardReservationResult, error)
	ReleaseReservation(ctx context.Context, reservationID string) error
	ExpireStaleReservations(ctx context.Context, now time.Time) (int64, error)
	ListCardLedgers(ctx context.Context, cardID, userID int64, limit, offset int) ([]*ModelTokenCardLedger, error)
}
