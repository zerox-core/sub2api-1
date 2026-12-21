package service

import (
	"bytes"
	"context"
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

func TestOpenAIGatewayService_ResponsesHeaderSessionIDSeedsPromptCacheKey(t *testing.T) {
	gin.SetMode(gin.TestMode)

	runTurn := func(headerSessionID string, body string) (*http.Request, []byte) {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewReader(nil))
		c.Request.Header.Set("User-Agent", "ZCode/4.1.2 ai-sdk/provider-utils/4.0.27")
		if headerSessionID != "" {
			c.Request.Header.Set("session_id", headerSessionID)
		}

		upstream := &httpUpstreamRecorder{resp: &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"text/event-stream"}, "x-request-id": []string{"rid"}},
			Body:       io.NopCloser(strings.NewReader("data: [DONE]\n\n")),
		}}
		svc := &OpenAIGatewayService{
			cfg:           &config.Config{},
			httpUpstream:  upstream,
			toolCorrector: NewCodexToolCorrector(),
		}
		account := newTestOAuthAccount(4499, nil)
		account.Name = "oauth-zcode-test"
		account.Status = StatusActive
		account.Schedulable = true
		account.Concurrency = 1
		account.Credentials = map[string]any{"access_token": "oauth-token", "chatgpt_account_id": "chatgpt-acc-zcode"}

		_, err := svc.Forward(context.Background(), c, account, []byte(body))
		require.NoError(t, err)
		require.NotNil(t, upstream.lastReq)
		return upstream.lastReq, upstream.lastBody
	}

	rawBody := `{"model":"gpt-6.3-astra","stream":true,"input":[{"type":"message","role":"user","content":"hello"}]}`
	req1, body1 := runTurn("0a15915c-f790-4e22-8b82-5a72eddf768e", rawBody)
	req2, body2 := runTurn("0a15915c-f790-4e22-8b82-5a72eddf768e", rawBody)

	key1 := gjson.GetBytes(body1, "prompt_cache_key").String()
	key2 := gjson.GetBytes(body2, "prompt_cache_key").String()
	require.NotEmpty(t, key1)
	require.NotEqual(t, "0a15915c-f790-4e22-8b82-5a72eddf768e", key1, "must be account-isolated")
	require.Equal(t, key1, key2, "must stay stable across turns for same session_id")

	require.NotEmpty(t, req1.Header.Get("session_id"))
	require.Equal(t, req1.Header.Get("session_id"), req1.Header.Get("conversation_id"))
	require.Equal(t, req1.Header.Get("session_id"), req2.Header.Get("session_id"))

	// Explicit body prompt_cache_key must take precedence over header session_id.
	explicitBody := `{"model":"gpt-6.3-astra","stream":true,"prompt_cache_key":"explicit-body-key","input":[{"type":"message","role":"user","content":"hello"}]}`
	req3, body3 := runTurn("0a15915c-f790-4e22-8b82-5a72eddf768e", explicitBody)
	key3 := gjson.GetBytes(body3, "prompt_cache_key").String()
	require.NotEmpty(t, key3)
	require.NotEqual(t, key1, key3)
	require.NotEqual(t, req1.Header.Get("session_id"), req3.Header.Get("session_id"))
}

func TestShouldAutoInjectPromptCacheKeyForChatCompletions_GPT62And63(t *testing.T) {
	for _, model := range []string{"gpt-6.2", "gpt-6.2-sol", "gpt-6.2-astra", "gpt-6.3", "gpt-6.3-astra"} {
		require.True(t, shouldAutoInjectPromptCacheKeyForChatCompletions(model), model)
	}
	for _, model := range []string{"gpt-6.2-preview", "gpt-6.3-preview", "gpt-6-terra", "gpt-4o"} {
		require.False(t, shouldAutoInjectPromptCacheKeyForChatCompletions(model), model)
	}
	// Shared compat predicate must remain unchanged for Messages bridge/continuation.
	require.False(t, shouldAutoInjectPromptCacheKeyForCompat("gpt-6.2-sol"))
	require.False(t, shouldAutoInjectPromptCacheKeyForCompat("gpt-6.3-astra"))
}

func TestOpenAIGatewayService_APIKeyResponsesHeaderSessionIDSeedsPromptCacheKey(t *testing.T) {
	gin.SetMode(gin.TestMode)

	runTurn := func(headerName, headerSessionID string, stripCacheKey bool, body string) (*http.Request, []byte) {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewReader(nil))
		c.Request.Header.Set("User-Agent", "ZCode/4.2.0 ai-sdk/provider-utils/4.0.27")
		if headerSessionID != "" {
			c.Request.Header.Set(headerName, headerSessionID)
		}

		upstream := &httpUpstreamRecorder{resp: &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"text/event-stream"}, "x-request-id": []string{"rid"}},
			Body:       io.NopCloser(strings.NewReader("data: [DONE]\n\n")),
		}}
		svc := &OpenAIGatewayService{
			cfg:           &config.Config{},
			httpUpstream:  upstream,
			toolCorrector: NewCodexToolCorrector(),
		}
		account := &Account{
			ID:          3,
			Name:        "apikey-zcode-test",
			Platform:    PlatformOpenAI,
			Type:        AccountTypeAPIKey,
			Status:      StatusActive,
			Schedulable: true,
			Concurrency: 10,
			Credentials: map[string]any{"api_key": "sk-test-upstream", "base_url": "https://upstream.example.com/v1"},
			Extra:       map[string]any{"openai_strip_prompt_cache_key": stripCacheKey},
		}

		_, err := svc.Forward(context.Background(), c, account, []byte(body))
		require.NoError(t, err)
		require.NotNil(t, upstream.lastReq)
		return upstream.lastReq, upstream.lastBody
	}

	rawBody := `{"model":"gpt-6.3-astra","stream":true,"input":[{"type":"message","role":"user","content":"hello"}]}`
	req1, body1 := runTurn("session_id", "bba7bf1e-8c81-43e0-a255-b915d2808212", false, rawBody)
	req2, body2 := runTurn("x-session-id", "bba7bf1e-8c81-43e0-a255-b915d2808212", false, rawBody)

	key1 := gjson.GetBytes(body1, "prompt_cache_key").String()
	key2 := gjson.GetBytes(body2, "prompt_cache_key").String()
	require.NotEmpty(t, key1)
	require.Equal(t, key1, key2, "session_id and x-session-id should derive identical stable prompt_cache_key")
	require.Equal(t, key1, req1.Header.Get("session_id"))
	require.Equal(t, key1, req1.Header.Get("conversation_id"))
	require.Equal(t, key2, req2.Header.Get("session_id"))

	// When openai_strip_prompt_cache_key=true, do not inject prompt_cache_key.
	_, bodyStripped := runTurn("session_id", "bba7bf1e-8c81-43e0-a255-b915d2808212", true, rawBody)
	require.False(t, gjson.GetBytes(bodyStripped, "prompt_cache_key").Exists())
}

