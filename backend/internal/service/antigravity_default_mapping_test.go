package service

import (
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/stretchr/testify/require"
)

// 新建反重力账号时若没有任何映射配置，resolveModelMapping 会回落到
// domain.DefaultAntigravityModelMapping。上游目录里没有裸名模型（只有带后缀
// 的档位变体），所以默认表里一旦出现「裸名 → 裸名」的自映射，裸名请求就会
// 被原样发给上游换回 404 —— 账号 61/66 都踩过这个坑。
//
// 这个测试锁死两条不变量：
//  1. 默认表不得包含"会 404 的裸名自映射"；
//  2. 裸名仍然可调度（即解析后会落到真实的变体）。
func TestAntigravityDefaultMapping_NoBareNameSelfMappingThatWould404(t *testing.T) {
	// 已知在上游目录中只存在带后缀变体的 Gemini 模型族。
	bareGeminiFamilies := []string{
		"gemini-3.8-flash",
		"gemini-4-hydrogen",
		"gemini-4-neon",
		"gemini-4-argon",
		"gemini-4-carbon",
	}

	for _, bare := range bareGeminiFamilies {
		if got, ok := domain.DefaultAntigravityModelMapping[bare]; ok {
			require.NotEqual(t, bare, got,
				"默认表把裸名 %q 自映射到了自身：落库后会被判成用户意图、"+
					"跳过变体推导，上游必然 404", bare)
		}
	}
}

// 反重力账号带一份"最小映射"（用户只勾了少数模型）时，运行时注入会把
// 常用模型的裸名补成可调度条目，其中必须包含 3.8-flash 与四氢。
// 注入的条目不进 credentials，因此 accountRawModelMappingHasKey 为 false，
// 变体推导仍然生效 —— 这是"裸名能按 thinking 档位自动选变体"的前提。
func TestAntigravityRuntimePassthroughs_IncludeGemini38AndHydrogen(t *testing.T) {
	account := &Account{
		ID:       9001,
		Name:     "ag-passthrough",
		Platform: PlatformAntigravity,
		Credentials: map[string]any{
			// 故意只留一条用户配置，触发 ensureAntigravityDefaultPassthroughs。
			"model_mapping": map[string]any{
				"claude-sonnet-4-6": "claude-sonnet-4-6",
			},
		},
	}

	mapping := account.GetModelMapping()
	require.NotEmpty(t, mapping)

	for _, model := range []string{
		"gemini-3.8-flash",
		"gemini-4-hydrogen",
		"gemini-4-hydrogen-low",
		"gemini-4-hydrogen-medium",
		"gemini-4-hydrogen-high",
		"gemini-4-hydrogen-xhigh",
	} {
		require.Contains(t, mapping, model, "运行时注入应补齐 %q 以保证可调度", model)
	}

	// 已退役的 3.7 整代不应再被注入。
	for _, retired := range []string{
		"gemini-3.7-flash",
		"gemini-3.7-flash-high",
		"gemini-3.7-flash-low",
		"gemini-3.7-flash-medium",
		"gemini-3.7-flash-tiered",
	} {
		require.NotContains(t, mapping, retired, "%q 已在上游退役，不应被注入", retired)
	}
}

// 注入的裸名必须仍然走变体推导（而不是被当成显式映射直发上游）。
func TestAntigravityRuntimePassthroughs_BareModelsStillResolveVariants(t *testing.T) {
	account := &Account{
		ID:       9002,
		Name:     "ag-derive",
		Platform: PlatformAntigravity,
		Credentials: map[string]any{
			"model_mapping": map[string]any{
				"claude-sonnet-4-6": "claude-sonnet-4-6",
			},
		},
	}

	cases := []struct {
		model string
		body  string
		want  string
	}{
		{
			model: "gemini-3.8-flash",
			body:  `{"generationConfig":{"thinkingConfig":{"thinkingBudget":1000}}}`,
			want:  "gemini-3.8-flash-low",
		},
		{
			model: "gemini-3.8-flash",
			body:  `{"generationConfig":{"thinkingConfig":{"thinkingBudget":4000}}}`,
			want:  "gemini-3.8-flash-medium",
		},
		{
			model: "gemini-4-hydrogen",
			body:  `{"generationConfig":{"thinkingConfig":{"thinkingBudget":1000}}}`,
			want:  "gemini-4-hydrogen-low",
		},
		{
			model: "gemini-4-hydrogen",
			body:  `{"generationConfig":{"thinkingConfig":{"thinkingBudget":4000}}}`,
			want:  "gemini-4-hydrogen-medium",
		},
	}

	for _, tc := range cases {
		t.Run(tc.model+"_"+tc.want, func(t *testing.T) {
			got, matched := resolveGeminiThinkingVariant(account, tc.model, []byte(tc.body))
			require.True(t, matched, "裸名 %q 应能推导出变体", tc.model)
			require.Equal(t, tc.want, got)
		})
	}
}
