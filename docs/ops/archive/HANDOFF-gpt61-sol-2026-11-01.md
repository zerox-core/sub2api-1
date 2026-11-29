# 交接文档：gpt-6.1-sol 三连问题（400 none / Claude 无推理挡位 / 不识图）

> 交接对象：接手的编码 agent（GPT）。
> 交接人：上一轮排查 agent（只读排查，**未修改任何生产代码**）。
> 生成时间：2026-11-01 16:35 (Asia/Shanghai)
> 仓库：`F:\sub2api`（Go 后端在 `F:\sub2api\backend`，Vue 前端在 `F:\sub2api\frontend`）
> 工具链：`go version go1.27.3 windows/amd64`，可执行 `cd F:\sub2api\backend; go build ./... ; go test ./internal/...`

---

## 0. 一句话摘要

| # | 现象 | 根因层 | 性质 | 状态 |
|---|------|--------|------|------|
| 1 | `/v1/responses` 调 gpt-6.1-sol 返回 400 `Unsupported value: 'none'` | 客户端发出 `reasoning.effort:"none"` + 服务端 OAuth 账号原样透传 | **请求体 bug，可完全修复** | 根因确定，待改码（`/v1/responses` 走 B1+B2，`/v1/messages` 走 B1b）|
| 2 | Claude Code 里只有 gpt-6.1-sol 没有 Effort 推理挡位 | Claude Code 客户端 UI 能力判定（非服务端） | **客户端 UI 判定，非协议 bug** | 根因确定，待改客户端配置 |
| 3 | gpt 系列在会话里"看不到图片" | 尚未定位到具体一跳 | **证据不足** | 需实测抓包 |

第 1、2 条同源（都指向 gpt-6.1-sol 这档模型"不支持 none 推理档"），但**修复位置完全不同**：第 1 条要改 sub2api，第 2 条要改 Claude Code 的环境变量。第 3 条是独立问题。

---

## 1. 用户原始问题（逐字，按提出顺序）

### 问题一（m00005）
> 「检查我新导入的这个号，为什么无法在dsh中调用。测试是正常的但是调用报错」

配套截图（sub2api ops 错误日志）：
- KEY 名称：`we`
- 模型：`gpt-6.1-sol`
- 端点：`入站: /v1/responses`
- IP：`113.103.134.27`
- 分组：`codex-低价`
- 类型：`流式`　平台：`openai`　分类：`上游错误`
- 状态码：`400`
- 错误信息：`Unsupported value: 'none' is not suppo...`
- 时间：`2026/11/01 14:26:31` 与 `2026/11/01 14:26:33`

账号信息（第二张截图）：名称 `gpt大号`，`zhuxice@gmail.com`，5 小时用量 0%、7 天用量 0%、优先级 1、最近使用 1 分钟前、上游声明倍率 `-`。

**关键矛盾点：账号测试通过，但实际调用报错。**

### 问题二（m00370，后被 m00531 修正）
初次描述：
> 「我gpt的账号在混合分组中通过ccs在Claude中调用的时候没推理挡位是不是也是这个问题」

用户修正（m00531，极重要，直接推翻了排查初期的方向）：
> 「但是Claude中其他模型都有，只有gpt6.1sol没有」

### 问题三（m00711）
> 「第一为什么还是没识图功能啊，第二我说的思考挡位不是关闭思考」

并附三张 Claude Code 截图：
- 某模型回复："我看不到你发的截图，因为当前模型不支持图像。"
- 模型选择器：选中 `deepseek-v4.1-flash` 时，底部显示 `Effort  High ›`，展开面板有 `Low / Medium / High(Recommended) / Extra / Max`
- 同上选择器：切到 `gpt-6.1-sol` 后，**`Effort` 这一行整条消失**，底部只剩 `Bypass permissions  gpt-6.1-sol`

> 注意用户的澄清："思考挡位不是关闭思考" —— 他指的是**切到 gpt-6.1-sol 后 Effort 选项消失**，不是"关闭推理导致 400"。这两件事要分开处理。

---

## 2. 环境事实（已实测确认，供接手者复现）

### 2.1 运行形态
- 本机 **没有** sub2api 进程，`8080 / 3000 / 3001 / 8000 / 9000 / 8081 / 63558 / 15721` 均无监听 → 线上 sub2api 实例不在这台机器上，**无法本地复现线上链路**，只能靠代码 + 日志推理。
- cc-switch 配置为 `mode: proxy`，Claude Code 走 `http://127.0.0.1:15721` 本地代理；但该端口当前也没起。
- DSH 桌面端在 `F:\deepseek-harness\home`，profile 在 `F:\deepseek-harness\home\profiles\desktop\cordis.patch.yml`。

### 2.2 三方的 baseURL 与模型名
| 客户端 | provider | baseURL | api 类型 |
|--------|----------|---------|----------|
| DSH | `gpt` | `https://api.zeroxcore.tech/v1` | `openai-responses` |
| DSH | `liveo` | `https://api.zeroxcore.tech`（无 `/v1`） | openai-completions |
| DSH | `grok` | `https://api.zeroxcore.tech`（无 `/v1`） | openai-responses |
| DSH | `sub2ds` | `https://api.zeroxcore.tech/v1` | openai-completions |
| Claude Code | — | `http://127.0.0.1:15721`（cc-switch proxy） | Anthropic Messages |

`https://api.zeroxcore.tech` 是 sub2api 的公网入口（"零核的小店"），`http://localhost:8080` 是 sub2api 本地实例（cc-switch 里 `sub2api-1778662815224` 这条）。

### 2.3 官方目录事实（决定性证据）
`F:\sub2api\backend\internal\pkg\openai\codex_gpt61_sol.json`（从 openai/codex `b1e72963c3b71a9265a551e54beff078384efed9` 的 `models.json` 原样嵌入）：
- `"slug": "gpt-6.1-sol"`
- `"default_reasoning_level": "low"`
- `"supported_reasoning_levels"` = **low / medium / high / xhigh / max / ultra**
- **没有 `none`，也没有 `minimal`**

→ 这就是上游 400 的官方依据：gpt-6.1-sol 不接受 `reasoning.effort: "none"`。

---

## 3. 问题一：400 `Unsupported value: 'none'`

### 3.1 完整因果链（已在两侧代码中逐行验证）

**客户端侧（DSH）：**
1. `F:\deepseek-harness\home\profiles\desktop\cordis.patch.yml:150-156` 里 gpt-6.1-sol 声明了 `reasoningEfforts: {off: null, low: low, medium: medium, high: high}`。
2. `F:\deepseek-harness\app\node_modules\@deepseek-ai\dsh-llm-pi-ai\lib\index.js:567-590` 的 `resolveModelReasoning`：声明 `off: null` 时，`off` 这个 key **保持不存在**（不是置为 null）。原文注释：
   > "A declared `off` with no value is the one exception: it stays absent from the map, which pi-ai reads as 'supported, send nothing' — the correct dispatch where not thinking is the parameter's absence — while `off` with a value sends that value."
3. 同一文件 `:1674-1686` `profileOptions`：`const enabledReasoning = reasoning === "off" ? void 0 : reasoning;` → 选 off 时不下发 reasoning。
4. 但 `F:\deepseek-harness\app\node_modules\@earendil-works\pi-ai\dist\api\openai-responses.js:248-266`（pi-ai 0.87.1 `buildParams`）的兜底分支把它又变回 `"none"`：
   ```js
   } else if (model.provider !== "github-copilot" && model.thinkingLevelMap?.off !== null) {
       params.reasoning = { effort: (model.thinkingLevelMap?.off ?? "none") };  // ← 第 261 行
   }
   ```
   因为 `map.off` 是 `undefined`（absent）而不是 `null`，`undefined !== null` 成立 → 发出 `{"reasoning":{"effort":"none"}}`。

**服务端侧（sub2api）：**
5. 路由：`F:\sub2api\backend\internal\server\routes\gateway.go:218-231` 把 `POST /v1/responses` 交给 `h.OpenAIGateway.Responses(c)`（openai 平台直通）。
6. `F:\sub2api\backend\internal\handler\openai_gateway_handler.go:389` `Responses()` → `:797-804` 调 `h.gatewayService.Forward(...)`。
7. `F:\sub2api\backend\internal\service\openai_gateway_forward.go:21` `Forward()`，`:27` 只调用一次 `filterOpenAIResponsesNoneReasoningEffortForAccount(account, body)`。
8. 但该过滤器在 `F:\sub2api\backend\internal\service\openai_gateway_request_body.go:65-80` 的判定是：
   ```go
   func shouldPreserveOpenAIResponsesNoneReasoningEffort(account *Account) bool {
       if account.IsOpenAIPassthroughEnabled() { return true }
       if account.IsOpenAIOAuthLike() { return true }   // ← 用户的 OAuth 账号命中这里
       ...
   }
   ```
   用户账号 `zhuxice@gmail.com` 是 **OAuth 类型**（`AccountTypeOAuth` / `AccountTypeSetupToken`）→ **`none` 被原样保留并透传给上游**。
9. 唯一能拦住它的校验器 `validateGPT61SolCompatRequest`（`openai_gateway_request_body.go:2600-2621`）**只挂在 5 条路径上**，native `/v1/responses` 直通**没有调用**：
   - `openai_gateway_chat_completions.go:166`
   - `openai_gateway_chat_completions_raw.go:77`
   - `openai_gateway_messages.go:91`
   - `openai_gateway_messages_chat_fallback.go:63`
   - `openai_gateway_responses_chat_fallback.go:75`
10. 还有第二处伤害：`openai_gateway_forward.go:400-403` 会把 `minimal` **主动改写成 `none`**：
    ```go
    if strings.TrimSpace(gjson.GetBytes(body, "reasoning.effort").String()) == "minimal" {
        markPatchSet("reasoning.effort", "none")
    }
    ```
11. 上游收到 `none` → 返回 400 `Unsupported value: 'none'` → 落到 ops 日志。

**为什么"账号测试正常"：**
`F:\sub2api\backend\internal\service\account_test_service.go:2775-2801` `createOpenAITestPayload(modelID string, isOAuth bool)` 只构造：
```
model / input(role=user, input_text="hi") / stream:true / (OAuth 时) store:false / instructions
```
**完全不含 `reasoning` 字段** → 测试永远碰不到这个 400。这解释了用户"测试正常但调用报错"的疑问，**测试本身没有覆盖该场景，不是账号有问题**。

### 3.2 修复方案（推荐 B，改 sub2api）

#### B1（核心·必做）：在 Forward 主路径把 Sol/Terra 的非法档位降级

**改动位置：** 只在 `F:\sub2api\backend\internal\service\openai_gateway_forward.go` 内插入一段代码，**不需要新增独立函数**（因为要用到 `Forward()` 闭包里的 `markPatchSet`）。

在 `:375` `billingModel, upstreamModel := resolveOpenAIForwardMappedModels(...)` **之后**（此时 `upstreamModel` 已含映射后的真实模型名）、`:400` 的 minimal 改写**之前**，插入：

```go
// GPT-6.1 tiers (sol/terra) do not accept none/minimal upstream: the published
// catalog starts at "low". Codex clients still send them when the user turns
// reasoning off, so downgrade instead of forwarding a body the vendor rejects
// with 400 "Unsupported value: 'none'".
if openai.IsGPT61ModelSpelling(upstreamModel) {
	downgraded := make(map[string]string, 3)
	for _, path := range []string{"reasoning.effort", "reasoning_effort", "output_config.effort"} {
		value := strings.ToLower(strings.TrimSpace(gjson.GetBytes(body, path).String()))
		if value != "none" && value != "minimal" {
			continue
		}
		downgraded[path] = value
		markPatchSet(path, "low")
	}
	// A disabled thinking block carries no effort of its own once the client
	// omits it, so pin the lowest tier rather than letting the upstream default
	// apply silently.
	if gjson.GetBytes(body, "thinking.type").String() == "disabled" && len(downgraded) == 0 {
		markPatchSet("reasoning.effort", "low")
	}
	for path, value := range downgraded {
		logger.LegacyPrintf("service.openai_gateway",
			"[OpenAI] Downgraded unsupported reasoning effort %q -> low at %s for %s (account: %s)",
			value, path, upstreamModel, account.Name)
	}
}
```

> **实现注意**：不要用 `sjson.SetBytes` 直接改 `body`。`Forward()` 全程走 `openAIRequestView` 的延迟补丁机制（`markPatchSet` 定义在 `:314-323`，`requestView.MarkPatchSet` 在 `openai_gateway_request_body.go:1130` 附近，只接受 `isSimpleOpenAIRequestPatchPath` 认可的简单点路径——上面三条路径都合法）。直接改 `body` 会和后续 `ensureReqBody()`/`ApplyPatches()` 冲突。

> 位置选择理由：必须放在 `:375` 之后，否则自定义模型映射（比如用户把 `gpt-6.1-sol` 映射成别的名字）会导致 `IsGPT61ModelSpelling(upstreamModel)` 判定失败。
> 放在 `:400` 之前，是因为 `:400-403` 的 minimal 处理会把这些值改写成 `none`——顺序反了会打架（B2 会同时修掉这点，两处都改更稳）。

#### B1b（必做·Claude Code 走的这条路）：`/v1/messages` 也要降级

**已核实：`/v1/messages` 不经过 `Forward()`。** 它走的是独立的 `ForwardAsAnthropic`：

- `F:\sub2api\backend\internal\handler\openai_gateway_handler.go:1158` `Messages(c)` → 最终调 `s.ForwardAsAnthropic(...)`
- `F:\sub2api\backend\internal\service\openai_gateway_messages.go:28` `func (s *OpenAIGatewayService) ForwardAsAnthropic(...)`
  - `:63-72` 先按 `resolveUpstreamProtocolFor` 分流：原生 Anthropic 端点直通（`:67`）、chat_completions 转换（`:71`）；否则继续走 Responses 转换
  - `:89-90` `billingModel := resolveOpenAIForwardModel(...)` / `upstreamModel := normalizeOpenAIModelForUpstream(...)`
  - **`:91` `if err := validateGPT61SolCompatRequest(body, upstreamModel); err != nil { writeAnthropicError(c, http.StatusBadRequest, "invalid_request_error", err.Error()); return nil, err }`** ← 这里直接 400 拒绝，**不会降级**
  - `:147` `responsesReq, err := apicompat.AnthropicToResponses(&anthropicReq)`
  - `:163-165` `responsesReq.Reasoning.Effort = openAICompatAnthropicReasoningEffort(&anthropicReq, upstreamModel, responsesReq.Reasoning.Effort)`
  - `:206` `responsesBody, err := json.Marshal(responsesReq)`
  - `:384` `upstreamReq, err = s.buildUpstreamRequest(upstreamCtx, c, account, responsesBody, token, isStream, promptCacheKey, false)`
  - **注意：全程没有调用 `filterOpenAIResponsesNoneReasoningEffortForAccount`，也没有 `Forward()`。**

**因此 `/v1/messages` 的修法：**

注意这条链路上 effort 有两个来源（`openai_gateway_messages.go:164` 调 `apicompat.AnthropicToResponses` → `anthropic_to_responses.go:431-440` `anthropicReasoningEffort`）：
1. `thinking.type == "disabled"` → 返回 `"none"`
2. `output_config.effort`（缺省 `"medium"`）→ `mapAnthropicEffortToResponses`，`max → xhigh`

所以**光改 `output_config.effort` 不够**，`thinking.type == "disabled"` 那条也必须处理。

**推荐改法：在 `:91` 校验前，把"关闭思考"翻译成"最低档 low"。**

在 `openai_gateway_messages.go` 里 `:90` 之后、`:91` 之前插入（已核对该文件原文：`:79` 解析 `anthropicReq`、`:82` `anthropicDigestReq := cloneAnthropicRequestForDigest(&anthropicReq)`、`:89-90` 算出 `billingModel`/`upstreamModel`、`:91` 即校验）：

```go
// GPT-6.1 tiers reject none/minimal upstream, and Claude Code maps "thinking
// off" to reasoning.effort "none". Downgrade to the model's lowest supported
// tier before the compat validator turns this into a 400 the client cannot
// recover from (claude.exe does not recognize our error text, so it will not
// latch-and-retry the way it does for real Anthropic 400s).
if openai.IsGPT61ModelSpelling(upstreamModel) {
	if downgraded, changed := downgradeGPT61AnthropicBody(body, upstreamModel); changed {
		body = downgraded
		if err := json.Unmarshal(body, &anthropicReq); err != nil {
			return nil, fmt.Errorf("parse anthropic request after reasoning downgrade: %w", err)
		}
		// :82 的 anthropicDigestReq 是降级前克隆的，里面还留着 thinking.type=disabled。
		// prompt cache 链是按它算的，必须同步刷新，否则关闭思考与选 low 的会话
		// 会算出两条不同的 digest 链、互不复用缓存。
		anthropicDigestReq = cloneAnthropicRequestForDigest(&anthropicReq)
		logger.LegacyPrintf("service.openai_gateway",
			"[OpenAI] Messages: downgraded disabled/none reasoning to low for %s (account: %s)",
			upstreamModel, account.Name)
	}
}
```

配套的纯 byte 工具函数（放 `openai_gateway_request_body.go`，紧邻 `normalizeOpenAIReasoningEffortForModel`）：

```go
// downgradeGPT61AnthropicBody rewrites an Anthropic /v1/messages body so that
// GPT-6.1 tiers never receive an unsupported reasoning effort. Claude Code sends
// thinking.type="disabled" (or output_config.effort="none") when the user turns
// reasoning off; both map to OpenAI effort "none", which the published GPT-6.1
// catalog does not list. Rewrite to the lowest supported tier instead.
func downgradeGPT61AnthropicBody(body []byte, model string) ([]byte, bool) {
	if !openai.IsGPT61ModelSpelling(model) {
		return body, false
	}
	changed := false
	disabled := gjson.GetBytes(body, "thinking.type").String() == "disabled"
	if disabled {
		// Drop the explicit disable so AnthropicToResponses falls back to
		// output_config.effort instead of hard-coding "none".
		body, _ = sjson.DeleteBytes(body, "thinking")
		changed = true
	}
	for _, path := range []string{"output_config.effort", "reasoning.effort", "reasoning_effort"} {
		res := gjson.GetBytes(body, path)
		if res.Type != gjson.String {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(res.String())) {
		case "none", "minimal":
			body, _ = sjson.SetBytes(body, path, "low")
			changed = true
		}
	}
	// If nothing set an effort at all after dropping thinking, pin "low" so the
	// request does not silently fall back to the bridge's "medium" default.
	if disabled && !gjson.GetBytes(body, "output_config.effort").Exists() {
		body, _ = sjson.SetBytes(body, "output_config.effort", "low")
	}
	return body, changed
}
```

> 需要 `"github.com/tidwall/sjson"`。`openai_gateway_request_body.go:19-20` 已同时引入 `gjson` 和 `sjson`，无需补 import。

**为什么不直接把 `:91` 的校验删掉/改成 warn：** 那样 `none` 会继续往下走到上游，只是把 400 从本地推迟到上游，问题一的现象会重现。必须"降级"而不是"放行"。

> **重要**：如果不做 B1b，问题二（配好 Claude 挡位）之后一旦用户选"关闭"，Claude Code 侧会收到 `gpt-6.1-sol does not support reasoning effort "none"; use low, medium, high, xhigh or max` 的 400，而且 claude.exe 的 `wq()` 分类器**匹配不到**这个文案（它要找 `effort parameter ... not support` 或 `output_config ... effort ... extra inputs are not permitted`），所以**不会自动 latch+重试**，用户会直接看到报错。这是 B1b 必须做的原因。

#### B2（必做·安全网）：`minimal → none` 改写对 GPT-6.1 改成 `minimal → low`

**为什么 B1 之后还要改这里：** B1 会把 `minimal` 先降级为 `low`，所以 B2 的条件通常不会再命中。但 `Forward()` 内部有多条重试/重建 body 的分支（例如 `:713` 附近的 `bodyModified = false` 复位、以及 `deriveOpenAIForwardAttemptBody` 重新构造 attempt body），B1 的补丁不保证在所有分支上都已应用。保留 B2 作为第二道闸，避免任何路径把 `minimal` 重新变成 `none`。

**文件：** `F:\sub2api\backend\internal\service\openai_gateway_forward.go:400-403`

把：
```go
if strings.TrimSpace(gjson.GetBytes(body, "reasoning.effort").String()) == "minimal" {
	markPatchSet("reasoning.effort", "none")
	logger.LegacyPrintf("service.openai_gateway", "[OpenAI] Normalized reasoning.effort: minimal -> none (account: %s)", account.Name)
}
```
改成：
```go
if strings.TrimSpace(gjson.GetBytes(body, "reasoning.effort").String()) == "minimal" {
	target := "none"
	if openai.IsGPT61ModelSpelling(upstreamModel) {
		target = "low" // GPT-6.1 tiers do not accept none/minimal upstream.
	}
	markPatchSet("reasoning.effort", target)
	logger.LegacyPrintf("service.openai_gateway",
		"[OpenAI] Normalized reasoning.effort: minimal -> %s (account: %s)", target, account.Name)
}
```

#### B3（建议·防御纵深）：把校验器也挂到 native `/v1/responses`

`validateGPT61SolCompatRequest` 目前只是"报错拒绝"，行为对用户不友好（会 400）。**建议顺序：先做 B1/B2 把非法值降级，再加 B3 做兜底审计**（记 warn，不阻断），避免破坏既有客户端。

若要做，位置：`openai_gateway_forward.go` 调用前（handler 层 `:797-804` 附近）或 `Forward()` 入口处，仅在 B1 未能改写的情况下记 `logger.LegacyPrintf` warn。

#### 备选方案 A（不改后端，改 DSH profile，最快止血）

`F:\deepseek-harness\home\profiles\desktop\cordis.patch.yml:150-156` 把 gpt-6.1-sol 的 `off: null` 整行删掉：

```yaml
          - id: gpt-6.1-sol
            name: GPT-6.1 Sol
            reasoningEfforts:
              low: low
              medium: medium
              high: high
```

效果：`map.off` 变成 `null`（因为未声明档位会被 `resolveModelReasoning` 置 null）→ pi-ai 走 `else if (map.off !== null)` 判断 → `null !== null` 为 false → **完全不发 reasoning 字段** → 不报 400。
代价：UI 里该模型失去"关闭"档（但反正它本来也不支持）。这是**立刻见效的最小改动**，但不能保护其他客户端（Codex CLI、其他 DSH profile）。
注意 `F:\deepseek-harness\home\profiles\web\cordis.patch.yml` 有同构配置，也要同步。

#### 备选方案 C（不推荐）：改 pi-ai

`F:\deepseek-harness\app\node_modules\@earendil-works\pi-ai\dist\api\openai-responses.js:261` 把 `?? "none"` 改成不发。**依赖包一升级就丢**，不推荐。

### 3.3 验收标准
1. `cd F:\sub2api\backend; go build ./...` 通过。
2. 新增单元测试（B1 是 `Forward()` 内联逻辑，测试走 handler 层更合适）：构造 body `{"model":"gpt-6.1-sol","reasoning":{"effort":"none"}}` 经 `Forward` 补丁后，断言上游收到的 body 是 `"low"`；`gpt-5.5` 的 `none` 保持不变；`gpt-6.1-terra` 的 `none` 也变 `low`；`output_config.effort:"none"` 同样降级。
   **B1b 可直接单测工具函数**：`downgradeGPT61AnthropicBody` 是纯函数，覆盖三例——`thinking.type:"disabled"`（→ 删除 thinking 并写 `output_config.effort:"low"`）、`output_config.effort:"none"`（→ `"low"`）、`gpt-5.5` 模型名（→ 原样返回、`changed=false`）。
   参考 `openai_gateway_request_body_reasoning_test.go` 现有的构造方式。
3. 回归：`go test ./internal/service/... ./internal/handler/...` 全绿（重点看 `openai_gateway_chat_completions_test.go`、`openai_gateway_request_body_reasoning_test.go`、`reasoning_effort_billing_test.go`，它们断言了现有 `minimal→none` 行为，可能需要同步更新期望值）。
4. 线上验证（两条路径都要）：
   - `/v1/responses`：在 DSH 里把 gpt-6.1-sol 推理档选「关闭」，发一句话，应成功且 ops 日志无 400。
   - `/v1/messages`：在 Claude Code 里（启动 cc-switch 代理后）对 gpt-6.1-sol 关闭思考，发一句话，应成功。**注意 B1b 生效后，本地 400 不会再出现**；如果仍 400，说明 `:91` 之前的插入点没生效。

---

## 4. 问题二：Claude 里只有 gpt-6.1-sol 没有推理挡位

### 4.1 先明确一件事（避免走错方向）

**截图里那个界面不是 DSH，是 Claude Code（`claude.exe`）自己的 UI。** 证据：
- 在 `C:\Users\Lenovo\AppData\Roaming\npm\node_modules\@anthropic-ai\claude-code\bin\claude.exe`（2.1.308，297,376,928 字节）里做字符串计数：`"Bypass permissions"` 出现 5 次、`"Fastest for quick answers"` 6 次、`"Higher effort means more thorough responses"` 57 次。
- 截图里那四句描述文案正是 claude.exe 的内置常量：
  ```js
  ANTHROPIC_TIER_NAMES = ["sonnet","opus","haiku","fable","mythos"]
  EFFORT_LEVELS = ["low","medium","high","xhigh","max"]
  TIER_DESCRIPTIONS = {
    haiku:  "Fastest for quick answers",
    sonnet: "Most efficient for everyday tasks",
    opus:   "Most capable for ambitious work",
    fable:  "For your toughest challenges"
  }
  ```
  → 截图里 `gpt-6.1-sol` 显示 "Fastest for quick answers" = 被映射到 `haiku` tier；`gpt-6.1-terra` = "Most capable for ambitious work" = `opus` tier；`GLM-5.3-Flash` = `fable` tier；`deepseek-v4.1-flash` = `sonnet` tier。
- **重要推论：DSH 的 `/v1/models` 返回什么，claude.exe 根本不看。** 所以"在 sub2api 的模型清单里加 reasoning 元数据"对这个问题**无效**。

### 4.2 根因：claude.exe 的 `uw(model)` 判定

**核心函数**（二进制偏移 @246956798，逐字）：

```js
function uw(e){
  if(eir(e))return!1;                                  // ① 本会话 latch
  let n=ODe(e,"effort"); if(n!==void 0)return n;        // ② 环境变量能力覆盖
  let r=qe(e), s=bvt("effort",r); if(s!==void 0)return s; // ③ CLAUDE_CODE_MODEL_CAPABILITIES
  let d=azr(e,r); if(d!==void 0)return d.length>0;        // ④ 内置目录 effort_levels
  if(r.includes("claude-3-")||r==="claude-opus-4-0"||r==="claude-opus-4-1"||
     r==="claude-sonnet-4-0"||r==="claude-sonnet-4-5"||r==="claude-haiku-4-5")return!1;
  if(a.CLAUDE_CODE_ALWAYS_ENABLE_EFFORT)return!0;
  if(rS(r,"effort",e)||r==="claude-mythos-5")return!0;    // ⑤
  return tK(Td(e))                                      // ⑥ 兜底
}
```

- **④ 拿不到**：`azr()` → `_i()` → `u2e()` → `zS(rf(), ...)`，而 `rf()`/`C1()` 读的是 served catalog / baked catalog。`function C1(){ ... if(n!==null&&!Pi())return null; }`，`function Pi(){return Ae()==="firstParty"&&Fi()}`，`function Lu(){let e=process.env.ANTHROPIC_BASE_URL;if(!e)return!0;return Ku(e)}`，`Ku` 只认 `api.anthropic.com`。
  → 用户 `C:\Users\Lenovo\.claude\settings.json:4` 是 `"ANTHROPIC_BASE_URL": "http://127.0.0.1:15721"` → **served catalog 失效**。
  而 gpt-6.1-sol 也**不在** claude.exe 编译进去的 baked catalog（`config.models` 里全是 `claude-*`），所以 `d === undefined`，跳过 ④。
- **⑥ 兜底为 false**：`function tK(e=Ae()){return e==="firstParty"||zL(e)||e==="foundry"||e==="mantle"}`，白名单**不含 `"gateway"`**。
  用户 `settings.json:3` 是 `"ANTHROPIC_AUTH_TOKEN": "PROXY_MANAGED"` + cc-switch `live-state.json` 里 `claude` 的 `"mode": "proxy"` → `Ae()` 返回 `"gateway"` → `tK("gateway") === false`。
- ①②③⑤ 都没配置 → **最终返回 false → Effort 行不渲染**。

**为什么其他模型有挡位：**
- `deepseek-v4.1-flash`、`GLM-5.3-Flash` 等在这些会话里被映射到 `claude-sonnet-5-5` / `claude-fable-5-1` 等 **内置目录里的 claude-* 模型**，走 ④ 拿到 `effort_levels: ["low","medium","high","xhigh","max"]` → 有挡位。
- `gpt-6.1-sol` 没有对应的内置 claude-* 条目（它名字里含 `gpt`，命中 claude.exe 的"非 Anthropic 模型"正则 `aE=/ark-code|astron|...|glm|gpt|grok|.../`）→ 走 ⑥ → 无挡位。

旁证：`C:\Users\Lenovo\.claude\projects\F--qiandun-ArtCodeP\37b6bb00-....jsonl` 里该会话记录 `"model":"gpt-6.1-sol"`, `"requestedModel":"claude-haiku-4-5[1m]"`, `"perTurnEffort":null`, `"thinking_tokens":0` —— 确实没走 effort。

> 顺带一个"为什么第 1 次能用后来不行"的解释：`function eir(e){return n().host.requestLatches.effortUnsupportedModels().has(e)}` + `Hvn()`。如果该模型曾因为 `output_config.effort` 收到过 400，本会话内会被 **latch 永久关闭**（日志 `[effort] model ... rejected output_config.effort; latching unsupported and retrying without it.`）。这是会话级、不跨会话。

### 4.3 修复方案

#### 首选：加 `CLAUDE_CODE_MODEL_CAPABILITIES` 环境变量

在 `C:\Users\Lenovo\.claude\settings.json` 的 `env` 里加一行（注意 JSON 转义）：

```json
"env": {
  "ANTHROPIC_BASE_URL": "http://127.0.0.1:15721",
  "ANTHROPIC_AUTH_TOKEN": "PROXY_MANAGED",
  ...原有内容...,
  "CLAUDE_CODE_MODEL_CAPABILITIES": "gpt-6*=effort,max_effort,xhigh_effort;glm-5*=effort;deepseek-v4*=effort"
}
```

生效原理（走 ③，不受 gateway 门控）：
```js
function H4o(e){                    // 解析 CLAUDE_CODE_MODEL_CAPABILITIES
  let t=new Map, r=a.CLAUDE_CODE_MODEL_CAPABILITIES;
  if(r===void 0)return t;
  let n=g(e);                       // g() 去掉 [1m] 后缀
  for(let i of r.split(";")){
    let d=i.indexOf("=");
    if(d!==-1){
      let l=i.slice(0,d).trim();
      if(l.endsWith("*") ? n.startsWith(l.slice(0,-1)) : n===l) ... // 前缀通配
    }
    for(let l of (d===-1?i:i.slice(d+1)).split(",")){
      let _=l.trim(), b=!_.startsWith("-");   // "-" 前缀 = 显式禁用
      t.set(b?_:_.slice(1), b);
    }
  }
  return t
}
function bvt(e,t){return H4o(t).get(e)}
function rS(e,t,r){return bvt(t,e)??u_n(e,t,r)}
```
`uw()` 的 ③ 分支 `let s=bvt("effort",r); if(s!==void 0)return s;` 一旦命中 `true` 就**立即返回 true**，不会再走到 ⑥ 的 `tK("gateway")`。

**注意事项：**
- 档位能力位名是 `effort` / `max_effort` / `xhigh_effort`（见 `N4o` 能力位列表），**不是 `low/medium/high`**。
- **不要**给 `off`/`none` 相关能力位——gpt-6.1-sol 上游不支持。
- 前缀通配用 `*`（`l.endsWith("*")` → `n.startsWith(l.slice(0,-1))`），所以 `gpt-6*` 可同时覆盖 `gpt-6-astra` / `gpt-6-luna` / `gpt-6.1-sol` / `gpt-6.1-terra`。
- 模型名带 `[1m]` 后缀时由 `g("[1m]")` 剥离，不用单独写规则。

#### 次选：cc-switch 侧注入
cc-switch 的 `cc-switch.db` 里当前 **0 命中** `SUPPORTED_CAPABILITIES` / `CLAUDE_CODE_MODEL_CAPABILITIES`（已实测）。若用户希望由 cc-switch 统一下发，可在 provider 配置的环境变量段里加同样的 key。这需要 cc-switch 侧支持，属于用户侧操作，**不属于 sub2api 仓库的改动范围**。

#### 明确无效的方案（别再试）
- ❌ 在 sub2api 的 `/v1/models` 里给 composite 分组加 `reasoningEfforts` 元数据 —— claude.exe 不读 HTTP 返回的模型清单来做这个判定（只有 `gatewayDiscovery` 那条会读，但它 `filter((ce)=>/(claude|anthropic)/i.test(ce.id))` 只要 claude/anthropic 名字的）。
- ❌ 让 sub2api 输出 `effort_levels` 字段 —— 那是 claude.exe 内置目录（baked catalog）的私有字段，HTTP 通道进不去（served catalog 有 `Pi()` 门控，第三方 host 一律失效）。
- ⚠️ 注意：这条结论只针对**挡位是否显示**。`/v1/models` 的 `input_modalities` 对**识图**（问题三）仍然有影响（见第 5 节嫌疑 B），两件事不要混。

### 4.3.5 补充：这条链路的真实请求路径（便于验证）

Claude Code 走 Anthropic 协议，混合分组下请求路径是：

```
claude.exe (base=http://127.0.0.1:15721)
  → cc-switch proxy (:15721，mode=proxy)
    → sub2api POST /v1/messages（composite 分组）
      → F:\sub2api\backend\internal\handler\openai_gateway_handler.go:1158 Messages(c)
        → :1220 ensureCompositeTargetPlatform  ← 按模型名解析出目标平台=openai
        → :1225 bindOpenAIReasoningEffortPolicyForMessagesRequest
        → :1230-1234 解析 thinkingEnabled（thinking.type 为 enabled/adaptive）
        → F:\sub2api\backend\internal\pkg\apicompat\anthropic_to_responses.go:431-440 anthropicReasoningEffort()
             thinking.type=="disabled" → "none"
             否则 output_config.effort（缺省 "medium"），max→xhigh
        → F:\sub2api\backend\internal\service\openai_gateway_messages.go:91 validateGPT61SolCompatRequest
             （这里会本地 400，文案是 "does not support reasoning effort ..."）
        → 转成 Responses 请求转发到上游
```

关键点：**走的是 `/v1/messages` 而不是 `/v1/responses`**。已核实 `openai_gateway_messages.go` **不调用** `Forward()`——它走自己的 `ForwardAsAnthropic`（见第 3 节 B1b）。所以问题一的修复必须做 **B1b**，否则挡位配好后用户一旦选"关闭/off"，仍会命中 `openai_gateway_messages.go:91` 的本地 400。

### 4.4 验收标准
1. 改完 `settings.json` 后重启 Claude Code（env 只在启动时读）。
2. 选择器切到 `gpt-6.1-sol`，底部状态栏应出现 `Effort  High ›` 之类的档位入口，展开后能看到 `Low / Medium / High / Extra / Max`。
3. 选 `High` 发一条消息，检查请求体里 `output_config.effort` 或 `thinking` 是否带上了——对应 sub2api 侧 `F:\sub2api\backend\internal\pkg\apicompat\anthropic_to_responses.go:431-440` `anthropicReasoningEffort()` 应产出 `high`（而不是 `none`）。
   > 档位映射细节（`anthropic_to_responses.go:442-449` `mapAnthropicEffortToResponses`）：`low/medium/high` 直通，**`max → xhigh`**。所以 Claude 端的 `Extra` 和 `Max` 到了 OpenAI 侧都是 `xhigh`，用户不会看到 `max` 真正透传（除非走 `openai.IsGPT61SolModelSpelling` 那条 `output_config.effort == "max"` 特例，见 `anthropic_to_responses.go:63-73`）。这是既有行为，**不是本 bug 的一部分，不要顺手改**。
4. **注意**：如果客户端真发了 `effort: none` 又不做降级，会命中 `openai_gateway_messages.go:91` 的 `validateGPT61SolCompatRequest` → 本地 400，报错文案是 `gpt-6.1-sol does not support reasoning effort "none"; use low, medium, high, xhigh or max`（`F:\sub2api\backend\internal\pkg\openai\constants.go:272`）。所以**问题一的 B1b 修复要先做**，否则配好挡位后一点"关闭"还是会 400。

---

## 5. 问题三：gpt 系列不识图

### 5.1 已经排除的嫌疑（这些地方都没问题，别再查）

1. **DSH 元数据层没丢 image**
   - `F:\deepseek-harness\home\profiles\desktop\cordis.patch.yml:132-134` provider `gpt` 有 `defaultInput: [text, image]`。
   - `F:\deepseek-harness\app\node_modules\@deepseek-ai\dsh-llm-pi-ai\lib\index.js:687`：
     ```js
     input: declaredInput(entry.input) ?? base?.input ?? [...request.defaultInput],
     ```
     模型级没写 `input` → 走 provider 的 `defaultInput` → 含 image。
   - 全部 41 个 pi-ai provider catalog JSON 里 **0 命中** `gpt-6.1-sol` / `gpt-6.1-terra` / `gpt-6-astra` / `gpt-6-luna`（`F:\deepseek-harness\app\node_modules\@earendil-works\pi-ai\dist\providers\data\`），所以 `base?.input` 恒 undefined，结论不变。
2. **DSH 会话日志证明图片没被降级**
   - 解码 `F:\deepseek-harness\home\sessions` 下所有 `.zstd` 会话（多帧，`zlib.zstdDecompressSync` 按 `28 B5 2F FD` 分帧），正则找 `[image omitted because this model accepts text only; attachment sha256:` → **0 命中**。
   - 即 `F:\deepseek-harness\app\node_modules\@deepseek-ai\dsh-llm\lib\index.js:2311` 的降级分支从没触发过。
3. **pi-ai 确实会把图编码进请求**
   - `F:\deepseek-harness\app\node_modules\@earendil-works\pi-ai\dist\api\openai-responses-shared.js:140-167`：image 块 → `{ type: "input_image", detail: "auto", image_url: "data:<mime>;base64,<data>" }`。
4. **sub2api 没有"按模型剥图"的代码**
   - 全仓库 grep `stripImage|dropImage|textOnly` 无相关实现。唯一特例是 `F:\sub2api\backend\internal\service\openai_codex_transform.go:900-905` `validateCodexSparkInput`，**仅针对 `gpt-5.3-codex-spark`**，与 gpt-6.1-sol 无关。
   - Anthropic→Responses 转换会把图正确转成 `input_image`：`F:\sub2api\backend\internal\pkg\apicompat\anthropic_to_responses.go:197-259` `anthropicUserToResponses`。

### 5.2 剩下的两个嫌疑点

**嫌疑 A（最可能）：上游 `https://api.zeroxcore.tech/v1` 对 gpt-6.1-sol 不收图**
模型"看不到图"可能是上游直接把 `input_image` 丢掉或降级，而不是报错。需要实测：
- 在 DSH 里用 gpt-6.1-sol 发一张带文字的图片，问"图里写了什么"。
- 同时抓 sub2api ops 日志里该次请求：看 `input` 数组里是否有 `{"type":"input_image",...}`。
- 若请求体里有图但回复说看不到 → 问题在上游中转站，**sub2api 无法修复**，只能换上游或换模型。

**嫌疑 B：`/v1/models` 的 input_modalities 元数据把 image 覆盖成 text**
`F:\sub2api\backend\internal\service\openai_codex_model_metadata.go:438-442`：
```go
if metadata.inputModalitiesConflict {
    descriptor.InputModalities = []string{"text"}     // ← 冲突时直接砍成纯文本
} else if modalities := normalizeCodexInputModalities(metadata.InputModalities); len(modalities) > 0 {
    descriptor.InputModalities = modalities
}
```
如果上游 `/v1/models` 对这些模型只报 `["text"]`，或报的模态信息互相冲突，就会有模型被标成纯文本。
检查方法：`curl -H "Authorization: Bearer <key>" https://api.zeroxcore.tech/v1/models` 看 gpt-6.1-sol 那条有没有 `input_modalities` 字段。

相关代码（供排查扩展）：
- `F:\sub2api\backend\internal\service\openai_codex_models_service.go:804-818` `isOpenAICodexImageInputModel` —— `gpt-6.1-sol` 命中 `isOpenAIGPT6Model`，**静态判定是支持的**。
- 同文件 `:1368-1416` `accountCodexModelSupportsImageInput` —— OAuth 账号在 `:1398-1400` 直接 `return true`；纯 APIKey 在 `:1401-1406` 默认 true。
- 同文件 `:1080-1084` —— 若 `imageInputModels` 非空则 `descriptor.InputModalities = []string{"text","image"}`。
- `F:\sub2api\backend\internal\service\model_capability.go:72-76` `modelVisionMarkers` 含 `"gpt-6"`（另一个判定入口）。

### 5.3 验收标准
- 用 gpt-6.1-sol 发一张含文字的截图，能正确读出图中文字。
- sub2api ops 日志里该请求的 body 含 `input_image` 且上游返回 200（不是 400/静态降级）。

---

## 6. 风险与约束

1. **改动范围**：问题一需要动两处——`backend/internal/service/openai_gateway_forward.go`（B1 插一段 + B2 改三行，覆盖 `/v1/responses`）和 `backend/internal/service/openai_gateway_messages.go`（B1b 插一段，覆盖 `/v1/messages`，即 Claude Code 走的那条），外加 `openai_gateway_request_body.go` 里新增 `downgradeGPT61AnthropicBody` 工具函数；若采纳 B3，再在 `Forward()` 入口记 warn。问题二**不应**改 sub2api（属客户端配置）。问题三在定位到具体一跳之前**不要盲改**。
2. **回归重点**：`minimal → none` 是现有明确行为，被以下测试断言，改动后必须同步更新期望：
   - `F:\sub2api\backend\internal\service\openai_gateway_chat_completions_test.go:1265-1266`
   - `F:\sub2api\backend\internal\service\openai_gateway_request_body_reasoning_test.go:324,345`
   - `F:\sub2api\backend\internal\service\reasoning_effort_billing_test.go:242`
   - `F:\sub2api\backend\internal\service\openai_gpt56_max_test.go:78`
3. **不要动** `shouldPreserveOpenAIResponsesNoneReasoningEffort` 的 OAuth 分支语义——它存在是有原因的（Codex 0.149.0 用 catalog 的 `none` 表示"省略"，官方端点需要原样透传）。新的降级应该加在**它之后**按模型粒度决定，而不是拆掉 OAuth 判断。
4. **只读约定已解除**：上一轮排查全程只读，未修改任何生产代码。接手的 agent 可以开始改码，但建议**先做问题一（B1+B2），验证通过后再处理问题二/三**。
5. 工作区有大量未跟踪目录（`_build`、`_recon`、`_quarantine`、`docs/frontend-design/plaza-sync/`、`frontend/dist-preview/` 等），不要误删或误提交。

---

## 7. 建议执行顺序

```
Step 1  问题一 B1 + B1b + B2（后端降级，覆盖 /v1/responses 与 /v1/messages）→ go build → 补单测 → go test
Step 2  问题一 备选 A（DSH profile 去 off: null）作为客户端侧兜底，同时验证
Step 3  问题二（claude.exe 侧 CLAUDE_CODE_MODEL_CAPABILITIES）→ 实测选择器是否出现 Effort
Step 4  问题三 抓一次带图请求，看 ops 日志 body 是否含 input_image，再决定改哪
```

Step 1 和 Step 2 互补：即使只做 Step 2，也能立刻止血；但只有 Step 1 能保护所有客户端。

---

## 8. 关键代码位置速查表

### sub2api（问题一/三相关）
| 位置 | 作用 |
|------|------|
| `backend/internal/service/openai_gateway_forward.go:21` | `Forward()` —— openai 平台 `/v1/responses` 直通主入口 |
| `backend/internal/service/openai_gateway_messages.go:28` | `ForwardAsAnthropic()` —— `/v1/messages` 主入口（**Claude Code 走这条**）|
| `backend/internal/service/openai_gateway_messages.go:91-94` | `validateGPT61SolCompatRequest` 本地 400（B1b 要挡在它之前）|
| `backend/internal/service/openai_compat_model.go:127-138` | `openAICompatAnthropicReasoningEffort`（none 直接放行）|
| `backend/internal/service/openai_gateway_forward.go:27` | 唯一的 none 过滤器调用点 |
| `backend/internal/service/openai_gateway_forward.go:375` | `resolveOpenAIForwardMappedModels()` → upstreamModel |
| `backend/internal/service/openai_gateway_forward.go:400-403` | `minimal → none` 改写（**需要改成 `→ low`**） |
| `backend/internal/service/openai_gateway_request_body.go:65-80` | `shouldPreserveOpenAIResponsesNoneReasoningEffort`（OAuth → 保留 none） |
| `backend/internal/service/openai_gateway_request_body.go:85-110` | `filterOpenAIResponsesNoneReasoningEffortForAccount` |
| `backend/internal/service/openai_gateway_request_body.go:2566-2574` | `normalizeOpenAIReasoningEffortForModel` |
| `backend/internal/service/openai_gateway_request_body.go:2600-2621` | `validateGPT61SolCompatRequest`（**未挂 native responses**） |
| `backend/internal/pkg/openai/constants.go:221-255` | `IsGPT61SolModelSpelling` / `IsGPT61TerraModelSpelling` |
| `backend/internal/pkg/openai/constants.go:260-262` | `IsGPT61ModelSpelling`（B1 判定用） |
| `backend/internal/pkg/openai/constants.go:267-282` | `ValidateGPT61ReasoningEffort`（报错文案 `:272` / `:278`） |
| `backend/internal/pkg/openai/codex_gpt61_sol.json` | 官方目录（low..ultra，**无 none**）|
| `backend/internal/service/account_test_service.go:2775-2801` | `createOpenAITestPayload`（**不含 reasoning → 测试通过的原因**）|
| `backend/internal/handler/openai_gateway_handler.go:389, 797-804` | `Responses()` 入口与 `Forward` 调用处 |
| `backend/internal/handler/gateway_handler.go:1368-1387` | `writeModelsList`（挡位元数据只给 grok）|
| `backend/internal/service/openai_codex_model_metadata.go:438-442` | input_modalities 冲突覆盖（识图嫌疑点）|
| `backend/internal/service/openai_codex_models_service.go:804-818, 1368-1416` | 识图能力静态判定 |
| `backend/internal/pkg/apicompat/anthropic_to_responses.go:197-259, 431-440` | 图片转换 + `anthropicReasoningEffort`（`thinking.type=="disabled"` → `none`）|
| `backend/internal/service/openai_compat_model.go:127-138` | `openAICompatAnthropicReasoningEffort`（none 原样放行，B1b 之后才有意义）|

### DSH（问题一客户端侧）
| 位置 | 作用 |
|------|------|
| `F:\deepseek-harness\home\profiles\desktop\cordis.patch.yml:127-165` | gpt provider（`defaultInput: [text,image]`，模型均 `off: null`）|
| `...\dsh-llm-pi-ai\lib\index.js:567-590` | `resolveModelReasoning`（`off: null` → absent）|
| `...\dsh-llm-pi-ai\lib\index.js:687` | `input` 三级兜底 |
| `...\dsh-llm-pi-ai\lib\index.js:1674-1686` | `profileOptions`（off → undefined）|
| `...\@earendil-works\pi-ai\dist\api\openai-responses.js:248-266` | `buildParams` 补发 `effort:"none"`（**400 的直接来源**）|

### Claude Code（问题二）
| 位置 | 作用 |
|------|------|
| `C:\Users\Lenovo\AppData\Roaming\npm\node_modules\@anthropic-ai\claude-code\bin\claude.exe` @246956798 | `uw()` effort 控件总开关 |
| 同上（`H4o` / `rS` / `bvt`）| `CLAUDE_CODE_MODEL_CAPABILITIES` 解析 |
| 同上（`tK` / `Td` / `Ae` / `Pi` / `Ku`）| gateway 模式下兜底 false 的判定链 |
| 同上（`eir` / `Hvn`）| 会话内 latch：400 后永久隐藏挡位 |
| `C:\Users\Lenovo\.claude\settings.json:3-4` | `ANTHROPIC_AUTH_TOKEN=PROXY_MANAGED` / `ANTHROPIC_BASE_URL=http://127.0.0.1:15721` |
| `C:\Users\Lenovo\.cc-switch\live-state.json` | `claude.mode = "proxy"`、`proxy_route = da852415-...` |

---

## 9. 仍然悬空的问题（交接时需要一并跟进）

1. **问题三的真凶未定**：需要一次带图实测 + ops 日志对照，才能判断是上游不收图（换上游/换模型），还是 `input_modalities` 元数据被覆盖（改 sub2api）。
2. **`Du()` 的语义在 claude.exe 里有 6 个同名实现**，上一轮排查中曾误判过一次（记为 "firstParty|zL|gateway"，后被推翻）。如果后续要动 `ANTHROPIC_DEFAULT_*_SUPPORTED_CAPABILITIES` 这类 env（走 `nB()`，其首行是 `if(Du())return;`），**必须先精确定位对应作用域里的 `Du` 实现**，否则会得出相反结论。建议直接改用 `CLAUDE_CODE_MODEL_CAPABILITIES`（走 `H4o`，无该门控）绕开。
3. **Claude Code 版本漂移**：本机是 2.1.308，`C:\Users\Lenovo\.claude\projects` 里另有记录显示 `version:"2.1.309"`（claude-desktop 入口）。这些函数是压缩混淆后的产物，**升级后名字和偏移都会变**，改动前需重新核对。
4. **线上 sub2api 实例不在本机**，所有验证都需要在能访问 `https://api.zeroxcore.tech` 的环境里做；本机 `Invoke-WebRequest https://api.zeroxcore.tech/v1/models` 曾报"基础连接已经关闭"（TLS/代理问题），需要先解决网络。
5. **本机 15721 端口当前没有监听**（`Get-NetTCPConnection -State Listen` 查不到），cc-switch 代理没起。要验证问题二必须先启动 cc-switch。
6. **本轮未写任何代码**：只读排查（用户明确要求 m00172「只读检查」）。交接后由接手者实施。
7. **B1b 的插入点存在一个副作用需要实测确认**：`downgradeGPT61AnthropicBody` 会删掉 `thinking` 块。若上游/转换层依赖 `thinking` 的存在来决定是否输出 thinking 流事件，删掉后客户端可能不再显示"思考中"。**如果不希望删 thinking，替代做法是保留 `thinking` 但把 `budget_tokens` 之类置最小，并同时在 `output_config.effort` 写 `low`**——但需先确认 `AnthropicToResponses` 对 `thinking.type=enabled` 的处理（`anthropic_to_responses.go:431-440` 只看 `disabled` 与 `output_config.effort`，`enabled` 时走 `output_config.effort` 或默认 `medium`，会得到 `medium` 而非 `low`）。当前推荐"删 thinking + 显式 low"，语义最明确。
