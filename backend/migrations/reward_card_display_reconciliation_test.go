package migrations

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRewardCardDisplayReconciliationMigration(t *testing.T) {
	// The production 245 and Portal 246 can both be in the migration ledger.
	// Reconcile their contracts in a new file instead of rewriting their checksums.
	content, err := FS.ReadFile("247_reconcile_reward_card_display_and_code.sql")
	require.NoError(t, err)
	sql := strings.Join(strings.Fields(string(content)), " ")
	require.NotContains(t, sql, "schema_migrations")

	t.Run("retain existing Portal labels", func(t *testing.T) {
		require.Contains(t, sql, "SET display_label = '' WHERE display_label IS NULL")
		require.Contains(t, sql, "ALTER COLUMN display_label SET DEFAULT ''")
		require.Contains(t, sql, "ALTER COLUMN display_label SET NOT NULL")
		require.Contains(t, sql, "NOT EXISTS ( SELECT 1 FROM user_model_token_cards WHERE char_length(display_label) > 80 ) THEN ALTER TABLE user_model_token_cards ALTER COLUMN display_label TYPE VARCHAR(80)")
	})

	t.Run("only backfill missing codes without truncating large IDs", func(t *testing.T) {
		require.Contains(t, sql, "TO_CHAR(created_at AT TIME ZONE 'UTC', 'YYMM')")
		require.Contains(t, sql, "LPAD(id::text, GREATEST(6, length(id::text)), '0') WHERE card_code IS NULL OR card_code = ''")
		require.Contains(t, sql, "USING ERRCODE = '23505'")
	})

	t.Run("enforce uniqueness only on issued codes", func(t *testing.T) {
		require.Contains(t, sql, "CREATE UNIQUE INDEX IF NOT EXISTS idx_model_token_cards_card_code ON user_model_token_cards (card_code) WHERE card_code IS NOT NULL AND card_code <> ''")
		require.Contains(t, sql, "indrelid = 'user_model_token_cards'::regclass")
		require.Contains(t, sql, "pg_get_expr(indpred, indrelid)")
	})
}
