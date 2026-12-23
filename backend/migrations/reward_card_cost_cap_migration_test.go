package migrations

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRewardCardCostCapMigration(t *testing.T) {
	content, err := FS.ReadFile("249_add_reward_card_cost_cap.sql")
	require.NoError(t, err)
	raw := string(content)
	require.Equal(t, 2, strings.Count(raw, "DO $$"))
	require.Equal(t, 2, strings.Count(raw, "END $$;"))
	require.NotContains(t, raw, "DO $\n")
	require.NotContains(t, raw, "DO $\r\n")
	require.NotContains(t, raw, "END $;")

	sql := strings.Join(strings.Fields(raw), " ")
	require.Contains(t, sql, "max_covered_cost NUMERIC(20,8)")
	require.Contains(t, sql, "used_covered_cost NUMERIC(20,8) NOT NULL DEFAULT 0")
	require.Contains(t, sql, "reserved_covered_cost NUMERIC(20,8) NOT NULL DEFAULT 0")
	require.Contains(t, sql, "unit_multiplier NUMERIC(10,4) NOT NULL DEFAULT 1.0000")
	require.Contains(t, sql, "CHECK (unit_multiplier > 0)")
	require.Contains(t, sql, "settled_covered_cost NUMERIC(20,8) NOT NULL DEFAULT 0")
	require.Contains(t, sql, "remaining_cost_after NUMERIC(20,8)")
	require.Contains(t, sql, "SUM(COALESCE(covered_cost, 0))")
	require.Contains(t, sql, "max_covered_cost IS NULL OR used_covered_cost + reserved_covered_cost <= max_covered_cost")
}
