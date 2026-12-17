package service

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
)

const (
	// CodexModelQuotaDeltasExtraKey stores lightweight real-time per-model quota percent deltas
	// accumulated whenever upstream codex_5h_used_percent / codex_7d_used_percent increases.
	CodexModelQuotaDeltasExtraKey = "codex_model_quota_deltas"

	codexQuotaWindow5h = 5 * time.Hour
	codexQuotaWindow7d = 7 * 24 * time.Hour
	// codexResetAnchorJitter avoids clearing delta state due to minor upstream clock jitter.
	codexResetAnchorJitter = 2 * time.Minute
)

// AccountQuotaModelItem represents a single model's usage & quota attribution inside a 5h/7d window.
type AccountQuotaModelItem struct {
	Model               string   `json:"model"`
	Requests            int64    `json:"requests"`
	InputTokens         int64    `json:"input_tokens"`
	OutputTokens        int64    `json:"output_tokens"`
	CacheCreationTokens int64    `json:"cache_creation_tokens"`
	CacheReadTokens     int64    `json:"cache_read_tokens"`
	TotalTokens         int64    `json:"total_tokens"`
	Cost1x              float64  `json:"cost_1x"`
	CostSharePct        float64  `json:"cost_share_pct"`
	EstQuotaPct         float64  `json:"est_quota_pct"`
	MeasuredDeltaPct    *float64 `json:"measured_delta_pct,omitempty"`
}

// AccountQuotaWindowBreakdown represents per-model quota attribution for a single window (5h or 7d).
type AccountQuotaWindowBreakdown struct {
	WindowKey        string                  `json:"window_key"`
	UsedPercent      *float64                `json:"used_percent,omitempty"`
	ResetAt          *time.Time              `json:"reset_at,omitempty"`
	WindowStart      time.Time               `json:"window_start"`
	WindowEnd        time.Time               `json:"window_end"`
	HasResetAnchor   bool                    `json:"has_reset_anchor"`
	TotalRequests    int64                   `json:"total_requests"`
	TotalTokens      int64                   `json:"total_tokens"`
	TotalCost1x      float64                 `json:"total_cost_1x"`
	MeasuredTotalPct float64                 `json:"measured_total_pct"`
	Models           []AccountQuotaModelItem `json:"models"`
}

// AccountQuotaModelsResponse is returned by GET /api/v1/admin/accounts/:id/quota-models.
type AccountQuotaModelsResponse struct {
	AccountID   int64                       `json:"account_id"`
	AccountName string                      `json:"account_name"`
	Platform    string                      `json:"platform"`
	Type        string                      `json:"type"`
	UpdatedAt   *time.Time                  `json:"updated_at,omitempty"`
	Window5h    AccountQuotaWindowBreakdown `json:"window_5h"`
	Window7d    AccountQuotaWindowBreakdown `json:"window_7d"`
}

// GetAccountQuotaModels computes per-model 5h and 7d quota attribution & token breakdowns for an account.
func (s *AccountUsageService) GetAccountQuotaModels(ctx context.Context, accountID int64) (*AccountQuotaModelsResponse, error) {
	if s == nil || s.accountRepo == nil || s.usageLogRepo == nil {
		return nil, fmt.Errorf("account usage service not initialized")
	}
	account, err := s.accountRepo.GetByID(ctx, accountID)
	if err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	used5h := readExtraFloatPtr(account.Extra, "codex_5h_used_percent")
	reset5h := readExtraTimePtr(account.Extra, "codex_5h_reset_at")
	used7d := readExtraFloatPtr(account.Extra, "codex_7d_used_percent")
	reset7d := readExtraTimePtr(account.Extra, "codex_7d_reset_at")
	updatedAt := readExtraTimePtr(account.Extra, "codex_usage_updated_at")

	start5h, end5h, anchored5h := resolveQuotaWindowRange(reset5h, codexQuotaWindow5h, now)
	start7d, end7d, anchored7d := resolveQuotaWindowRange(reset7d, codexQuotaWindow7d, now)

	models5h, err := s.usageLogRepo.GetModelStatsWithFilters(ctx, start5h, end5h, 0, 0, accountID, 0, nil, nil, nil)
	if err != nil {
		return nil, fmt.Errorf("get 5h model stats failed: %w", err)
	}
	models7d, err := s.usageLogRepo.GetModelStatsWithFilters(ctx, start7d, end7d, 0, 0, accountID, 0, nil, nil, nil)
	if err != nil {
		return nil, fmt.Errorf("get 7d model stats failed: %w", err)
	}

	deltas5h := readMatchingWindowDeltas(account.Extra, "5h", reset5h)
	deltas7d := readMatchingWindowDeltas(account.Extra, "7d", reset7d)

	return &AccountQuotaModelsResponse{
		AccountID:   account.ID,
		AccountName: account.Name,
		Platform:    account.Platform,
		Type:        account.Type,
		UpdatedAt:   updatedAt,
		Window5h:    buildAccountQuotaWindowBreakdown("5h", used5h, reset5h, start5h, end5h, anchored5h, models5h, deltas5h),
		Window7d:    buildAccountQuotaWindowBreakdown("7d", used7d, reset7d, start7d, end7d, anchored7d, models7d, deltas7d),
	}, nil
}

func resolveQuotaWindowRange(resetAt *time.Time, duration time.Duration, now time.Time) (time.Time, time.Time, bool) {
	if resetAt != nil && !resetAt.IsZero() && now.Before(*resetAt) {
		end := resetAt.UTC()
		return end.Add(-duration), end, true
	}
	end := now.UTC()
	return end.Add(-duration), end, false
}

func buildAccountQuotaWindowBreakdown(
	windowKey string,
	usedPercent *float64,
	resetAt *time.Time,
	windowStart time.Time,
	windowEnd time.Time,
	hasResetAnchor bool,
	stats []usagestats.ModelStat,
	measuredDeltas map[string]float64,
) AccountQuotaWindowBreakdown {
	breakdown := AccountQuotaWindowBreakdown{
		WindowKey:      windowKey,
		UsedPercent:    usedPercent,
		ResetAt:        resetAt,
		WindowStart:    windowStart,
		WindowEnd:      windowEnd,
		HasResetAnchor: hasResetAnchor,
		Models:         make([]AccountQuotaModelItem, 0, len(stats)),
	}

	var totalCost float64
	var totalTokens int64
	var totalRequests int64
	for _, st := range stats {
		totalCost += st.Cost
		totalTokens += st.TotalTokens
		totalRequests += st.Requests
	}

	breakdown.TotalRequests = totalRequests
	breakdown.TotalTokens = totalTokens
	breakdown.TotalCost1x = roundQuotaMetric(totalCost, 4)

	seenModels := make(map[string]struct{}, len(stats))
	for _, st := range stats {
		name := strings.TrimSpace(st.Model)
		if name == "" {
			name = "unknown"
		}
		seenModels[name] = struct{}{}

		var share float64
		if totalCost > 0 {
			share = st.Cost / totalCost
		} else if totalTokens > 0 {
			share = float64(st.TotalTokens) / float64(totalTokens)
		}

		estQuota := 0.0
		if usedPercent != nil && *usedPercent > 0 {
			estQuota = *usedPercent * share
		}

		var measuredPtr *float64
		if measuredDeltas != nil {
			if delta, ok := measuredDeltas[name]; ok && delta > 0 {
				v := roundQuotaMetric(delta, 2)
				measuredPtr = &v
				breakdown.MeasuredTotalPct += v
			}
		}

		breakdown.Models = append(breakdown.Models, AccountQuotaModelItem{
			Model:               name,
			Requests:            st.Requests,
			InputTokens:         st.InputTokens,
			OutputTokens:        st.OutputTokens,
			CacheCreationTokens: st.CacheCreationTokens,
			CacheReadTokens:     st.CacheReadTokens,
			TotalTokens:         st.TotalTokens,
			Cost1x:              roundQuotaMetric(st.Cost, 4),
			CostSharePct:        roundQuotaMetric(share*100, 1),
			EstQuotaPct:         roundQuotaMetric(estQuota, 1),
			MeasuredDeltaPct:    measuredPtr,
		})
	}

	// Include any model that has measured deltas in this window even if no log matched yet.
	for modelName, delta := range measuredDeltas {
		if delta <= 0 {
			continue
		}
		if _, exists := seenModels[modelName]; exists {
			continue
		}
		v := roundQuotaMetric(delta, 2)
		breakdown.MeasuredTotalPct += v
		breakdown.Models = append(breakdown.Models, AccountQuotaModelItem{
			Model:            modelName,
			MeasuredDeltaPct: &v,
		})
	}
	breakdown.MeasuredTotalPct = roundQuotaMetric(breakdown.MeasuredTotalPct, 2)

	sort.Slice(breakdown.Models, func(i, j int) bool {
		if breakdown.Models[i].Cost1x != breakdown.Models[j].Cost1x {
			return breakdown.Models[i].Cost1x > breakdown.Models[j].Cost1x
		}
		if breakdown.Models[i].TotalTokens != breakdown.Models[j].TotalTokens {
			return breakdown.Models[i].TotalTokens > breakdown.Models[j].TotalTokens
		}
		return breakdown.Models[i].Model < breakdown.Models[j].Model
	})

	return breakdown
}

// applyCodexModelQuotaDeltas updates updates[CodexModelQuotaDeltasExtraKey] when codex_5h_used_percent
// or codex_7d_used_percent increases for a given model within the same reset window.
func applyCodexModelQuotaDeltas(prevExtra map[string]any, updates map[string]any, model string) {
	model = strings.TrimSpace(model)
	if model == "" || len(updates) == 0 {
		return
	}

	next5h := readExtraFloatPtr(updates, "codex_5h_used_percent")
	next7d := readExtraFloatPtr(updates, "codex_7d_used_percent")
	if next5h == nil && next7d == nil {
		return
	}

	existingRoot := cloneCodexDeltaRoot(prevExtra)
	changed := false

	if next5h != nil {
		prevPct := readExtraFloatPtr(prevExtra, "codex_5h_used_percent")
		resetAt := readExtraTimePtr(updates, "codex_5h_reset_at")
		if resetAt == nil {
			resetAt = readExtraTimePtr(prevExtra, "codex_5h_reset_at")
		}
		if updateCodexWindowDelta(existingRoot, "5h", model, prevPct, *next5h, resetAt) {
			changed = true
		}
	}

	if next7d != nil {
		prevPct := readExtraFloatPtr(prevExtra, "codex_7d_used_percent")
		resetAt := readExtraTimePtr(updates, "codex_7d_reset_at")
		if resetAt == nil {
			resetAt = readExtraTimePtr(prevExtra, "codex_7d_reset_at")
		}
		if updateCodexWindowDelta(existingRoot, "7d", model, prevPct, *next7d, resetAt) {
			changed = true
		}
	}

	if changed {
		updates[CodexModelQuotaDeltasExtraKey] = existingRoot
	}
}

func updateCodexWindowDelta(
	root map[string]any,
	windowKey string,
	model string,
	prevPct *float64,
	newPct float64,
	resetAt *time.Time,
) bool {
	winMap, _ := root[windowKey].(map[string]any)
	if winMap == nil {
		winMap = map[string]any{}
	}

	storedReset := parseExtraTimeValue(winMap["reset_at"])
	modelsMap := cloneQuotaDeltaFloatMap(winMap["models"])

	windowReset := false
	if resetAt != nil && storedReset != nil && !sameResetAnchor(*resetAt, *storedReset) {
		modelsMap = map[string]float64{}
		windowReset = true
	} else if prevPct != nil && newPct+1.0 < *prevPct {
		// Percentage dropped meaningfully without reset_at change -> treat as new window.
		modelsMap = map[string]float64{}
		windowReset = true
	}

	delta := 0.0
	if !windowReset && prevPct != nil && newPct > *prevPct {
		delta = roundQuotaMetric(newPct-*prevPct, 2)
	}

	if delta <= 0 && !windowReset {
		return false
	}

	if delta > 0 {
		modelsMap[model] = roundQuotaMetric(modelsMap[model]+delta, 2)
	}

	nextWin := map[string]any{
		"models": floatMapToAnyMap(modelsMap),
	}
	if resetAt != nil && !resetAt.IsZero() {
		nextWin["reset_at"] = resetAt.UTC().Format(time.RFC3339)
	} else if storedReset != nil && !windowReset {
		nextWin["reset_at"] = storedReset.UTC().Format(time.RFC3339)
	}
	root[windowKey] = nextWin
	return true
}

func readMatchingWindowDeltas(extra map[string]any, windowKey string, resetAt *time.Time) map[string]float64 {
	if extra == nil {
		return nil
	}
	root, _ := extra[CodexModelQuotaDeltasExtraKey].(map[string]any)
	if root == nil {
		return nil
	}
	winMap, _ := root[windowKey].(map[string]any)
	if winMap == nil {
		return nil
	}
	storedReset := parseExtraTimeValue(winMap["reset_at"])
	if resetAt != nil && storedReset != nil && !sameResetAnchor(*resetAt, *storedReset) {
		return nil
	}
	return cloneQuotaDeltaFloatMap(winMap["models"])
}

func cloneCodexDeltaRoot(extra map[string]any) map[string]any {
	out := make(map[string]any)
	if extra == nil {
		return out
	}
	root, _ := extra[CodexModelQuotaDeltasExtraKey].(map[string]any)
	if root == nil {
		return out
	}
	for k, v := range root {
		if win, ok := v.(map[string]any); ok {
			clonedWin := make(map[string]any, len(win))
			if resetStr, ok := win["reset_at"].(string); ok && resetStr != "" {
				clonedWin["reset_at"] = resetStr
			}
			clonedWin["models"] = floatMapToAnyMap(cloneQuotaDeltaFloatMap(win["models"]))
			out[k] = clonedWin
		}
	}
	return out
}

func cloneQuotaDeltaFloatMap(raw any) map[string]float64 {
	out := make(map[string]float64)
	if raw == nil {
		return out
	}
	switch m := raw.(type) {
	case map[string]float64:
		for k, v := range m {
			out[k] = v
		}
	case map[string]any:
		for k, v := range m {
			if f, ok := extraValueToFloat64(v); ok {
				out[k] = f
			}
		}
	}
	return out
}

func floatMapToAnyMap(in map[string]float64) map[string]any {
	out := make(map[string]any, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func sameResetAnchor(a, b time.Time) bool {
	diff := a.Sub(b)
	if diff < 0 {
		diff = -diff
	}
	return diff <= codexResetAnchorJitter
}

func readExtraFloatPtr(extra map[string]any, key string) *float64 {
	if extra == nil {
		return nil
	}
	raw, ok := extra[key]
	if !ok || raw == nil {
		return nil
	}
	f, ok := extraValueToFloat64(raw)
	if !ok {
		return nil
	}
	return &f
}

func extraValueToFloat64(raw any) (float64, bool) {
	switch v := raw.(type) {
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return 0, false
		}
		return v, true
	case float32:
		return float64(v), true
	case int:
		return float64(v), true
	case int64:
		return float64(v), true
	case int32:
		return float64(v), true
	default:
		return 0, false
	}
}

func readExtraTimePtr(extra map[string]any, key string) *time.Time {
	if extra == nil {
		return nil
	}
	return parseExtraTimeValue(extra[key])
}

func parseExtraTimeValue(raw any) *time.Time {
	switch v := raw.(type) {
	case string:
		s := strings.TrimSpace(v)
		if s == "" {
			return nil
		}
		if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
			u := t.UTC()
			return &u
		}
		if t, err := time.Parse(time.RFC3339, s); err == nil {
			u := t.UTC()
			return &u
		}
	case time.Time:
		if !v.IsZero() {
			u := v.UTC()
			return &u
		}
	}
	return nil
}

func roundQuotaMetric(val float64, decimals int) float64 {
	if math.IsNaN(val) || math.IsInf(val, 0) {
		return 0
	}
	pow := math.Pow(10, float64(decimals))
	return math.Round(val*pow) / pow
}

func firstNonEmptyModel(models ...string) string {
	for _, m := range models {
		if trimmed := strings.TrimSpace(m); trimmed != "" {
			return trimmed
		}
	}
	return ""
}
