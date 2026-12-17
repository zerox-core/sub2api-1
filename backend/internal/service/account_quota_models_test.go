//go:build unit

package service

import (
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/stretchr/testify/require"
)

func TestBuildAccountQuotaWindowBreakdown(t *testing.T) {
	used := 71.0
	resetAt := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	start := resetAt.Add(-7 * 24 * time.Hour)

	stats := []usagestats.ModelStat{
		{
			Model:           "gpt-5.3-codex",
			Requests:        120,
			InputTokens:     5_000_000,
			OutputTokens:    1_000_000,
			CacheReadTokens: 140_000_000,
			TotalTokens:     146_000_000,
			Cost:            91.0,
		},
		{
			Model:           "gpt-5.2-codex",
			Requests:        15,
			InputTokens:     400_000,
			OutputTokens:    100_000,
			CacheReadTokens: 10_000_000,
			TotalTokens:     10_500_000,
			Cost:            9.0,
		},
	}

	deltas := map[string]float64{
		"gpt-5.3-codex": 12.5,
	}

	got := buildAccountQuotaWindowBreakdown("7d", &used, &resetAt, start, resetAt, true, stats, deltas)
	require.Equal(t, "7d", got.WindowKey)
	require.Equal(t, int64(135), got.TotalRequests)
	require.Equal(t, int64(156_500_000), got.TotalTokens)
	require.InDelta(t, 100.0, got.TotalCost1x, 0.001)
	require.InDelta(t, 12.5, got.MeasuredTotalPct, 0.001)
	require.Len(t, got.Models, 2)

	require.Equal(t, "gpt-5.3-codex", got.Models[0].Model)
	require.InDelta(t, 91.0, got.Models[0].CostSharePct, 0.1)
	require.InDelta(t, 64.6, got.Models[0].EstQuotaPct, 0.1)
	require.NotNil(t, got.Models[0].MeasuredDeltaPct)
	require.InDelta(t, 12.5, *got.Models[0].MeasuredDeltaPct, 0.01)

	require.Equal(t, "gpt-5.2-codex", got.Models[1].Model)
	require.InDelta(t, 9.0, got.Models[1].CostSharePct, 0.1)
	require.InDelta(t, 6.4, got.Models[1].EstQuotaPct, 0.1)
	require.Nil(t, got.Models[1].MeasuredDeltaPct)
}

func TestApplyCodexModelQuotaDeltas(t *testing.T) {
	reset5h := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	reset7d := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)

	prev := map[string]any{
		"codex_5h_used_percent": 10.0,
		"codex_5h_reset_at":     reset5h.Format(time.RFC3339),
		"codex_7d_used_percent": 40.0,
		"codex_7d_reset_at":     reset7d.Format(time.RFC3339),
	}

	updates := map[string]any{
		"codex_5h_used_percent": 14.0,
		"codex_5h_reset_at":     reset5h.Add(30 * time.Second).Format(time.RFC3339), // within jitter
		"codex_7d_used_percent": 42.0,
		"codex_7d_reset_at":     reset7d.Format(time.RFC3339),
	}

	applyCodexModelQuotaDeltas(prev, updates, "gpt-5.3-codex")
	d5 := readMatchingWindowDeltas(updates, "5h", &reset5h)
	d7 := readMatchingWindowDeltas(updates, "7d", &reset7d)
	require.InDelta(t, 4.0, d5["gpt-5.3-codex"], 0.01)
	require.InDelta(t, 2.0, d7["gpt-5.3-codex"], 0.01)

	// Next request in same window accumulates delta
	prev2 := map[string]any{
		"codex_5h_used_percent":       14.0,
		"codex_5h_reset_at":           reset5h.Format(time.RFC3339),
		CodexModelQuotaDeltasExtraKey: updates[CodexModelQuotaDeltasExtraKey],
	}
	updates2 := map[string]any{
		"codex_5h_used_percent": 17.5,
		"codex_5h_reset_at":     reset5h.Format(time.RFC3339),
	}
	applyCodexModelQuotaDeltas(prev2, updates2, "gpt-5.3-codex")
	d5b := readMatchingWindowDeltas(updates2, "5h", &reset5h)
	require.InDelta(t, 7.5, d5b["gpt-5.3-codex"], 0.01)

	// Window reset clears previous window deltas
	newReset5h := reset5h.Add(5 * time.Hour)
	prev3 := map[string]any{
		"codex_5h_used_percent":       17.5,
		"codex_5h_reset_at":           reset5h.Format(time.RFC3339),
		CodexModelQuotaDeltasExtraKey: updates2[CodexModelQuotaDeltasExtraKey],
	}
	updates3 := map[string]any{
		"codex_5h_used_percent": 3.0,
		"codex_5h_reset_at":     newReset5h.Format(time.RFC3339),
	}
	applyCodexModelQuotaDeltas(prev3, updates3, "gpt-5.2-codex")
	d5c := readMatchingWindowDeltas(updates3, "5h", &newReset5h)
	require.Empty(t, d5c)
}
