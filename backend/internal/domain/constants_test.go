package domain

import "testing"

func TestDefaultAntigravityModelMapping_ImageCompatibilityAliases(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		"gemini-2.5-flash-image":         "gemini-2.5-flash-image",
		"gemini-2.5-flash-image-preview": "gemini-2.5-flash-image",
		"gemini-3.1-flash-image":         "gemini-3.1-flash-image",
		"gemini-3.1-flash-image-preview": "gemini-3.1-flash-image",
		"gemini-3-pro-image":             "gemini-3.1-flash-image",
		"gemini-3-pro-image-preview":     "gemini-3.1-flash-image",
	}

	for from, want := range cases {
		got, ok := DefaultAntigravityModelMapping[from]
		if !ok {
			t.Fatalf("expected mapping for %q to exist", from)
		}
		if got != want {
			t.Fatalf("unexpected mapping for %q: got %q want %q", from, got, want)
		}
	}
}

func TestDefaultAntigravityModelMapping_ContainsNewClaudeModels(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		"claude-fable-5-1":         "claude-fable-5-1",
		"claude-fable-5":           "claude-fable-5",
		"claude-opus-4-8":          "claude-opus-4-8",
		"claude-opus-5-5":          "claude-opus-5-5-medium",
		"claude-opus-5-5-medium":   "claude-opus-5-5-medium",
		"claude-sonnet-5-5":        "claude-sonnet-5-5-medium",
		"claude-sonnet-5-5-medium": "claude-sonnet-5-5-medium",
	}
	for from, want := range cases {
		got, ok := DefaultAntigravityModelMapping[from]
		if !ok {
			t.Fatalf("expected mapping for %q to exist", from)
		}
		if got != want {
			t.Fatalf("unexpected mapping for %q: got %q want %q", from, got, want)
		}
	}
}

func TestDefaultAntigravityModelMapping_PreservesExplicitSonnet45AndMigratesLegacyAliases(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		"claude-sonnet-4-5":          "claude-sonnet-4-5",
		"claude-sonnet-4-5-thinking": "claude-sonnet-4-6",
		"claude-sonnet-4-5-20250929": "claude-sonnet-4-6",
	}
	for model, want := range cases {
		if got := DefaultAntigravityModelMapping[model]; got != want {
			t.Fatalf("expected model %q to map to %q, got %q", model, want, got)
		}
	}
}

func TestDefaultAntigravityModelMapping_Gemini31ProAliases(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		AntigravityGemini31ProAgentModel: AntigravityGemini31ProAgentModel,
		"gemini-3.1-pro":                 AntigravityGemini31ProAgentModel,
		"gemini-3.1-pro-high":            AntigravityGemini31ProAgentModel,
		"gemini-3.1-pro-preview":         AntigravityGemini31ProAgentModel,
		"gemini-3.1-pro-low":             "gemini-3.1-pro-low",
	}

	for from, want := range cases {
		got, ok := DefaultAntigravityModelMapping[from]
		if !ok {
			t.Fatalf("expected mapping for %q to exist", from)
		}
		if got != want {
			t.Fatalf("unexpected mapping for %q: got %q want %q", from, got, want)
		}
	}
}

// Gemini 3.7 Flash 整代已在上游退役（2026-11-26 实测：裸名与全部档位变体
// 在 Pro 号上一致 404）。默认表若继续保留，新账号会把死模型落进 credentials
// 白名单，客户端选中即 404。这里锁死"不得重新加回"。
func TestDefaultAntigravityModelMapping_DroppedRetiredGemini37(t *testing.T) {
	t.Parallel()

	for _, model := range []string{
		"gemini-3.7-flash",
		"gemini-3.7-flash-high",
		"gemini-3.7-flash-low",
		"gemini-3.7-flash-medium",
		"gemini-3.7-flash-tiered",
	} {
		if _, ok := DefaultAntigravityModelMapping[model]; ok {
			t.Fatalf("%q 已在上游退役，不应重新出现在默认映射表中", model)
		}
	}
}

// 默认表只登记 3.8-flash 的带后缀变体，裸名交给运行时注入 + 变体推导。
// 裸名一旦以"自映射"形式进入默认表，就会被前端整张写进 credentials，
// 进而被当成用户意图、跳过变体推导，直接发上游换回 404。
func TestDefaultAntigravityModelMapping_Gemini38FlashVariantOnly(t *testing.T) {
	t.Parallel()

	if _, ok := DefaultAntigravityModelMapping["gemini-3.8-flash"]; ok {
		t.Fatal("默认表不应包含 gemini-3.8-flash 裸名自映射：它会落库并抑制变体推导")
	}
	for _, model := range []string{
		"gemini-3.8-flash-high",
		"gemini-3.8-flash-low",
		"gemini-3.8-flash-medium",
		"gemini-3.8-flash-tiered",
	} {
		got, ok := DefaultAntigravityModelMapping[model]
		if !ok {
			t.Fatalf("expected mapping for %q to exist", model)
		}
		if got != model {
			t.Fatalf("unexpected mapping for %q: got %q want %q", model, got, model)
		}
	}
}

// Gemini 4 Hydrogen 只登记带后缀变体，裸名同样交给运行时注入与推导，
// 以便客户端仍能按 thinking 档位选择 -low/-medium/-high。
func TestDefaultAntigravityModelMapping_Gemini4HydrogenVariants(t *testing.T) {
	t.Parallel()

	if _, ok := DefaultAntigravityModelMapping["gemini-4-hydrogen"]; ok {
		t.Fatal("默认表不应包含 gemini-4-hydrogen 裸名自映射：它会抑制档位推导")
	}
	for _, model := range []string{
		"gemini-4-hydrogen-low",
		"gemini-4-hydrogen-medium",
		"gemini-4-hydrogen-high",
		"gemini-4-hydrogen-xhigh",
	} {
		got, ok := DefaultAntigravityModelMapping[model]
		if !ok {
			t.Fatalf("expected mapping for %q to exist", model)
		}
		if got != model {
			t.Fatalf("unexpected mapping for %q: got %q want %q", model, got, model)
		}
	}
}

func TestDefaultBedrockModelMapping_ContainsNewClaudeModels(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		"claude-fable-5-1":  "anthropic.claude-fable-5-1",
		"claude-fable-5":    "anthropic.claude-fable-5",
		"claude-opus-4-8":   "us.anthropic.claude-opus-4-8-v1",
		"claude-sonnet-5-5": "global.anthropic.claude-sonnet-5-5",
	}
	for from, want := range cases {
		got, ok := DefaultBedrockModelMapping[from]
		if !ok {
			t.Fatalf("expected Bedrock mapping for %q to exist", from)
		}
		if got != want {
			t.Fatalf("unexpected Bedrock mapping for %q: got %q want %q", from, got, want)
		}
	}
}
