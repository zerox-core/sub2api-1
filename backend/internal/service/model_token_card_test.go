//go:build unit

package service_test

import (
	"encoding/json"
	"errors"
	"math"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/repository"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func TestModelTokenCardComputeTokenUnits(t *testing.T) {
	for _, tc := range []struct {
		input, output, create, read, want int64
	}{
		{0, 0, 0, 0, 0},
		{1, 0, 0, 0, 10},
		{0, 1, 0, 0, 20},
		{0, 0, 1, 0, 10},
		{0, 0, 0, 1, 3},
		{2, 3, 5, 7, 151},
		{-1, 2, 0, -5, 40},
		{math.MaxInt64, 0, 0, 0, math.MaxInt64},
		{0, 0, 1, math.MaxInt64, math.MaxInt64},
	} {
		require.Equal(t, tc.want, service.ComputeTokenUnits(tc.input, tc.output, tc.create, tc.read), "%+v", tc)
	}
	card := &service.ModelTokenCard{TotalUnits: 100, UsedUnits: 68, ReservedUnits: 13}
	require.EqualValues(t, 19, card.RemainingUnits())
	require.EqualValues(t, 1, card.RemainingTokens())
	card.ReservedUnits = 32
	require.Zero(t, card.RemainingUnits())
}

func TestModelTokenCardMatchModelPatterns(t *testing.T) {
	for _, tc := range []struct {
		pattern, model string
		want           bool
	}{
		{" GPT-6.3 ", "gpt-6.3", true},
		{"gpt-6.3", "gpt-6.3-astra", false},
		{"gpt-6.3-*", "GPT-6.3-Astra", true},
		{"gpt-6.3-*", "xgpt-6.3-astra", false},
		{"*-astra", "GPT-6.3-ASTRA", true},
		{"*-astra", "gpt-6.3-astra-fast", false},
		{"*astra*", "gpt-6.3-Astra-fast", true},
		{"gpt*astra", "gpt-6.3-astra", false},
		{"**astra*", "astra", false},
		{"gpt-6.3-*", "gpt-6x3-any", false},
		{"*", "model", true},
		{"*", " ", false},
		{"", "model", false},
	} {
		require.Equal(t, tc.want, service.MatchModelPatterns([]string{"other", tc.pattern}, tc.model), "%+v", tc)
	}
	require.False(t, service.MatchModelPatterns(nil, "gpt-6.3"))
}

func TestModelTokenCardMatchPlatform(t *testing.T) {
	require.True(t, service.MatchPlatform(nil, "openai"))
	require.True(t, service.MatchPlatform([]string{}, ""))
	require.True(t, service.MatchPlatform([]string{"anthropic", " OpenAI "}, "openai"))
	require.False(t, service.MatchPlatform([]string{"openai"}, "openai-compatible"))
	require.False(t, service.MatchPlatform([]string{""}, ""))
}

func modelTokenCardService(t *testing.T) (*service.ModelTokenCardService, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, mock.ExpectationsWereMet())
		_ = db.Close()
	})
	return service.NewModelTokenCardService(repository.NewModelTokenCardRepository(db)), mock
}

func modelTokenCardRows() *sqlmock.Rows {
	return sqlmock.NewRows(strings.Fields(`id user_id title display_label card_code theme source grant_operation_id model_patterns platforms
		total_units used_units reserved_units priority max_covered_cost used_covered_cost reserved_covered_cost unit_multiplier status weight_policy_version starts_at expires_at
		claimed_at revoked_at created_by created_at updated_at`))
}

func addModelTokenCard(rows *sqlmock.Rows, id, reserved int64) *sqlmock.Rows {
	now := time.Now()
	return rows.AddRow(id, 42, "Reward", "", "RC-2612-000007", "obsidian-gold", "admin_grant", "op", `["gpt-*"]`, `[]`,
		100, 0, reserved, 0, nil, 0, 0, "1.0000", "active", 1, now, nil, now, nil, nil, now, now)
}

func TestModelTokenCardCodeUTCAndAlphabet(t *testing.T) {
	now := time.Date(2027, time.January, 1, 1, 0, 0, 0, time.FixedZone("UTC+8", 8*60*60))
	require.Regexp(t, "^RC-2612-[ABCDEFGHJKLMNPQRSTUVWXYZ23456789]{6}$", service.GenerateRewardCardCode(now))
}

func TestModelTokenCardServiceValidation(t *testing.T) {
	s, _ := modelTokenCardService(t)
	ctx := t.Context()
	valid := &service.ModelTokenCard{UserID: 42, TotalUnits: 100, ModelPatterns: []string{"gpt-*"}}
	for _, status := range []string{"expired", "exhausted", "revoked", "unknown"} {
		bad := *valid
		bad.Status = status
		_, err := s.BatchCreateCards(ctx, []*service.ModelTokenCard{valid, &bad})
		require.ErrorIs(t, err, service.ErrModelTokenCardInvalidStatus)
	}
	past := time.Now().Add(-time.Hour)
	for _, mutate := range []func(*service.ModelTokenCard){
		func(c *service.ModelTokenCard) { c.TotalUnits = 0 },
		func(c *service.ModelTokenCard) { c.UserID = 0 },
		func(c *service.ModelTokenCard) { c.ReservedUnits = 1 },
		func(c *service.ModelTokenCard) { c.DisplayLabel = strings.Repeat("卡", 81) },
		func(c *service.ModelTokenCard) { c.CardCode = strings.Repeat("A", 33) },
		func(c *service.ModelTokenCard) { c.ExpiresAt = &past },
		func(c *service.ModelTokenCard) { c.ModelPatterns = nil },
		func(c *service.ModelTokenCard) { c.ModelPatterns = []string{"gpt-*a"} },
		func(c *service.ModelTokenCard) { c.Platforms = []string{" "} },
	} {
		bad := *valid
		mutate(&bad)
		_, err := s.CreateCard(ctx, &bad)
		require.ErrorIs(t, err, service.ErrModelTokenCardInvalid)
	}
	_, _, err := s.ListAdmin(ctx, 0, "invalid", 10, 0)
	require.ErrorIs(t, err, service.ErrModelTokenCardInvalidStatus)
	_, err = s.ClaimCard(ctx, 1, 0)
	require.ErrorIs(t, err, service.ErrModelTokenCardInvalid)
	_, err = s.ReserveUnits(ctx, service.ModelTokenCardReserveParams{})
	require.ErrorIs(t, err, service.ErrModelTokenCardInvalidReservation)
}

func TestModelTokenCardCostCapValidation(t *testing.T) {
	s, _ := modelTokenCardService(t)
	base := &service.ModelTokenCard{UserID: 42, TotalUnits: 100, ModelPatterns: []string{"gpt-*"}}
	zero := decimal.Zero
	negative := decimal.NewFromInt(-1)
	tooPrecise := decimal.RequireFromString("1.123456789")
	tooLarge := decimal.RequireFromString("1000000000000")
	for _, cap := range []*decimal.Decimal{&zero, &negative, &tooPrecise, &tooLarge} {
		card := *base
		card.MaxCoveredCost = cap
		_, err := s.CreateCard(t.Context(), &card)
		require.ErrorIs(t, err, service.ErrModelTokenCardInvalid)
	}
	valid := decimal.RequireFromString("1.12345678")
	card := *base
	card.MaxCoveredCost = &valid
	// The repository is not reached by validation. A valid cap therefore gets
	// as far as the sqlmock expectation instead of returning a domain error.
	_, err := s.CreateCard(t.Context(), &card)
	require.Error(t, err)
	require.NotErrorIs(t, err, service.ErrModelTokenCardInvalid)
}

func TestModelTokenCardGrantReplay(t *testing.T) {
	s, mock := modelTokenCardService(t)
	card := &service.ModelTokenCard{UserID: 42, Title: "Reward", GrantOperationID: "op", TotalUnits: 100, ModelPatterns: []string{"gpt-*"}}
	for _, userID := range []int64{42, 43} {
		card.UserID = userID
		mock.ExpectQuery(regexp.QuoteMeta("ON CONFLICT (grant_operation_id) WHERE grant_operation_id IS NOT NULL DO NOTHING")).
			WithArgs(userID, "Reward", "", sqlmock.AnyArg(), "obsidian-gold", "admin_grant", "op", sqlmock.AnyArg(), sqlmock.AnyArg(),
				100, nil, 0, "active", 1, nil, nil, nil).WillReturnRows(modelTokenCardRows())
		mock.ExpectQuery("WHERE grant_operation_id = ").WithArgs("op").WillReturnRows(addModelTokenCard(modelTokenCardRows(), 7, 0))
		got, err := s.CreateCard(t.Context(), card)
		if userID == 42 {
			require.NoError(t, err)
			require.EqualValues(t, 7, got.ID)
		} else {
			require.ErrorIs(t, err, service.ErrModelTokenCardGrantConflict)
			require.Nil(t, got)
		}
	}
	// Replaying the same grant_operation_id with a different max_covered_cost must conflict.
	capVal := decimal.RequireFromString("5")
	conflictCard := &service.ModelTokenCard{UserID: 42, Title: "Reward", GrantOperationID: "op", TotalUnits: 100, MaxCoveredCost: &capVal, ModelPatterns: []string{"gpt-*"}}
	mock.ExpectQuery(regexp.QuoteMeta("ON CONFLICT (grant_operation_id) WHERE grant_operation_id IS NOT NULL DO NOTHING")).
		WithArgs(42, "Reward", "", sqlmock.AnyArg(), "obsidian-gold", "admin_grant", "op", sqlmock.AnyArg(), sqlmock.AnyArg(),
			100, &capVal, 0, "active", 1, nil, nil, nil).WillReturnRows(modelTokenCardRows())
	mock.ExpectQuery("WHERE grant_operation_id = ").WithArgs("op").WillReturnRows(addModelTokenCard(modelTokenCardRows(), 7, 0))
	got, err := s.CreateCard(t.Context(), conflictCard)
	require.ErrorIs(t, err, service.ErrModelTokenCardGrantConflict)
	require.Nil(t, got)
}

func TestModelTokenCardClaim(t *testing.T) {
	s, mock := modelTokenCardService(t)
	const claim = `UPDATE user_model_token_cards SET status = 'sealed'.*WHERE id = \$1 AND user_id = \$2 AND status = 'pending_claim'.*expires_at > NOW\(\).*RETURNING`
	now := time.Now()
	sealedRow := modelTokenCardRows().AddRow(7, 42, "Reward", "", "RC-2612-000007", "obsidian-gold", "admin_grant", "op", `["gpt-*"]`, `[]`,
		100, 0, 0, 0, nil, 0, 0, "1.0000", "sealed", 1, now, nil, now, nil, nil, now, now)
	mock.ExpectQuery(claim).WithArgs(7, 42).WillReturnRows(sealedRow)
	card, err := s.ClaimCard(t.Context(), 7, 42)
	require.NoError(t, err)
	require.Equal(t, service.ModelTokenCardStatusSealed, card.Status)
	require.NotNil(t, card.ClaimedAt)
	for _, userID := range []int64{42, 43} {
		mock.ExpectQuery(claim).WithArgs(7, userID).WillReturnRows(modelTokenCardRows())
		_, err = s.ClaimCard(t.Context(), 7, userID)
		require.ErrorIs(t, err, service.ErrModelTokenCardNotClaimable)
	}
}

func TestModelTokenCardReleaseAndExpiry(t *testing.T) {
	s, mock := modelTokenCardService(t)
	ctx := t.Context()
	const release = `WHERE status = 'reserved' AND reservation_id = \$2.*SET reserved_units = c.reserved_units - l.units`
	for _, count := range []int64{1, 0} {
		mock.ExpectQuery(release).WithArgs("released", "hold").
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(count))
		require.NoError(t, s.ReleaseReservation(ctx, "hold"))
	}
	now := time.Now()
	mock.ExpectQuery(`WHERE status = 'reserved' AND expires_at <= \$2.*SUM\(reserved_units\).*GROUP BY card_id`).
		WithArgs("expired", now).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(3))
	n, err := s.ExpireStaleReservations(ctx, now)
	require.NoError(t, err)
	require.EqualValues(t, 3, n)
}

func TestModelTokenCardReserveUnits(t *testing.T) {
	for _, tc := range []struct {
		name          string
		units, second int64
		fail          bool
	}{
		{"split", 60, 30, false},
		{"partial", 150, 100, false},
		{"rollback", 60, 30, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, mock := modelTokenCardService(t)
			p := service.ModelTokenCardReserveParams{UserID: 42, APIKeyID: 5, RequestID: "req",
				EstimatedModel: "gpt-6.3", Units: tc.units, ExpiresAt: time.Now().Add(time.Minute)}
			mock.ExpectBegin()
			mock.ExpectQuery("FROM user_model_token_cards WHERE user_id").WithArgs(42).
				WillReturnRows(addModelTokenCard(addModelTokenCard(modelTokenCardRows(), 7, 0), 8, 0))
			mock.ExpectQuery("ORDER BY priority DESC, expires_at ASC NULLS LAST, id ASC FOR UPDATE").
				WithArgs(42, "{7,8}").WillReturnRows(addModelTokenCard(addModelTokenCard(modelTokenCardRows(), 7, 70), 8, 0))
			const hold = "UPDATE user_model_token_cards SET reserved_units.*INSERT INTO user_model_token_card_reservations"
			mock.ExpectExec(hold).WithArgs(30, 7, sqlmock.AnyArg(), 5, "req", "gpt-6.3", p.ExpiresAt).
				WillReturnResult(sqlmock.NewResult(0, 1))
			second := mock.ExpectExec(hold).WithArgs(tc.second, 8, sqlmock.AnyArg(), 5, "req", "gpt-6.3", p.ExpiresAt)
			failure := errors.New("hold failed")
			if tc.fail {
				second.WillReturnError(failure)
				mock.ExpectRollback()
			} else {
				second.WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectCommit()
			}
			got, err := s.ReserveUnits(t.Context(), p)
			if tc.fail {
				require.ErrorIs(t, err, failure)
				require.Nil(t, got)
				return
			}
			require.NoError(t, err)
			require.Equal(t, 30+tc.second, got.ReservedUnits)
			require.Len(t, got.Reservations, 2)
			require.NotEqual(t, got.Reservations[0].ReservationID, got.Reservations[1].ReservationID)
		})
	}
}

func addModelTokenCardWithCostCap(rows *sqlmock.Rows, id, reserved int64, maxCap any, usedCost, reservedCost string, status string, revokedAt any) *sqlmock.Rows {
	now := time.Now()
	return rows.AddRow(id, 42, "Reward", "", "RC-2612-000007", "obsidian-gold", "admin_grant", "op", `["gpt-*"]`, `[]`,
		100, 0, reserved, 0, maxCap, usedCost, reservedCost, "1.0000", status, 1, now, nil, now, revokedAt, nil, now, now)
}

func TestModelTokenCardReserveUnitsDualBound(t *testing.T) {
	t.Run("finite_cap_unknown_cost_not_fully_reserved", func(t *testing.T) {
		s, mock := modelTokenCardService(t)
		p := service.ModelTokenCardReserveParams{
			UserID: 42, APIKeyID: 5, RequestID: "req-unknown",
			EstimatedModel: "gpt-6.3", Units: 30,
			CoveredCost: decimal.Zero, CoveredCostKnown: false,
			ExpiresAt: time.Now().Add(time.Minute),
		}
		mock.ExpectBegin()
		mock.ExpectQuery("FROM user_model_token_cards WHERE user_id").WithArgs(42).
			WillReturnRows(addModelTokenCardWithCostCap(modelTokenCardRows(), 7, 0, "1.00", "0", "0", "active", nil))
		mock.ExpectQuery("ORDER BY priority DESC, expires_at ASC NULLS LAST, id ASC FOR UPDATE").
			WithArgs(42, "{7}").WillReturnRows(addModelTokenCardWithCostCap(modelTokenCardRows(), 7, 0, "1.00", "0", "0", "active", nil))
		mock.ExpectExec("UPDATE user_model_token_cards\\s+SET reserved_units = reserved_units \\+ \\$1,\\s+reserved_covered_cost").
			WithArgs(int64(30), decimal.Zero, int64(7), sqlmock.AnyArg(), int64(5), "req-unknown", "gpt-6.3", p.ExpiresAt).
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()

		got, err := s.ReserveUnits(t.Context(), p)
		require.NoError(t, err)
		require.EqualValues(t, 30, got.ReservedUnits)
		require.False(t, got.CostFullyReserved)
	})

	t.Run("cost_limited_card_splits_to_unlimited_fallback", func(t *testing.T) {
		s, mock := modelTokenCardService(t)
		p := service.ModelTokenCardReserveParams{
			UserID: 42, APIKeyID: 5, RequestID: "req-split",
			EstimatedModel: "gpt-6.3", Units: 100,
			CoveredCost: decimal.RequireFromString("1.00"), CoveredCostKnown: true,
			ExpiresAt: time.Now().Add(time.Minute),
		}
		mock.ExpectBegin()
		cand := addModelTokenCardWithCostCap(modelTokenCardRows(), 7, 0, "0.40", "0", "0", "active", nil)
		cand = addModelTokenCardWithCostCap(cand, 8, 0, nil, "0", "0", "active", nil)
		mock.ExpectQuery("FROM user_model_token_cards WHERE user_id").WithArgs(42).WillReturnRows(cand)
		locked := addModelTokenCardWithCostCap(modelTokenCardRows(), 7, 0, "0.40", "0", "0", "active", nil)
		locked = addModelTokenCardWithCostCap(locked, 8, 0, nil, "0", "0", "active", nil)
		mock.ExpectQuery("ORDER BY priority DESC, expires_at ASC NULLS LAST, id ASC FOR UPDATE").
			WithArgs(42, "{7,8}").WillReturnRows(locked)
		mock.ExpectExec("UPDATE user_model_token_cards\\s+SET reserved_units = reserved_units \\+ \\$1,\\s+reserved_covered_cost").
			WithArgs(int64(40), decimal.RequireFromString("0.40"), int64(7), sqlmock.AnyArg(), int64(5), "req-split", "gpt-6.3", p.ExpiresAt).
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectExec("UPDATE user_model_token_cards\\s+SET reserved_units = reserved_units \\+ \\$1, updated_at = NOW").
			WithArgs(int64(60), int64(8), sqlmock.AnyArg(), int64(5), "req-split", "gpt-6.3", p.ExpiresAt).
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()

		got, err := s.ReserveUnits(t.Context(), p)
		require.NoError(t, err)
		require.EqualValues(t, 100, got.ReservedUnits)
		require.True(t, got.ReservedCoveredCost.Equal(decimal.RequireFromString("0.40")))
		require.True(t, got.CostFullyReserved)
		require.Len(t, got.Reservations, 2)
	})

	t.Run("unlimited_partial_then_finite_cap_remainder", func(t *testing.T) {
		s, mock := modelTokenCardService(t)
		p := service.ModelTokenCardReserveParams{
			UserID: 42, APIKeyID: 5, RequestID: "req-mix",
			EstimatedModel: "gpt-6.3", Units: 100,
			CoveredCost: decimal.RequireFromString("1.00"), CoveredCostKnown: true,
			ExpiresAt: time.Now().Add(time.Minute),
		}
		mock.ExpectBegin()
		cand := addModelTokenCardWithCostCap(modelTokenCardRows(), 7, 60, nil, "0", "0", "active", nil)
		cand = addModelTokenCardWithCostCap(cand, 8, 0, "0.60", "0", "0", "active", nil)
		mock.ExpectQuery("FROM user_model_token_cards WHERE user_id").WithArgs(42).WillReturnRows(cand)
		locked := addModelTokenCardWithCostCap(modelTokenCardRows(), 7, 60, nil, "0", "0", "active", nil)
		locked = addModelTokenCardWithCostCap(locked, 8, 0, "0.60", "0", "0", "active", nil)
		mock.ExpectQuery("ORDER BY priority DESC, expires_at ASC NULLS LAST, id ASC FOR UPDATE").
			WithArgs(42, "{7,8}").WillReturnRows(locked)
		mock.ExpectExec("UPDATE user_model_token_cards\\s+SET reserved_units = reserved_units \\+ \\$1, updated_at = NOW").
			WithArgs(int64(40), int64(7), sqlmock.AnyArg(), int64(5), "req-mix", "gpt-6.3", p.ExpiresAt).
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectExec("UPDATE user_model_token_cards\\s+SET reserved_units = reserved_units \\+ \\$1,\\s+reserved_covered_cost").
			WithArgs(int64(60), decimal.RequireFromString("0.60"), int64(8), sqlmock.AnyArg(), int64(5), "req-mix", "gpt-6.3", p.ExpiresAt).
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()

		got, err := s.ReserveUnits(t.Context(), p)
		require.NoError(t, err)
		require.EqualValues(t, 100, got.ReservedUnits)
		require.True(t, got.ReservedCoveredCost.Equal(decimal.RequireFromString("0.60")))
		require.True(t, got.CostFullyReserved)
		require.Len(t, got.Reservations, 2)
	})
}

func TestModelTokenCardUnitMultiplier(t *testing.T) {
	defaultCard := &service.ModelTokenCard{ID: 1, TotalUnits: 1000}
	require.True(t, defaultCard.EffectiveUnitMultiplier().Equal(decimal.NewFromInt(1)))
	require.EqualValues(t, 100, defaultCard.ScaleUnitsForCard(100))
	require.EqualValues(t, 100, defaultCard.MaxBaseUnitsForCardUnits(100))

	card := &service.ModelTokenCard{
		ID:             596,
		TotalUnits:     5000000000,
		UnitMultiplier: decimal.RequireFromString("1.30"),
	}
	require.EqualValues(t, 1300, card.ScaleUnitsForCard(1000))
	require.EqualValues(t, 13, card.ScaleUnitsForCard(10))
	require.EqualValues(t, 10, card.MaxBaseUnitsForCardUnits(14))
	for _, avail := range []int64{1, 2, 13, 14, 100, 999, 1000} {
		maxBase := card.MaxBaseUnitsForCardUnits(avail)
		require.LessOrEqual(t, card.ScaleUnitsForCard(maxBase), avail)
	}

	raw, err := json.Marshal(card)
	require.NoError(t, err)
	require.NotContains(t, string(raw), "unit_multiplier")
	require.NotContains(t, string(raw), "1.3")
}
