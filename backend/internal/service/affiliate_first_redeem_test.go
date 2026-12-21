package service

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestComputeAffiliateFirstRedeemCardUnits(t *testing.T) {
	require.Equal(t, int64(50_000_000), ComputeAffiliateFirstRedeemCardUnits(10))
	require.Equal(t, int64(25_000_000), ComputeAffiliateFirstRedeemCardUnits(5))
	require.Equal(t, int64(5_000_000), ComputeAffiliateFirstRedeemCardUnits(1))
	require.Equal(t, int64(125_000_000), ComputeAffiliateFirstRedeemCardUnits(25))
	require.Equal(t, int64(0), ComputeAffiliateFirstRedeemCardUnits(0))
	require.Equal(t, int64(0), ComputeAffiliateFirstRedeemCardUnits(-5))
}

func TestFormatAffiliateRewardCardTitle(t *testing.T) {
	require.Equal(t, "邀请首充返利 · 5M GPT通用卡", FormatAffiliateRewardCardTitle(50_000_000))
	require.Equal(t, "邀请首充返利 · 2.5M GPT通用卡", FormatAffiliateRewardCardTitle(25_000_000))
	require.Equal(t, "邀请首充返利 · 500K GPT通用卡", FormatAffiliateRewardCardTitle(5_000_000))
}

type stubUserGroupRateRepoWithDiscount struct {
	UserGroupRateRepository
	userRate  *float64
	discount  float64
	expiresAt *time.Time
}

func (s *stubUserGroupRateRepoWithDiscount) GetByUserAndGroup(context.Context, int64, int64) (*float64, error) {
	return s.userRate, nil
}
func (s *stubUserGroupRateRepoWithDiscount) GetActiveRateDiscount(context.Context, int64) (float64, *time.Time, error) {
	return s.discount, s.expiresAt, nil
}

func TestUserGroupRateResolver_AppliesActiveTimeLimitedDiscount(t *testing.T) {
	future := time.Now().Add(24 * time.Hour)
	repo := &stubUserGroupRateRepoWithDiscount{
		discount:  0.90,
		expiresAt: &future,
	}
	resolver := newUserGroupRateResolver(repo, nil, time.Minute, nil, "test")

	// Group default 0.20 * 0.90 = 0.18
	got := resolver.Resolve(context.Background(), 42, 16, 0.20)
	require.InDelta(t, 0.18, got, 1e-9)

	// User-specific group rate 0.15 * 0.90 = 0.135
	custom := 0.15
	repo.userRate = &custom
	resolver2 := newUserGroupRateResolver(repo, nil, time.Minute, nil, "test")
	got2 := resolver2.Resolve(context.Background(), 42, 16, 0.20)
	require.InDelta(t, 0.135, got2, 1e-9)

	// Expired discount returns full 0.20
	past := time.Now().Add(-time.Minute)
	expiredRepo := &stubUserGroupRateRepoWithDiscount{
		discount:  0.90,
		expiresAt: &past,
	}
	resolver3 := newUserGroupRateResolver(expiredRepo, nil, time.Minute, nil, "test")
	got3 := resolver3.Resolve(context.Background(), 42, 16, 0.20)
	require.InDelta(t, 0.20, got3, 1e-9)
}
