package handler

import (
	"context"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
	"github.com/tidwall/gjson"
)

// inflightReservationEstimator 估算单请求在途预留金额（USD）；false 表示无法定价。
type inflightReservationEstimator interface {
	EstimateInflightReservation(ctx context.Context, apiKey *service.APIKey, req service.InflightEstimateRequest) (float64, bool)
}

// requestMaxOutputTokens 从请求体中提取输出 token 上限（兼容 Anthropic / OpenAI Chat / Responses / Gemini）。
func requestMaxOutputTokens(body []byte) int {
	for _, path := range []string{"max_tokens", "max_completion_tokens", "max_output_tokens", "generationConfig.maxOutputTokens", "generation_config.max_output_tokens"} {
		if v := gjson.GetBytes(body, path); v.Exists() && v.Type == gjson.Number && v.Int() > 0 {
			return int(v.Int())
		}
	}
	return 0
}

// tokenInflightEstimate 文本类请求的估算输入。
func tokenInflightEstimate(model string, body []byte) service.InflightEstimateRequest {
	return service.InflightEstimateRequest{
		Model:     model,
		BodyBytes: len(body),
		MaxTokens: requestMaxOutputTokens(body),
		Kind:      service.InflightEstimateToken,
	}
}

func inflightNoop() {}

type rewardModelResolver interface {
	ResolveChannelMappingAndRestrict(context.Context, *int64, string) (service.ChannelMappingResult, bool)
	RewardBillingModel(context.Context, *service.APIKey, *service.Account, service.ChannelUsageFields, string, string) string
}

type rewardRoute struct {
	mapping             service.ChannelMappingResult
	requested, dispatch string
}

// HTTP admission is split because the account-level mapping is unavailable
// until scheduling completes. Each failover replaces the preceding attempt.
type rewardAttempt struct {
	billing   *service.BillingCacheService
	estimator inflightReservationEstimator
	key       *service.APIKey
	sub       *service.UserSubscription
	req       service.InflightEstimateRequest
	route     rewardRoute
	done      func()
}

const rewardAttemptKey = "gateway.model_token_card_attempt"

func reserveRewardAttempt(c *gin.Context, account *service.Account, key *service.APIKey, sub *service.UserSubscription) error {
	value, ok := c.Get(rewardAttemptKey)
	if !ok {
		return nil
	}
	a, ok := value.(*rewardAttempt)
	if !ok {
		return nil
	}
	a.done()
	a.done = inflightNoop
	if key == nil {
		key, sub = a.key, a.sub
	}
	ctx := c.Request.Context()
	resolver, ok := a.estimator.(rewardModelResolver)
	if !ok {
		return nil
	}
	forward := a.req.Model
	if a.route.mapping.Mapped {
		forward = a.route.mapping.MappedModel
	}
	fields := clientRequestedUsageFields(c, a.route.mapping, a.route.requested, "")
	model := resolver.RewardBillingModel(ctx, key, account, fields, forward, a.route.dispatch)
	platform := service.QuotaPlatform(ctx, key)
	if platform == "" {
		platform = account.Platform
	}
	estReq := a.req
	if model != "" {
		estReq.Model = model
	}
	if a.estimator != nil {
		if estCost, priced := a.estimator.EstimateInflightReservation(ctx, key, estReq); priced && estCost >= 0 {
			estReq.CoveredCost = decimal.NewFromFloat(estCost).Round(service.UsageBillingMonetaryScale)
			estReq.CoveredCostKnown = true
		}
	}
	hold, covered, err := service.ReserveModelTokenCard(ctx, key, model, platform, estReq)
	if err != nil {
		return err
	}
	// Mask any prior attempt even when no card matches this account.
	ctx = hold.WithContext(ctx)
	release := inflightNoop
	if !covered {
		ctx, release, err = reserveInflightBalanceCtx(ctx, a.billing, a.estimator, key, sub, a.req)
		if err != nil {
			hold.HandlerDone()
			return err
		}
	}
	c.Request = c.Request.WithContext(ctx)
	a.done = func() { release(); hold.HandlerDone() }
	return nil
}

func hasPartialRewardUsage(c *gin.Context, result *service.ForwardResult) bool {
	if result == nil || service.ModelTokenCardHoldFromContext(c.Request.Context()) == nil {
		return false
	}
	u := result.Usage
	return u.InputTokens > 0 || u.OutputTokens > 0 || u.CacheReadInputTokens > 0 || u.CacheCreationInputTokens > 0
}

// reserveInflightBalance 在 CheckBillingEligibility 之后为余额模式请求登记在途预留。
//
// 成功时把预留句柄挂到 c.Request 的 context 上：之后通过 submit*UsageRecordTask 提交的
// 计费任务会接管一个引用，直到余额缓存实际扣减后才释放。返回的 done 必须 defer 调用
// （停止续期并归还 handler 引用；没有提交计费任务时即刻释放）。
// 开关关闭、订阅模式、Redis 故障时返回 no-op（fail-open）；无法定价时默认 fail-open，
// 配置 fail_closed_on_unpriced=true 时返回 ErrInsufficientBalance。
func reserveInflightBalance(
	c *gin.Context,
	billing *service.BillingCacheService,
	estimator inflightReservationEstimator,
	apiKey *service.APIKey,
	subscription *service.UserSubscription,
	req service.InflightEstimateRequest,
	routes ...rewardRoute,
) (func(), error) {
	if c == nil || c.Request == nil {
		return inflightNoop, nil
	}
	if apiKey != nil && apiKey.User != nil && service.HasPotentialModelTokenCard(c.Request.Context(), apiKey.User.ID) {
		resolver, ok := estimator.(rewardModelResolver)
		if !ok || req.Kind != service.InflightEstimateToken || req.SearchCalls > 0 {
			return inflightNoop, service.ErrInsufficientBalance
		}
		var route rewardRoute
		if len(routes) > 0 {
			route = routes[0]
		} else {
			// Native Chat Completions uses this common entry point.
			route.requested = req.Model
			route.mapping, _ = resolver.ResolveChannelMappingAndRestrict(c.Request.Context(), apiKey.GroupID, req.Model)
		}
		attempt := &rewardAttempt{billing: billing, estimator: estimator, key: apiKey, sub: subscription, req: req, route: route, done: inflightNoop}
		c.Set(rewardAttemptKey, attempt)
		return func() { attempt.done() }, nil
	}
	ctx, done, err := reserveInflightBalanceCtx(c.Request.Context(), billing, estimator, apiKey, subscription, req)
	if err != nil {
		return inflightNoop, err
	}
	c.Request = c.Request.WithContext(ctx)
	return done, nil
}

// reserveInflightBalanceCtx 同 reserveInflightBalance，但返回携带预留句柄的新 context
// （供 WebSocket 等自管 context 的路径）。
func reserveInflightBalanceCtx(
	ctx context.Context,
	billing *service.BillingCacheService,
	estimator inflightReservationEstimator,
	apiKey *service.APIKey,
	subscription *service.UserSubscription,
	req service.InflightEstimateRequest,
) (context.Context, func(), error) {
	if billing == nil || estimator == nil || apiKey == nil || apiKey.User == nil || !billing.InflightReservationEnabled() {
		return ctx, inflightNoop, nil
	}
	if apiKey.Group != nil && apiKey.Group.IsSubscriptionType() && subscription != nil {
		return ctx, inflightNoop, nil
	}
	estimate, priced := estimator.EstimateInflightReservation(ctx, apiKey, req)
	if !priced && billing.InflightReservationFailClosedOnUnpriced() {
		return ctx, inflightNoop, service.ErrInsufficientBalance
	}
	if estimate <= 0 {
		return ctx, inflightNoop, nil
	}
	res, err := billing.ReserveInflight(ctx, apiKey.User, apiKey.Group, subscription, estimate)
	if err != nil {
		return ctx, inflightNoop, err
	}
	if res == nil {
		return ctx, inflightNoop, nil
	}
	return service.WithInflightReservation(ctx, res), res.HandlerDone, nil
}

// grokMediaInflightEstimate 媒体生成请求的估算输入；状态/内容查询返回空模型（不预留：
// 查询会为已生成的媒体计费，不能因余额预留而拦截用户取回已付费结果）。
func grokMediaInflightEstimate(endpoint service.GrokMediaEndpoint, model string, info service.GrokMediaRequestInfo, body []byte) service.InflightEstimateRequest {
	if !endpoint.IsGenerationRequest() {
		return service.InflightEstimateRequest{}
	}
	switch endpoint {
	case service.GrokMediaEndpointImagesGenerations, service.GrokMediaEndpointImagesEdits:
		return service.InflightEstimateRequest{Model: model, BodyBytes: len(body), Kind: service.InflightEstimateImage, Units: info.N}
	default:
		return service.InflightEstimateRequest{
			Model:                model,
			BodyBytes:            len(body),
			Kind:                 service.InflightEstimateVideo,
			Units:                1,
			VideoResolution:      info.Resolution,
			VideoDurationSeconds: info.DurationSeconds,
		}
	}
}

// grokVoiceSTTBytesPerSecond STT 时长粗估（~128kbps 压缩音频）。
const grokVoiceSTTBytesPerSecond = 16000

// grokVoiceInflightEstimate 语音 HTTP 接口估算：TTS 按输入字符数（百万字符），STT 按音频字节粗估时长（小时）。
// 其他接口（custom-voices）无音频计量，返回的估算为 0（不预留）。
func grokVoiceInflightEstimate(endpoint string, body []byte) service.InflightEstimateRequest {
	req := service.InflightEstimateRequest{Model: endpoint, Kind: service.InflightEstimateAudio, AudioMode: endpoint}
	switch endpoint {
	case "tts":
		req.AudioUnits = float64(len([]rune(extractGrokTTSInputText(body)))) / 1e6
	case "stt":
		req.AudioUnits = float64(len(body)) / grokVoiceSTTBytesPerSecond / 3600
	}
	return req
}
