package service

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

const gpt61TestImage = "data:image/png;base64,aGVsbG8="

func gpt61CompatibilityTestService(upstream *httpUpstreamRecorder) *OpenAIGatewayService {
	return &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream}
}

func gpt61CompatibilityTestContext(path string, body []byte) *gin.Context {
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, path, strings.NewReader(string(body)))
	c.Request.Header.Set("Content-Type", "application/json")
	SetOpenAIClientTransport(c, OpenAIClientTransportHTTP)
	return c
}

func gpt61ChatTestResponse() *http.Response {
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"id":"chat_gpt61","object":"chat.completion","model":"gpt-6.1-sol","choices":[{"index":0,"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`))}
}

func requireGPT61RecordedImage(t *testing.T, body []byte, chat bool) {
	t.Helper()
	itemsPath, imageType, urlPath := "input", "input_image", "image_url"
	if chat {
		itemsPath, imageType, urlPath = "messages", "image_url", "image_url.url"
	}
	for _, item := range gjson.GetBytes(body, itemsPath).Array() {
		for _, content := range item.Get("content").Array() {
			if content.Get("type").String() == imageType {
				require.Equal(t, gpt61TestImage, content.Get(urlPath).String())
				return
			}
		}
	}
	t.Fatalf("image missing from recorded upstream body: %s", body)
}

func TestGPT61ResponsesReasoningCompatibilityRecordedUpstream(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, model := range []string{"gpt-6.1-sol", "gpt-6.1-terra"} {
		for _, route := range []string{"apikey", "oauth", "apikey_passthrough", "oauth_passthrough", "chat"} {
			cases := []struct{ name, fields, want string }{
				{"none", `,"reasoning":{"effort":"none"}`, "low"},
				{"minimal", `,"reasoning":{"effort":"minimal"}`, "low"},
				{"alias_none", `,"reasoning_effort":"none"`, "low"},
				{"disabled_high", `,"thinking":{"type":"disabled"},"reasoning":{"effort":"high"}`, "low"},
				{"disabled_max", `,"thinking":{"type":"disabled"},"reasoning":{"effort":"max"}`, "low"},
				{"absent", "", ""},
			}
			for _, effort := range []string{"low", "medium", "high", "xhigh", "max"} {
				cases = append(cases, struct{ name, fields, want string }{effort, `,"reasoning":{"effort":"` + effort + `"}`, effort})
			}
			if model == "gpt-6.1-terra" {
				cases = append(cases, struct{ name, fields, want string }{"ultra", `,"reasoning":{"effort":"ultra"}`, "ultra"})
			}
			for _, tc := range cases {
				t.Run(model+"/"+route+"/"+tc.name, func(t *testing.T) {
					requested := "public"
					account := rawGPT56ResponsesAPIKeyAccount(requested, model)
					if strings.HasPrefix(route, "oauth") {
						account = rawGPT56ResponsesOAuthAccount(requested, model)
					}
					if strings.HasSuffix(route, "passthrough") {
						// Ordinary account mapping is intentionally ignored by passthrough.
						requested = model
						account.Extra = map[string]any{"openai_passthrough": true}
						account.Credentials["model_mapping"] = map[string]any{model: "gpt-5.4"}
					}
					if route == "chat" {
						account.Extra = map[string]any{"openai_responses_supported": false}
					}
					tools := `,"tools":[{"type":"function","name":"lookup","parameters":{"type":"object","properties":{"city":{"type":"string"}},"required":["city"]}}]`
					if route == "chat" {
						tools = ""
					}
					input := `[{"role":"user","content":[{"type":"input_text","text":"identify this"},{"type":"input_image","image_url":"` + gpt61TestImage + `","detail":"high"}]}]`
					body := []byte(`{"model":"` + requested + `","instructions":"test","stream":false,"input":` + input + tools + tc.fields + `}`)
					upstream := &httpUpstreamRecorder{resp: openAICompatSSECompletedResponse("resp_gpt61", model)}
					if route == "chat" {
						upstream.resp = gpt61ChatTestResponse()
					}
					result, err := gpt61CompatibilityTestService(upstream).Forward(context.Background(), gpt61CompatibilityTestContext("/v1/responses", body), account, body)
					require.NoError(t, err)
					require.NotNil(t, result)
					require.Equal(t, model, gjson.GetBytes(upstream.lastBody, "model").String())
					effortPath := "reasoning.effort"
					if route == "chat" {
						effortPath = "reasoning_effort"
						require.Equal(t, "/v1/chat/completions", upstream.lastReq.URL.Path)
						requireGPT61RecordedImage(t, upstream.lastBody, true)
					} else {
						require.JSONEq(t, input, gjson.GetBytes(upstream.lastBody, "input").Raw)
						require.Equal(t, "lookup", gjson.GetBytes(upstream.lastBody, "tools.0.name").String())
						require.Equal(t, "city", gjson.GetBytes(upstream.lastBody, "tools.0.parameters.required.0").String())
					}
					require.Equal(t, tc.want, gjson.GetBytes(upstream.lastBody, effortPath).String(), string(upstream.lastBody))
					if tc.want == "low" {
						require.NotNil(t, result.ReasoningEffort)
						require.Equal(t, tc.want, *result.ReasoningEffort)
					}
				})
			}
		}
	}
}

func TestGPT61MessagesReasoningCompatibilityRecordedUpstream(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, model := range []string{"gpt-6.1-sol", "gpt-6.1-terra"} {
		for _, route := range []string{"apikey", "oauth", "chat"} {
			cases := []struct{ name, fields, want string }{
				{"none", `,"output_config":{"effort":"none"}`, "low"},
				{"minimal", `,"output_config":{"effort":"minimal"}`, "low"},
				{"disabled", `,"thinking":{"type":"disabled"}`, "low"},
				{"disabled_high", `,"thinking":{"type":"disabled"},"output_config":{"effort":"high"}`, "low"},
				{"disabled_max", `,"thinking":{"type":"disabled"},"output_config":{"effort":"max"}`, "low"},
				{"absent", "", "medium"},
			}
			for _, effort := range []string{"low", "medium", "high", "xhigh", "max"} {
				cases = append(cases, struct{ name, fields, want string }{effort, `,"output_config":{"effort":"` + effort + `"}`, effort})
			}
			if model == "gpt-6.1-terra" {
				cases = append(cases, struct{ name, fields, want string }{"ultra", `,"output_config":{"effort":"ultra"}`, "ultra"})
			}
			for _, tc := range cases {
				t.Run(model+"/"+route+"/"+tc.name, func(t *testing.T) {
					account := rawGPT56ResponsesAPIKeyAccount("public", model)
					if route == "oauth" {
						account = rawGPT56ResponsesOAuthAccount("public", model)
					}
					if route == "chat" {
						account.Extra = map[string]any{"openai_responses_supported": false}
					}
					tools := `,"tools":[{"name":"lookup","input_schema":{"type":"object","properties":{"city":{"type":"string"}},"required":["city"]}}]`
					if route == "chat" {
						tools = ""
					}
					body := []byte(`{"model":"public","max_tokens":32,"stream":false,"messages":[{"role":"user","content":[{"type":"text","text":"identify"},{"type":"image","source":{"type":"base64","media_type":"image/png","data":"aGVsbG8="}}]}]` + tools + tc.fields + `}`)
					upstream := &httpUpstreamRecorder{resp: openAICompatSSECompletedResponse("resp_gpt61_msg", model)}
					if route == "chat" {
						upstream.resp = gpt61ChatTestResponse()
					}
					result, err := gpt61CompatibilityTestService(upstream).ForwardAsAnthropic(context.Background(), gpt61CompatibilityTestContext("/v1/messages", body), account, body, "", "gpt-5.4")
					require.NoError(t, err)
					require.NotNil(t, result)
					require.Equal(t, model, result.BillingModel)
					require.Equal(t, model, gjson.GetBytes(upstream.lastBody, "model").String())
					effortPath := "reasoning.effort"
					if route == "chat" {
						effortPath = "reasoning_effort"
						require.Equal(t, "/v1/chat/completions", upstream.lastReq.URL.Path)
						requireGPT61RecordedImage(t, upstream.lastBody, true)
					} else {
						requireGPT61RecordedImage(t, upstream.lastBody, false)
						require.Equal(t, "lookup", gjson.GetBytes(upstream.lastBody, "tools.0.name").String())
						require.Equal(t, "city", gjson.GetBytes(upstream.lastBody, "tools.0.parameters.required.0").String())
					}
					require.Equal(t, tc.want, gjson.GetBytes(upstream.lastBody, effortPath).String(), string(upstream.lastBody))
					if tc.want == "low" {
						require.NotNil(t, result.ReasoningEffort)
						require.Equal(t, tc.want, *result.ReasoningEffort)
					}
				})
			}
		}
	}
}

func TestGPT61CompatibilityUsesActualMappingAndCompactOverride(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, messages := range []bool{false, true} {
		for _, model := range []string{"gpt-6.1-sol", "gpt-6.1-terra"} {
			t.Run(fmt.Sprintf("mapped_away/%v/%s", messages, model), func(t *testing.T) {
				account := rawGPT56ResponsesOAuthAccount(model, "gpt-5.6-sol")
				body := []byte(`{"model":"` + model + `","instructions":"test","input":"hi","reasoning":{"effort":"none"}}`)
				path := "/v1/responses"
				if messages {
					path = "/v1/messages"
					body = []byte(`{"model":"` + model + `","max_tokens":32,"messages":[{"role":"user","content":"hi"}],"thinking":{"type":"disabled"},"output_config":{"effort":"max"}}`)
				}
				upstream := &httpUpstreamRecorder{resp: openAICompatSSECompletedResponse("resp_away", "gpt-5.6-sol")}
				svc := gpt61CompatibilityTestService(upstream)
				c := gpt61CompatibilityTestContext(path, body)
				var err error
				if messages {
					_, err = svc.ForwardAsAnthropic(context.Background(), c, account, body, "", "")
				} else {
					_, err = svc.Forward(context.Background(), c, account, body)
				}
				require.NoError(t, err)
				require.Equal(t, "gpt-5.6-sol", gjson.GetBytes(upstream.lastBody, "model").String())
				require.Equal(t, "none", gjson.GetBytes(upstream.lastBody, "reasoning.effort").String())
			})
		}
	}
	for _, passthrough := range []bool{false, true} {
		t.Run(fmt.Sprintf("compact/%v", passthrough), func(t *testing.T) {
			body := []byte(`{"model":"public","instructions":"test","input":[],"reasoning":{"effort":"none"}}`)
			account := rawGPT56ResponsesAPIKeyAccount("public", "gpt-5.4")
			account.Extra["openai_passthrough"] = passthrough
			account.Credentials["compact_model_mapping"] = map[string]any{"public": "gpt-6.1-terra"}
			upstream := &httpUpstreamRecorder{resp: &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"id":"compact_gpt61","model":"gpt-6.1-terra","output":[],"usage":{"input_tokens":1,"output_tokens":1}}`))}}
			svc := gpt61CompatibilityTestService(upstream)
			svc.cfg.Gateway.OpenAICompactModel = "gpt-5.4"
			_, err := svc.Forward(context.Background(), gpt61CompatibilityTestContext("/v1/responses/compact", body), account, body)
			require.NoError(t, err)
			require.Equal(t, "gpt-6.1-terra", gjson.GetBytes(upstream.lastBody, "model").String())
			require.Equal(t, "low", gjson.GetBytes(upstream.lastBody, "reasoning.effort").String())
		})
	}
}

func TestNormalizeGPT61CompatReasoningPreservesUnrelatedBody(t *testing.T) {
	body := []byte(`{ "model":"gpt-6.1-sol", "input":[{"type":"input_image","image_url":"data:image/png;base64,aGVsbG8="}], "thinking":{"type":"disabled"}, "output_config":{"effort":"max"} }`)
	for _, model := range []string{"gpt-6-sol", "gpt-5.6-sol", "gpt-6.1-sol-preview", "gpt-6.1-terra-preview", "claude-opus-4-7"} {
		out, err := normalizeGPT61CompatReasoning(body, model, "output_config.effort")
		require.NoError(t, err)
		require.Equal(t, body, out)
	}
	for _, model := range []string{"gpt-6.1-sol", "gpt-6.1-terra"} {
		for _, suffix := range []string{"none", "minimal"} {
			for _, requested := range []string{"openai/" + model + "-" + suffix, "openai/" + strings.ReplaceAll(model+"-"+suffix, "-", "_")} {
				body := []byte(`{"model":"` + requested + `","messages":[{"role":"user","content":"hi"}]}`)
				out, err := normalizeGPT61MessagesReasoning(body, rawGPT56ResponsesOAuthAccount(model, model), "")
				require.NoError(t, err)
				require.Equal(t, "low", gjson.GetBytes(out, "output_config.effort").String())
				require.Equal(t, requested, gjson.GetBytes(out, "model").String())
			}
		}
	}
}

func TestGPT61EffortSuffixRecordedUpstream(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, model := range []string{"gpt-6.1-sol", "gpt-6.1-terra"} {
		for _, suffix := range []string{"none", "minimal"} {
			for _, messages := range []bool{false, true} {
				for _, chat := range []bool{false, true} {
					t.Run(fmt.Sprintf("%s/%s/messages=%v/chat=%v", model, suffix, messages, chat), func(t *testing.T) {
						requested := "openai/" + model + "-" + suffix
						account := rawGPT56ResponsesAPIKeyAccount(model, model)
						account.Credentials["model_mapping"] = map[string]any{requested: model, model: model}
						if chat {
							account.Extra = map[string]any{"openai_responses_supported": false}
						}
						path := "/v1/responses"
						body := []byte(`{"model":"` + requested + `","instructions":"test","input":"hi"}`)
						if messages {
							path = "/v1/messages"
							body = []byte(`{"model":"` + requested + `","max_tokens":32,"messages":[{"role":"user","content":"hi"}]}`)
						}
						upstream := &httpUpstreamRecorder{resp: openAICompatSSECompletedResponse("resp_suffix", model)}
						if chat {
							upstream.resp = gpt61ChatTestResponse()
						}
						svc := gpt61CompatibilityTestService(upstream)
						c := gpt61CompatibilityTestContext(path, body)
						var result *OpenAIForwardResult
						var err error
						if messages {
							result, err = svc.ForwardAsAnthropic(context.Background(), c, account, body, "", "")
						} else {
							result, err = svc.Forward(context.Background(), c, account, body)
						}
						require.NoError(t, err)
						require.Equal(t, requested, result.Model)
						require.Equal(t, model, gjson.GetBytes(upstream.lastBody, "model").String())
						effortPath := "reasoning.effort"
						if chat {
							effortPath = "reasoning_effort"
						}
						require.Equal(t, "low", gjson.GetBytes(upstream.lastBody, effortPath).String())
					})
				}
			}
		}
	}
}

func TestGPT61MessagesNativeAnthropicPreservesProviderSemantics(t *testing.T) {
	gin.SetMode(gin.TestMode)
	body := []byte(`{"model":"public","max_tokens":32,"messages":[{"role":"user","content":[{"type":"image","source":{"type":"base64","media_type":"image/png","data":"aGVsbG8="}}]}],"thinking":{"type":"disabled"},"output_config":{"effort":"max"}}`)
	account := rawGPT56ResponsesAPIKeyAccount("public", "gpt-6.1-sol")
	account.Platform = PlatformKimi
	account.Credentials["base_url"] = "https://api.example.com"
	account.Credentials["api_protocol"] = APIProtocolAnthropic
	account.Credentials["api_base_urls"] = map[string]any{APIProtocolAnthropic: "https://api.example.com"}
	upstream := &httpUpstreamRecorder{resp: &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"id":"msg_native","type":"message","role":"assistant","model":"gpt-6.1-sol","content":[{"type":"text","text":"ok"}],"stop_reason":"end_turn","usage":{"input_tokens":1,"output_tokens":1}}`))}}
	_, err := gpt61CompatibilityTestService(upstream).ForwardAsAnthropic(context.Background(), gpt61CompatibilityTestContext("/v1/messages", body), account, body, "", "")
	require.NoError(t, err)
	require.Equal(t, "/v1/messages", upstream.lastReq.URL.Path)
	require.Equal(t, "disabled", gjson.GetBytes(upstream.lastBody, "thinking.type").String())
	require.Equal(t, "max", gjson.GetBytes(upstream.lastBody, "output_config.effort").String())
	require.Equal(t, "aGVsbG8=", gjson.GetBytes(upstream.lastBody, "messages.0.content.0.source.data").String())
}

func TestGPT61ResponsesChatFallbackIgnoresCompactMapping(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, platform := range []string{PlatformOpenAI, PlatformCommandCode} {
		t.Run(platform, func(t *testing.T) {
			body := []byte(`{"model":"public","input":"hi","reasoning":{"effort":"none"}}`)
			account := rawGPT56ResponsesAPIKeyAccount("public", "gpt-5.4")
			account.Platform = platform
			account.Credentials["api_protocol"] = APIProtocolChatCompletions
			account.Extra = map[string]any{"openai_responses_supported": false}
			account.Credentials["compact_model_mapping"] = map[string]any{"public": "gpt-6.1-sol"}
			upstream := &httpUpstreamRecorder{resp: gpt61ChatTestResponse()}
			svc := gpt61CompatibilityTestService(upstream)
			svc.cfg.Gateway.OpenAICompactModel = "gpt-6.1-terra"
			_, err := svc.Forward(context.Background(), gpt61CompatibilityTestContext("/v1/responses/compact", body), account, body)
			require.NoError(t, err)
			require.Equal(t, "/v1/chat/completions", upstream.lastReq.URL.Path)
			require.Equal(t, "gpt-5.4", gjson.GetBytes(upstream.lastBody, "model").String())
			// The existing unofficial API-key none filter still removes this placeholder.
			require.False(t, gjson.GetBytes(upstream.lastBody, "reasoning_effort").Exists())
		})
	}
}

func TestGPT61ResponsesGlobalCompactFallbackNormalizesActualModel(t *testing.T) {
	gin.SetMode(gin.TestMode)
	body := []byte(`{"model":"public","instructions":"test","input":[],"reasoning":{"effort":"minimal"}}`)
	account := rawGPT56ResponsesAPIKeyAccount("public", "gpt-5.4")
	upstream := &httpUpstreamRecorder{resp: &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"id":"compact_global","model":"gpt-6.1-sol","output":[],"usage":{"input_tokens":1,"output_tokens":1}}`))}}
	svc := gpt61CompatibilityTestService(upstream)
	svc.cfg.Gateway.OpenAICompactModel = "gpt-6.1-sol"
	_, err := svc.Forward(context.Background(), gpt61CompatibilityTestContext("/v1/responses/compact", body), account, body)
	require.NoError(t, err)
	require.Equal(t, "gpt-6.1-sol", gjson.GetBytes(upstream.lastBody, "model").String())
	require.Equal(t, "low", gjson.GetBytes(upstream.lastBody, "reasoning.effort").String())
}

func TestGPT61CountTokensReasoningCompatibilityRecordedUpstream(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, model := range []string{"gpt-6.1-sol", "gpt-6.1-terra"} {
		for _, oauth := range []bool{false, true} {
			cases := []struct{ name, requested, normalized, mapped, fields string }{
				{"none", "public", "public", model, `,"output_config":{"effort":"none"}`},
				{"minimal", "public", "public", model, `,"output_config":{"effort":"minimal"}`},
				{"disabled_max", "public", "public", model, `,"thinking":{"type":"disabled"},"output_config":{"effort":"max"}`},
				{"disabled_high", "public", "public", model, `,"thinking":{"type":"disabled"},"output_config":{"effort":"high"}`},
				{"suffix_none", "openai/" + model + "-none", model, model, ""},
				{"suffix_minimal", "openai/" + model + "-minimal", model, model, ""},
				{"suffix_mapped_away", "openai/" + model + "-none", model, "gpt-5.4", ""},
				{"absent", "public", "public", model, ""},
			}
			for _, tc := range cases {
				t.Run(fmt.Sprintf("%s/oauth=%v/%s", model, oauth, tc.name), func(t *testing.T) {
					account := rawGPT56ResponsesAPIKeyAccount(tc.normalized, tc.mapped)
					if oauth {
						account = rawGPT56ResponsesOAuthAccount(tc.normalized, tc.mapped)
					}
					body := []byte(`{"model":"` + tc.requested + `","messages":[{"role":"user","content":[{"type":"text","text":"count"},{"type":"image","source":{"type":"base64","media_type":"image/png","data":"aGVsbG8="}}]}],"tools":[{"name":"lookup","input_schema":{"type":"object","properties":{"city":{"type":"string"}}}}]` + tc.fields + `}`)
					prepared, err := prepareOpenAIInputTokensCountRequest(body, account, "gpt-4.1")
					require.NoError(t, err)
					require.Equal(t, tc.requested, prepared.OriginalModel)
					require.Equal(t, tc.normalized, prepared.NormalizedModel)
					require.Equal(t, tc.mapped, prepared.BillingModel)
					require.Equal(t, tc.mapped, prepared.UpstreamModel)
					upstream := &httpUpstreamRecorder{resp: &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"object":"response.input_tokens","input_tokens":17}`))}}
					c := gpt61CompatibilityTestContext("/v1/messages/count_tokens", body)
					err = gpt61CompatibilityTestService(upstream).ForwardCountTokensAsAnthropic(context.Background(), c, account, body, "gpt-4.1")
					require.NoError(t, err)
					require.Equal(t, http.StatusOK, c.Writer.Status())
					require.Equal(t, "/v1/responses/input_tokens", upstream.lastReq.URL.Path)
					require.Equal(t, tc.mapped, gjson.GetBytes(upstream.lastBody, "model").String())
					for _, field := range []string{"reasoning", "reasoning_effort", "thinking", "output_config"} {
						require.False(t, gjson.GetBytes(upstream.lastBody, field).Exists(), field)
					}
					requireGPT61RecordedImage(t, upstream.lastBody, false)
					require.Equal(t, "lookup", gjson.GetBytes(upstream.lastBody, "tools.0.name").String())
				})
			}
		}
	}
}
