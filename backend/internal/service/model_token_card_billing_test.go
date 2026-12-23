//go:build unit

package service_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/repository"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

type rewardKeys struct {
	service.APIKeyRepository
	repo  service.ModelTokenCardRepository
	usage float64
}

func (k *rewardKeys) ModelTokenCards() service.ModelTokenCardRepository { return k.repo }
func (k *rewardKeys) GetRateLimitData(context.Context, int64) (*service.APIKeyRateLimitData, error) {
	now := time.Now()
	return &service.APIKeyRateLimitData{Usage5h: k.usage, Usage1d: k.usage, Usage7d: k.usage, Window5hStart: &now, Window1dStart: &now, Window7dStart: &now}, nil
}

type rewardUsers struct {
	service.UserRepository
	balance float64
}

func (r rewardUsers) GetByID(context.Context, int64) (*service.User, error) {
	return &service.User{ID: 42, Balance: r.balance}, nil
}

type finiteReward struct {
	service.ModelTokenCardRepository
	units    atomic.Int64
	released atomic.Int64
}

func (f *finiteReward) HasPotentialActiveCardForUser(context.Context, int64) (bool, error) {
	return f.units.Load() > 0, nil
}
func (f *finiteReward) ReserveUnits(_ context.Context, p service.ModelTokenCardReserveParams) (*service.ModelTokenCardReservationResult, error) {
	result := new(service.ModelTokenCardReservationResult)
	if p.EstimatedModel != "gpt-6" || p.Platform != "openai" {
		return result, nil
	}
	for {
		n := f.units.Load()
		take := min(n, p.Units)
		if take == 0 {
			return result, nil
		}
		if f.units.CompareAndSwap(n, n-take) {
			result.ReservedUnits = take
			result.CostFullyReserved = take >= p.Units
			result.Reservations = []service.ModelTokenCardReservation{{ReservationID: uuid.NewString(), CardID: 7, ReservedUnits: take}}
			return result, nil
		}
	}
}
func (f *finiteReward) ReleaseReservation(context.Context, string) error {
	f.released.Add(1)
	return nil
}

func TestRewardAdmission(t *testing.T) {
	cfg := &config.Config{}
	cfg.Billing.MinimumBalanceReserve = 1
	cards := new(finiteReward)
	keys := &rewardKeys{repo: cards}
	auth := service.NewAPIKeyService(keys, nil, nil, nil, nil, nil, cfg)
	key := &service.APIKey{ID: 5, User: &service.User{ID: 42}}
	req := service.InflightEstimateRequest{BodyBytes: 10, MaxTokens: 10}
	for _, tc := range []struct {
		name     string
		balance  float64
		capacity int64
		model    string
		limit    int
		want     bool
	}{
		{"zero", 0, 300, "gpt-6", 10, true}, {"minimum", 0.01, 300, "gpt-6", 10, true},
		{"short", 0, 299, "gpt-6", 10, false}, {"model", 0, 300, "gpt-7", 10, false},
		{"negative", -1, 300, "gpt-6", 10, false}, {"unbounded", 0, 100000, "gpt-6", 0, false},
		{"empty", 0, 0, "gpt-6", 10, false}, {"partial", 10, 50, "gpt-6", 10, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cards.units.Store(tc.capacity)
			ctx := auth.WithModelTokenCardAdmission(t.Context(), 42)
			bc := service.NewBillingCacheService(nil, rewardUsers{balance: tc.balance}, nil, keys, nil, nil, cfg, nil)
			defer bc.Stop()
			err := bc.CheckBillingEligibility(ctx, key.User, key, nil, nil, "openai")
			if err != nil {
				require.False(t, tc.want)
				require.ErrorIs(t, err, service.ErrInsufficientBalance)
				return
			}
			req.MaxTokens = tc.limit
			hold, full, err := service.ReserveModelTokenCard(ctx, key, tc.model, "openai", req)
			if !tc.want {
				require.ErrorIs(t, err, service.ErrInsufficientBalance)
				require.Nil(t, hold)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, hold)
			require.Equal(t, tc.capacity >= 300, full)
			before := cards.released.Load()
			hold.HandlerDone()
			hold.HandlerDone()
			require.Equal(t, before+1, cards.released.Load())
		})
	}
	cards.units.Store(200)
	ctx := auth.WithModelTokenCardAdmission(t.Context(), 42)
	require.False(t, service.DeferPaymentToModelTokenCard(ctx, 42, service.ErrSubscriptionInvalid))
	require.False(t, service.DeferPaymentToModelTokenCard(ctx, 43, service.ErrInsufficientBalance))
	require.False(t, service.DeferPaymentToModelTokenCard(t.Context(), 42, service.ErrInsufficientBalance))
	for _, err := range []error{service.ErrDailyLimitExceeded, service.ErrWeeklyLimitExceeded, service.ErrMonthlyLimitExceeded} {
		require.True(t, service.DeferPaymentToModelTokenCard(ctx, 42, err))
	}
	keys.usage = 1
	bc := service.NewBillingCacheService(nil, rewardUsers{}, nil, keys, nil, nil, cfg, nil)
	defer bc.Stop()
	for _, tc := range []struct {
		h, d, w float64
		err     error
	}{{1, 0, 0, service.ErrAPIKeyRateLimit5hExceeded}, {0, 1, 0, service.ErrAPIKeyRateLimit1dExceeded}, {0, 0, 1, service.ErrAPIKeyRateLimit7dExceeded}} {
		key.RateLimit5h, key.RateLimit1d, key.RateLimit7d = tc.h, tc.d, tc.w
		require.ErrorIs(t, bc.CheckBillingEligibility(ctx, key.User, key, nil, nil, "openai"), tc.err)
	}
}

func TestRewardConcurrentAdmissionAndTaskOwnership(t *testing.T) {
	f := new(finiteReward)
	f.units.Store(1050)
	keys := service.NewAPIKeyService(&rewardKeys{repo: f}, nil, nil, nil, nil, nil, &config.Config{})
	key := &service.APIKey{ID: 5, User: &service.User{ID: 42}}
	var accepted atomic.Int64
	var wg sync.WaitGroup
	start := make(chan struct{})
	for range 100 {
		ctx := keys.WithModelTokenCardAdmission(t.Context(), 42)
		require.True(t, service.DeferPaymentToModelTokenCard(ctx, 42, service.ErrInsufficientBalance))
		wg.Add(1)
		go func() {
			<-start
			defer wg.Done()
			hold, full, err := service.ReserveModelTokenCard(ctx, key, "gpt-6", "openai", service.InflightEstimateRequest{BodyBytes: 5, MaxTokens: 5})
			if err != nil {
				if !errors.Is(err, service.ErrInsufficientBalance) {
					t.Error(err)
				}
				return
			}
			if !full || hold == nil {
				t.Error("partial reservation admitted")
				return
			}
			accepted.Add(1)
			hold.Submit()
			hold.HandlerDone()
		}()
	}
	close(start)
	wg.Wait()
	require.EqualValues(t, 7, accepted.Load())
	require.Zero(t, f.units.Load())
	require.Zero(t, f.released.Load())
}

func TestRewardReservationCap(t *testing.T) {
	const limit = 100_000 * service.RewardUnitsPerToken
	cards := new(finiteReward)
	auth := service.NewAPIKeyService(&rewardKeys{repo: cards}, nil, nil, nil, nil, nil, &config.Config{})
	key := &service.APIKey{ID: 5, User: &service.User{ID: 42}}
	for _, tokens := range []int{99_999, 100_000, 100_001} {
		cards.units.Store(2 * limit)
		ctx := auth.WithModelTokenCardAdmission(t.Context(), 42)
		hold, full, err := service.ReserveModelTokenCard(ctx, key, "gpt-6", "openai",
			service.InflightEstimateRequest{BodyBytes: tokens - 2, MaxTokens: 1})
		require.NoError(t, err)
		require.Equal(t, tokens <= 100_000, full)
		require.NotNil(t, hold)
		require.Len(t, hold.Reservations, 1)
		require.EqualValues(t, min(int64(tokens)*service.RewardUnitsPerToken, int64(limit)), hold.Reservations[0].ReservedUnits)
		hold.HandlerDone()
	}
}

func TestRewardCostBucketsAndRounding(t *testing.T) {
	c := service.UsageBillingCommand{GrossActualCost: 1.1, InputTokens: 2, OutputTokens: 3, CacheCreationTokens: 1, CacheReadTokens: 10,
		RewardPrices: service.ModelTokenCardPrices{Input: 0.2, Output: 0.6, Creation: 0.15, Read: 0.05, ExcludedCost: 0.1}}
	require.EqualValues(t, 120, c.RewardUnits())
	for n, want := range map[int64]float64{0: 0, 10: 0.1, 20: 0.2, 50: 0.5, 80: 0.8, 90: 0.95, 105: 0.975, 120: 1, 130: 1} {
		require.Equal(t, want, c.RewardCost(n))
	}
	c.ImageCount = 1
	require.Zero(t, c.RewardCost(70))
	c = service.UsageBillingCommand{GrossActualCost: 0.00000001, CacheReadTokens: 2}
	require.Zero(t, c.RewardCost(1))
	require.Equal(t, 0.00000001, c.RewardCost(6))
}

func TestRewardStatsFilter(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	mock.ExpectQuery("ul.billing_status = 'settled' OR .*ul.billing_status IS NULL AND ul.actual_cost > 0").
		WillReturnRows(sqlmock.NewRows([]string{"user_id", "platform", "total", "today"}).AddRow(42, "openai", 0, 0))
	stats, err := repository.NewUsageLogRepository(nil, db).GetBatchUserUsageStats(t.Context(), []int64{42}, time.Time{}, time.Time{})
	require.NoError(t, err)
	require.Len(t, stats[42].ByPlatform, 1)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestRewardApplyTransaction(t *testing.T) {
	for _, tc := range []struct {
		name               string
		sub, fail, invalid bool
	}{
		{"balance", false, false, false}, {"subscription", true, false, false}, {"rollback", false, true, false}, {"foreign hold", false, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, m, err := sqlmock.New()
			require.NoError(t, err)
			defer db.Close()
			repo := repository.NewUsageBillingRepository(nil, db)
			c := &service.UsageBillingCommand{RequestID: "r", UserID: 42, APIKeyID: 5, Model: "alias", EffectiveBillingModel: "gpt-6", GrossActualCost: 1, BalanceCost: 1,
				APIKeyQuotaCost: 1, APIKeyRateLimitCost: 1, InputTokens: 10,
				RewardHold: &service.ModelTokenCardHold{RequestID: "r", EstimatedModel: "gpt-6", Reservations: []service.ModelTokenCardReservation{
					{CardID: 8, ReservationID: "b", ReservedUnits: 20}, {CardID: 7, ReservationID: "a", ReservedUnits: 30},
				}}}
			if tc.sub {
				id := int64(22)
				c.SubscriptionID = &id
				c.SubscriptionCost = 1
				c.BalanceCost = 0
			}
			m.ExpectBegin()
			m.ExpectQuery("INSERT INTO usage_billing_dedup").WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(1))
			m.ExpectQuery("FROM usage_billing_dedup_archive").WillReturnRows(sqlmock.NewRows([]string{"request_fingerprint"}))
			holds := sqlmock.NewRows([]string{"reservation_id", "card_id", "reserved_units"}).AddRow("a", 7, 30)
			if !tc.invalid {
				holds.AddRow("b", 8, 20)
			}
			m.ExpectQuery("FROM user_model_token_card_reservations.*status='reserved'.*FOR UPDATE").WithArgs(`{"b","a"}`, 42, 5, "r", "gpt-6").WillReturnRows(holds)
			if tc.invalid {
				m.ExpectRollback()
				_, err = repo.Apply(t.Context(), c)
				require.ErrorIs(t, err, service.ErrModelTokenCardInvalidReservation)
				require.NoError(t, m.ExpectationsWereMet())
				return
			}
			// Each card also has other requests in flight. Only the first can
			// draw 10 units beyond its own hold; the second is fully reserved.
			m.ExpectQuery("ORDER BY priority DESC, expires_at ASC NULLS LAST, id ASC FOR UPDATE").WillReturnRows(addModelTokenCard(addModelTokenCard(modelTokenCardRows(), 7, 90), 8, 100))
			for _, v := range []struct {
				id, held, n int
				hold        string
				cost        float64
			}{{7, 30, 40, "a", 0.4}, {8, 20, 20, "b", 0.2}} {
				m.ExpectExec("UPDATE user_model_token_card_reservations").WithArgs(v.hold, "settled", v.n).WillReturnResult(sqlmock.NewResult(0, 1))
				m.ExpectQuery("UPDATE user_model_token_cards.*exhausted").WithArgs(v.id, v.held, v.n).WillReturnRows(sqlmock.NewRows([]string{"remaining"}).AddRow(0))
				m.ExpectExec("INSERT INTO user_model_token_card_ledgers").WithArgs(v.id, 42, 5, "r", v.hold, "alias", "gpt-6", v.n, sqlmock.AnyArg(), v.cost, 0).WillReturnResult(sqlmock.NewResult(1, 1))
			}
			if tc.sub {
				m.ExpectExec("UPDATE user_subscriptions").WithArgs(0.4, 22).WillReturnResult(sqlmock.NewResult(0, 1))
			} else {
				m.ExpectQuery("UPDATE users").WithArgs(0.4, 42).WillReturnRows(sqlmock.NewRows([]string{"balance"}).AddRow(9.6))
			}
			m.ExpectQuery("UPDATE api_keys SET quota_used").WithArgs(1.0, 5, sqlmock.AnyArg(), sqlmock.AnyArg()).WillReturnRows(sqlmock.NewRows([]string{"exhausted"}).AddRow(false))
			window := m.ExpectExec("UPDATE api_keys SET usage_5h").WithArgs(1.0, 5)
			failure := errors.New("window update failed")
			if tc.fail {
				window.WillReturnError(failure)
				m.ExpectRollback()
			} else {
				window.WillReturnResult(sqlmock.NewResult(0, 1))
				m.ExpectCommit()
			}
			got, err := repo.Apply(t.Context(), c)
			if tc.fail {
				require.ErrorIs(t, err, failure)
			} else {
				require.NoError(t, err)
				require.EqualValues(t, 60, got.RewardUnitsUsed)
				require.Equal(t, c.GrossActualCost, got.RewardCoveredCost+got.BalanceCharged+got.SubscriptionCharged)
				require.Equal(t, tc.sub, got.SubscriptionCharged > 0)
				m.ExpectBegin()
				m.ExpectQuery("INSERT INTO usage_billing_dedup").WillReturnRows(sqlmock.NewRows([]string{"id"}))
				m.ExpectQuery("FROM usage_billing_dedup").WillReturnRows(sqlmock.NewRows([]string{"request_fingerprint"}).AddRow(c.RequestFingerprint))
				m.ExpectRollback()
				replay, err := repo.Apply(t.Context(), c)
				require.NoError(t, err)
				require.False(t, replay.Applied)
			}
			require.NoError(t, m.ExpectationsWereMet())
		})
	}
}

func TestRewardDualBoundSettlement(t *testing.T) {
	t.Run("fractional_cap_no_overlap_across_cards", func(t *testing.T) {
		db, m, err := sqlmock.New()
		require.NoError(t, err)
		defer db.Close()
		repo := repository.NewUsageBillingRepository(nil, db)
		cap1 := decimal.RequireFromString("0.015")
		c := &service.UsageBillingCommand{
			RequestID: "r-frac", UserID: 42, APIKeyID: 5, Model: "alias", EffectiveBillingModel: "gpt-6",
			GrossActualCost: 1, BalanceCost: 1, APIKeyQuotaCost: 1, APIKeyRateLimitCost: 1, InputTokens: 10,
			RewardHold: &service.ModelTokenCardHold{
				RequestID: "r-frac", EstimatedModel: "gpt-6",
				Reservations: []service.ModelTokenCardReservation{
					{CardID: 7, ReservationID: "h1", ReservedUnits: 20, ReservedCoveredCost: cap1},
					{CardID: 8, ReservationID: "h2", ReservedUnits: 80, ReservedCoveredCost: decimal.Zero},
				},
			},
		}
		m.ExpectBegin()
		m.ExpectQuery("INSERT INTO usage_billing_dedup").WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(1))
		m.ExpectQuery("FROM usage_billing_dedup_archive").WillReturnRows(sqlmock.NewRows([]string{"request_fingerprint"}))
		holds := sqlmock.NewRows([]string{"reservation_id", "card_id", "reserved_units", "reserved_covered_cost"}).
			AddRow("h1", 7, 20, "0.015").
			AddRow("h2", 8, 80, "0")
		m.ExpectQuery("FROM user_model_token_card_reservations.*status='reserved'.*FOR UPDATE").
			WithArgs(`{"h1","h2"}`, 42, 5, "r-frac", "gpt-6").WillReturnRows(holds)
		cards := addModelTokenCardWithCostCap(modelTokenCardRows(), 7, 20, "0.015", "0", "0.015", "active", nil)
		cards = addModelTokenCardWithCostCap(cards, 8, 80, nil, "0", "0", "active", nil)
		m.ExpectQuery("ORDER BY priority DESC, expires_at ASC NULLS LAST, id ASC FOR UPDATE").WillReturnRows(cards)

		// Card 7: cap $0.015 allows at most 1 unit ($0.01) without overlapping card 8.
		m.ExpectExec("UPDATE user_model_token_card_reservations").WithArgs("h1", "settled", int64(1), decimal.RequireFromString("0.01")).WillReturnResult(sqlmock.NewResult(0, 1))
		m.ExpectQuery("UPDATE user_model_token_cards.*exhausted").WithArgs(int64(7), int64(20), cap1, int64(1), decimal.RequireFromString("0.01")).
			WillReturnRows(sqlmock.NewRows([]string{"remaining", "remaining_cost"}).AddRow(99, "0.005"))
		m.ExpectExec("INSERT INTO user_model_token_card_ledgers").WithArgs(int64(7), int64(42), int64(5), "r-frac", "h1", "alias", "gpt-6", int64(1), sqlmock.AnyArg(), decimal.RequireFromString("0.01"), int64(99), sqlmock.AnyArg()).WillReturnResult(sqlmock.NewResult(1, 1))

		// Card 8: unlimited, covers remaining 99 units ($0.99), leaving $0 residual.
		m.ExpectExec("UPDATE user_model_token_card_reservations").WithArgs("h2", "settled", int64(99), decimal.RequireFromString("0.99")).WillReturnResult(sqlmock.NewResult(0, 1))
		m.ExpectQuery("UPDATE user_model_token_cards.*exhausted").WithArgs(int64(8), int64(80), decimal.Zero, int64(99), decimal.RequireFromString("0.99")).
			WillReturnRows(sqlmock.NewRows([]string{"remaining", "remaining_cost"}).AddRow(1, nil))
		m.ExpectExec("INSERT INTO user_model_token_card_ledgers").WithArgs(int64(8), int64(42), int64(5), "r-frac", "h2", "alias", "gpt-6", int64(99), sqlmock.AnyArg(), decimal.RequireFromString("0.99"), int64(1), nil).WillReturnResult(sqlmock.NewResult(1, 1))

		m.ExpectQuery("UPDATE api_keys SET quota_used").WithArgs(1.0, 5, sqlmock.AnyArg(), sqlmock.AnyArg()).WillReturnRows(sqlmock.NewRows([]string{"exhausted"}).AddRow(false))
		m.ExpectExec("UPDATE api_keys SET usage_5h").WithArgs(1.0, 5).WillReturnResult(sqlmock.NewResult(0, 1))
		m.ExpectCommit()

		got, err := repo.Apply(t.Context(), c)
		require.NoError(t, err)
		require.EqualValues(t, 100, got.RewardUnitsUsed)
		require.Equal(t, 1.0, got.RewardCoveredCost)
		require.Zero(t, got.BalanceCharged)
		require.NoError(t, m.ExpectationsWereMet())
	})

	t.Run("revoked_held_card_capped_to_reserved_hold", func(t *testing.T) {
		db, m, err := sqlmock.New()
		require.NoError(t, err)
		defer db.Close()
		repo := repository.NewUsageBillingRepository(nil, db)
		heldCost := decimal.RequireFromString("0.20")
		c := &service.UsageBillingCommand{
			RequestID: "r-revoked", UserID: 42, APIKeyID: 5, Model: "alias", EffectiveBillingModel: "gpt-6",
			GrossActualCost: 1, BalanceCost: 1, APIKeyQuotaCost: 1, APIKeyRateLimitCost: 1, InputTokens: 10,
			RewardHold: &service.ModelTokenCardHold{
				RequestID: "r-revoked", EstimatedModel: "gpt-6",
				Reservations: []service.ModelTokenCardReservation{
					{CardID: 7, ReservationID: "h1", ReservedUnits: 30, ReservedCoveredCost: heldCost},
				},
			},
		}
		m.ExpectBegin()
		m.ExpectQuery("INSERT INTO usage_billing_dedup").WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(1))
		m.ExpectQuery("FROM usage_billing_dedup_archive").WillReturnRows(sqlmock.NewRows([]string{"request_fingerprint"}))
		holds := sqlmock.NewRows([]string{"reservation_id", "card_id", "reserved_units", "reserved_covered_cost"}).
			AddRow("h1", 7, 30, "0.20")
		m.ExpectQuery("FROM user_model_token_card_reservations.*status='reserved'.*FOR UPDATE").
			WithArgs(`{"h1"}`, 42, 5, "r-revoked", "gpt-6").WillReturnRows(holds)
		now := time.Now()
		cards := addModelTokenCardWithCostCap(modelTokenCardRows(), 7, 30, "1.00", "0", "0.20", "revoked", now)
		m.ExpectQuery("ORDER BY priority DESC, expires_at ASC NULLS LAST, id ASC FOR UPDATE").WillReturnRows(cards)

		// Revoked card may only use up to reservedCost ($0.20 -> 20 units), NOT the full $1.00 cap.
		m.ExpectExec("UPDATE user_model_token_card_reservations").WithArgs("h1", "settled", int64(20), decimal.RequireFromString("0.20")).WillReturnResult(sqlmock.NewResult(0, 1))
		m.ExpectQuery("UPDATE user_model_token_cards.*exhausted").WithArgs(int64(7), int64(30), heldCost, int64(20), decimal.RequireFromString("0.20")).
			WillReturnRows(sqlmock.NewRows([]string{"remaining", "remaining_cost"}).AddRow(80, "0.80"))
		m.ExpectExec("INSERT INTO user_model_token_card_ledgers").WithArgs(int64(7), int64(42), int64(5), "r-revoked", "h1", "alias", "gpt-6", int64(20), sqlmock.AnyArg(), decimal.RequireFromString("0.20"), int64(80), sqlmock.AnyArg()).WillReturnResult(sqlmock.NewResult(1, 1))

		m.ExpectQuery("UPDATE users").WithArgs(0.8, 42).WillReturnRows(sqlmock.NewRows([]string{"balance"}).AddRow(9.2))
		m.ExpectQuery("UPDATE api_keys SET quota_used").WithArgs(1.0, 5, sqlmock.AnyArg(), sqlmock.AnyArg()).WillReturnRows(sqlmock.NewRows([]string{"exhausted"}).AddRow(false))
		m.ExpectExec("UPDATE api_keys SET usage_5h").WithArgs(1.0, 5).WillReturnResult(sqlmock.NewResult(0, 1))
		m.ExpectCommit()

		got, err := repo.Apply(t.Context(), c)
		require.NoError(t, err)
		require.EqualValues(t, 20, got.RewardUnitsUsed)
		require.Equal(t, 0.2, got.RewardCoveredCost)
		require.Equal(t, 0.8, got.BalanceCharged)
		require.NoError(t, m.ExpectationsWereMet())
	})

	t.Run("reservation_scan_error_returns_error_and_rolls_back", func(t *testing.T) {
		db, m, err := sqlmock.New()
		require.NoError(t, err)
		defer db.Close()
		repo := repository.NewUsageBillingRepository(nil, db)
		c := &service.UsageBillingCommand{
			RequestID: "r-scanerr", UserID: 42, APIKeyID: 5, Model: "alias", EffectiveBillingModel: "gpt-6",
			GrossActualCost: 1, BalanceCost: 1, InputTokens: 10,
			RewardHold: &service.ModelTokenCardHold{
				RequestID: "r-scanerr", EstimatedModel: "gpt-6",
				Reservations: []service.ModelTokenCardReservation{
					{CardID: 7, ReservationID: "h1", ReservedUnits: 30},
				},
			},
		}
		m.ExpectBegin()
		m.ExpectQuery("INSERT INTO usage_billing_dedup").WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(1))
		m.ExpectQuery("FROM usage_billing_dedup_archive").WillReturnRows(sqlmock.NewRows([]string{"request_fingerprint"}))
		holds := sqlmock.NewRows([]string{"reservation_id", "card_id", "reserved_units", "reserved_covered_cost"}).
			AddRow("h1", 7, "not-an-int", "0")
		m.ExpectQuery("FROM user_model_token_card_reservations.*status='reserved'.*FOR UPDATE").
			WithArgs(`{"h1"}`, 42, 5, "r-scanerr", "gpt-6").WillReturnRows(holds)
		m.ExpectRollback()

		_, err = repo.Apply(t.Context(), c)
		require.Error(t, err)
		require.NoError(t, m.ExpectationsWereMet())
	})
}

// Opt in with REWARD_TEST_PG_BIN pointing to a PostgreSQL bin directory.
// A private cluster keeps the contention test independent of application data.
func rewardTestDatabase(t *testing.T) *sql.DB {
	t.Helper()
	bin := os.Getenv("REWARD_TEST_PG_BIN")
	if bin == "" {
		t.Skip("requires local PostgreSQL binaries")
	}
	dir := t.TempDir()
	cluster := filepath.Join(dir, "cluster")
	password := uuid.NewString()
	pw := filepath.Join(dir, "pw")
	require.NoError(t, os.WriteFile(pw, []byte(password), 0600))
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	require.NoError(t, err)
	port := listener.Addr().(*net.TCPAddr).Port
	require.NoError(t, listener.Close())
	run := func(name string, args ...string) {
		cmd := exec.Command(filepath.Join(bin, name), args...)
		if name == "pg_ctl" && len(args) > 0 && args[len(args)-1] == "start" {
			// Avoid pipe inheritance on Windows where postgres.exe keeps stdout/stderr open.
			require.NoError(t, cmd.Run())
			return
		}
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, "%s", out)
	}
	run("initdb", "-D", cluster, "--no-sync", "--no-locale", "-E", "UTF8", "-U", "reward_test", "-A", "scram-sha-256", "--pwfile="+pw)
	opts := fmt.Sprintf("-h 127.0.0.1 -p %d -c shared_buffers=12MB -c max_connections=20", port)
	run("pg_ctl", "-D", cluster, "-l", filepath.Join(dir, "postgres.log"), "-o", opts, "-w", "start")
	t.Cleanup(func() { run("pg_ctl", "-D", cluster, "-m", "fast", "-w", "stop") })
	db, err := sql.Open("postgres", fmt.Sprintf("host=127.0.0.1 port=%d dbname=postgres user=reward_test password=%s sslmode=disable", port, password))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	return db
}

func TestRewardPostgresContention(t *testing.T) {
	db := rewardTestDatabase(t)
	db.SetMaxOpenConns(12)
	exec := func(query string) {
		_, e := db.ExecContext(t.Context(), query)
		require.NoError(t, e)
	}
	exec(`CREATE TABLE usage_billing_dedup(id bigserial,request_id text,api_key_id bigint,request_fingerprint text,unique(request_id,api_key_id));
 CREATE TABLE usage_billing_dedup_archive(LIKE usage_billing_dedup);
 CREATE TABLE users(id bigint,balance numeric,updated_at timestamptz,deleted_at timestamptz);
 INSERT INTO users(id,balance) VALUES(42,10);
 CREATE TABLE api_keys(id bigint,quota numeric,quota_used numeric,status text,updated_at timestamptz,deleted_at timestamptz,
 usage_5h numeric,usage_1d numeric,usage_7d numeric,window_5h_start timestamptz,window_1d_start timestamptz,window_7d_start timestamptz);
 INSERT INTO api_keys(id,quota,quota_used,status,usage_5h,usage_1d,usage_7d) VALUES(5,10,0,'active',0,0,0);
 CREATE TABLE groups(id bigint,platform text);
 CREATE TABLE accounts(id bigint,platform text);
 INSERT INTO accounts VALUES(11,'openai');
 CREATE TABLE usage_logs(id bigserial,user_id bigint,api_key_id bigint,account_id bigint,request_id text,model text,requested_model text,
 upstream_model text,upstream_response_model text,upstream_model_mismatch boolean,group_id bigint,subscription_id bigint,
 input_tokens int,output_tokens int,cache_creation_tokens int,cache_read_tokens int,cache_creation_5m_tokens int,cache_creation_1h_tokens int,
 image_output_tokens int,image_output_cost numeric,image_input_tokens int,image_input_cost numeric,input_cost numeric,output_cost numeric,
 cache_creation_cost numeric,cache_read_cost numeric,total_cost numeric,actual_cost numeric,rate_multiplier numeric,account_rate_multiplier numeric,
 billing_type int,request_type int,stream boolean,openai_ws_mode boolean,duration_ms int,first_token_ms int,user_agent text,ip_address text,
 image_count int,image_size text,image_input_size text,image_output_size text,image_size_source text,image_size_breakdown jsonb,video_count int,
 video_resolution text,video_duration_seconds int,service_tier text,reasoning_effort text,requested_reasoning_effort text,inbound_endpoint text,
 upstream_endpoint text,cache_ttl_overridden boolean,long_context_billing_applied boolean,channel_id bigint,model_mapping_chain text,billing_tier text,
 billing_mode text,account_stats_cost numeric,upstream_request_id text,session_id text,native_compaction_v2 boolean,created_at timestamptz,
 unique(request_id,api_key_id));`)
	for _, file := range []string{"243_add_model_token_cards.sql", "244_add_reward_usage_log_fields.sql", "247_reconcile_reward_card_display_and_code.sql", "249_add_reward_card_cost_cap.sql"} {
		sqlBytes, e := os.ReadFile("../../migrations/" + file)
		require.NoError(t, e)
		exec(string(sqlBytes))
	}
	exec(`INSERT INTO user_model_token_cards(user_id,model_patterns,total_units) VALUES(42,'["gpt-*"]',100)`)
	cards := repository.NewModelTokenCardRepository(db)
	billing := repository.NewUsageBillingRepository(nil, db)
	var wg sync.WaitGroup
	var held atomic.Int64
	var winner atomic.Pointer[service.UsageBillingCommand]
	for i := range 100 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			id := fmt.Sprintf("r%d", i)
			got, e := cards.ReserveUnits(t.Context(), service.ModelTokenCardReserveParams{UserID: 42, APIKeyID: 5, RequestID: id, EstimatedModel: "gpt-6", Platform: "openai", Units: 100, ExpiresAt: time.Now().Add(time.Hour)})
			if e != nil {
				t.Error(e)
				return
			}
			held.Add(got.ReservedUnits)
			if got.ReservedUnits > 0 {
				winner.Store(&service.UsageBillingCommand{RequestID: id, UserID: 42, APIKeyID: 5, AccountID: 11, InputTokens: 10, Model: "alias", EffectiveBillingModel: "gpt-6",
					GrossActualCost: 1, BalanceCost: 1, APIKeyQuotaCost: 1, APIKeyRateLimitCost: 1, RewardHold: &service.ModelTokenCardHold{RequestID: id, EstimatedModel: "gpt-6", Platform: "openai", Reservations: got.Reservations},
					RewardLog: &service.UsageLog{RequestID: id, UserID: 42, APIKeyID: 5, AccountID: 11, Model: "alias", InputTokens: 10}})
			}
		}()
	}
	wg.Wait()
	require.EqualValues(t, 100, held.Load())
	cmd := winner.Load()
	require.NotNil(t, cmd)
	// Force a failure after ledger insertion; the entire transaction must roll back.
	exec("ALTER TABLE api_keys ADD CONSTRAINT reject_usage CHECK(usage_5h=0)")
	_, err := billing.Apply(t.Context(), cmd)
	require.ErrorContains(t, err, "reject_usage")
	card, err := cards.GetByID(t.Context(), 1)
	require.NoError(t, err)
	require.EqualValues(t, 100, card.ReservedUnits)
	require.Zero(t, card.UsedUnits)
	exec("ALTER TABLE api_keys DROP CONSTRAINT reject_usage")
	var applied atomic.Int64
	for range 10 {
		wg.Add(1)
		go func(c service.UsageBillingCommand) {
			defer wg.Done()
			res, e := billing.Apply(t.Context(), &c)
			if e != nil {
				t.Error(e)
				return
			}
			if res.Applied {
				applied.Add(1)
			}
		}(*cmd)
	}
	wg.Wait()
	require.EqualValues(t, 1, applied.Load())
	var valid bool
	require.NoError(t, db.QueryRow(`SELECT
 (SELECT count(*)=1 FROM user_model_token_card_ledgers WHERE units_deducted=100 AND covered_cost=1)
 AND (SELECT used_units=100 AND reserved_units=0 AND status='exhausted' FROM user_model_token_cards)
 AND (SELECT balance=10 FROM users)
 AND (SELECT quota_used=1 AND usage_5h=1 AND usage_1d=1 AND usage_7d=1 FROM api_keys)
 AND (SELECT billing_status='settled' AND gross_actual_cost=1 AND actual_cost=0 AND reward_covered_cost=1 AND reward_units_used=100 AND effective_billing_model='gpt-6' FROM usage_logs)`).Scan(&valid))
	require.True(t, valid)
	stats, err := repository.NewUsageLogRepository(nil, db).GetBatchUserUsageStats(t.Context(), []int64{42}, time.Time{}, time.Time{})
	require.NoError(t, err)
	require.Len(t, stats[42].ByPlatform, 1)
}
