package service

import (
	"fmt"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/apicompat"
	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

// normalizeGPT61CompatReasoning preserves the requested model for mapping and
// billing while translating explicit reasoning-off preferences to GPT-6.1's
// lowest supported effort. Run before filters or typed conversions lose them.
// Native Anthropic forwarding intentionally retains provider-native semantics.
func normalizeGPT61CompatReasoning(body []byte, upstreamModel, effortPath string) ([]byte, error) {
	if !openai.IsGPT61ModelSpelling(upstreamModel) {
		return body, nil
	}
	disabled := strings.EqualFold(strings.TrimSpace(gjson.GetBytes(body, "thinking.type").String()), "disabled")
	out := body
	changed := disabled
	hasExplicitEffort := false
	for _, path := range []string{"reasoning.effort", "reasoning_effort", "output_config.effort"} {
		value := gjson.GetBytes(body, path)
		hasExplicitEffort = hasExplicitEffort || strings.TrimSpace(value.String()) != ""
		unsupported := strings.EqualFold(strings.TrimSpace(value.String()), "none") || strings.EqualFold(strings.TrimSpace(value.String()), "minimal")
		if !unsupported && (!disabled || !value.Exists()) {
			continue
		}
		var err error
		out, err = sjson.SetBytes(out, path, "low")
		if err != nil {
			return nil, fmt.Errorf("normalize GPT-6.1 %s: %w", path, err)
		}
		changed = true
	}
	if !hasExplicitEffort {
		requested := strings.ToLower(strings.TrimSpace(gjson.GetBytes(body, "model").String()))
		if canonical := openai.CanonicalizeOpenAIModelAliasSpelling(requested); canonical != "" {
			requested = canonical
		}
		changed = changed || strings.HasSuffix(requested, "-none") || strings.HasSuffix(requested, "-minimal")
	}
	if !changed {
		return body, nil
	}
	if disabled {
		var err error
		out, err = sjson.DeleteBytes(out, "thinking")
		if err != nil {
			return nil, fmt.Errorf("normalize GPT-6.1 disabled thinking: %w", err)
		}
	}
	if disabled || strings.TrimSpace(gjson.GetBytes(out, effortPath).String()) == "" {
		var err error
		out, err = sjson.SetBytes(out, effortPath, "low")
		if err != nil {
			return nil, fmt.Errorf("set GPT-6.1 compatibility effort: %w", err)
		}
	}
	return out, nil
}

func normalizeGPT61MessagesReasoning(body []byte, account *Account, defaultMappedModel string) ([]byte, error) {
	request := apicompat.AnthropicRequest{Model: gjson.GetBytes(body, "model").String()}
	applyOpenAICompatModelNormalization(&request)
	billingModel := resolveOpenAIForwardModel(account, request.Model, defaultMappedModel)
	upstreamModel := normalizeOpenAIModelForUpstream(account, billingModel)
	return normalizeGPT61CompatReasoning(body, upstreamModel, "output_config.effort")
}
