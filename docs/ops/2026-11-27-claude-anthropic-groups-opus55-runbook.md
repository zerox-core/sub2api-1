# Anthropic 分组 / `claude-opus-5-5` 运维手册（2026-11-27）

- 编写时间：2026-11-28 19:10 (+08)
- 覆盖范围：组 1「claude低价」、组 18「claude满血」、账号 27/28/29/63/64
- 生产镜像：`sub2api-ag-quota:maxtokens-c4ca0e65c`
- 配图/工作流客户端：WorkBuddy（`wb`）
- 本文所有结论均来自生产实测，非推断

---

## 零、快速排障索引

| 症状 | 先看 | 章节 |
|---|---|---|
| HTTP 200 但内容为空 / 非流式报 `502 Upstream stream ended without a response` | **SSE 事件序列是否完整** | §3.1 |
| 账号看起来能通，但流量总是走别的号 | 粘性会话把会话钉在死号上 | §3.2 |
| 明明改了配置，优先级/账号没变 | admin API 的 `group_ids` 不带 priority | §3.3 |
| `claude-opus-5-5 does not support forced tool_choice` | 模型硬约束 | §4.2 |
| `reasoning effort "none"` 被 400 | Opus 5.5 不支持关闭思考 | §4.2 |
| 开了利润控制后整组不可用 | 账号 `rate_multiplier` 没填真实上游成本 | §5 |

---

## 一、现状快照（2026-11-28 19:00）

### 1.1 两个分组

```
id=1   claude低价    platform=anthropic  rate_multiplier=0.50
       claude_code_only=false   model_allowlist.enabled=false
       profit_control_enabled=false

id=18  claude满血    platform=anthropic  rate_multiplier=1.08
       claude_code_only=false   model_allowlist.enabled=false
       profit_control_enabled=true  profit_min_margin=0.05  profit_safety_buffer=0.02
```

两组白名单都是 `enabled=false`，即**不拦截任何模型名**；`claude_code_only=false`，
所以 `/v1/chat/completions` 与 `/v1/responses` 不会被 403 拦截（这是 wb 接入的前提）。

### 1.2 组成员与优先级

| 组 | 优先级 | 账号 | 名称 | 上游倍率 | 账号 `rate_multiplier` |
|---|---|---|---|---|---|
| 18 | **1** | 63 | zyuou-Claude-cursor | **0.50** | 0.5 |
| 18 | 2 | 27 | zyuou-max满血 | 1.00 | 1.0 |
| 1 | **1** | 63 | zyuou-Claude-cursor | **0.50** | 0.5 |
| 1 | 2 | 5 / 31 | 生图原价 / 生歌配音 | — | 1.0 |

**排序意图**：63 的上游成本最低（0.5），两组都放 priority 1 优先命中；27（成本 1.0）
在组 18 作为兜底。

### 1.3 已判定死亡的账号（已摘出两组，`schedulable=false`）

| ID | 名称 | 上游 | 症状 | 判定依据 |
|---|---|---|---|---|
| 28 | wocnm-claude-cursor | wocnm.xyz | 3/3 HTTP 502 | 上游硬 502 |
| 29 | wocnm-krio反代 | wocnm.xyz | 3/3 HTTP 502，`error_message` 挂着「API Key 所属分组已停用」 | 上游硬 502 |
| 64 | zyuou-Claude-krio | api.zyuou.com | **HTTP 200 但 SSE 截断** | 见 §3.1 |

> 这三个账号仍保留在 `accounts` 表里（`status=active`），只是 `schedulable=false` 且已
> 移出组 1 / 组 18。**未软删**，方便后续修复后直接复用。

### 1.4 现存可用 Key

| Key ID | 名称 | 组 | 前缀 |
|---|---|---|---|
| 16 | 3 | 1 | `sk-ce60741dd` |
| 7 | claude | 18 | `sk-aa2f64442` |
| 35 | claude | 18 | `sk-65462e6ca` |

---

## 二、`claude-opus-5-5` 能力实测矩阵

全部在组 18 上实测通过（`/v1/messages`、`/v1/chat/completions`、`/v1/responses` 三条路径）：

| 能力 | 结果 | 备注 |
|---|---|---|
| 非流式对话 | ✅ 200 | — |
| 流式 SSE | ✅ 200 | 事件序列完整 |
| 5 档 effort（low/medium/high/xhigh/max） | ✅ 全通 | — |
| 工具调用（function_call） | ✅ 200 | 返回结构化 `function_call` |
| 工具结果回传（function_call_output） | ✅ 200 | 多轮正常 |
| 图片输入（`input_image` base64） | ✅ 200 | — |
| Responses 多轮签名思考回传 | ✅ 200 | 见 §2.1 |
| 强制 `tool_choice` | ❌ 400 | 见 §4.2 |
| `reasoning.effort = "none"` | ❌ 400 | 见 §4.2 |

### 2.1 为什么 wb 接入建议用 Responses 协议

`/v1/responses` 通道会把 Anthropic 的 signed thinking 封装进
`reasoning.encrypted_content`（前缀 `anthropic-thinking-v1:`），第 2 轮回传时能还原成
原始 thinking 块；`/v1/chat/completions` 通道不回传加密思考签名。

实测第二轮回传 output items 可正常接续，返回正确结果。

---

## 三、三个必须知道的坑

### 3.1 【最重要】HTTP 200 ≠ 账号健康，必须看 SSE 事件序列

**64 号是典型案例**：每次请求都返回 `HTTP 200`，但 SSE 只有 4 个事件就断：

```
event: message_start          ← 有
event: content_block_start    ← 有
event: content_block_delta    ← 有
event: content_block_stop     ← 有
（缺失 message_delta、message_stop）
```

sub2 对**非流式**请求会强制上游流式、再把 SSE 聚合回 JSON。拿不到终止帧就无法完成聚合，
于是报：

```
502 {"error":{"code":"server_error","message":"Upstream stream ended without response"}}
```

**判活方法**：统计 `message_start` / `message_stop` / `message_delta` 三个事件是否齐全，
而不是看 HTTP 状态码。

```
完整流判定：event: message_start  AND  event: message_delta  AND  event: message_stop 存在
```

实测数据（每次 4~10 次采样）：

| 账号 | 完整流 | 截断 | 错误 | 结论 |
|---|---|---|---|---|
| 27 | 4/4 | 0 | 0 | ✅ HEALTHY |
| 63 | 4/4 | 0 | 0 | ✅ HEALTHY |
| 64 | **0** | **4/4** | 0 | ❌ DEAD-TRUNC |
| 28 | 0 | 0 | 4/4 | ❌ DEAD |
| 29 | 0 | 0 | 4/4 | ❌ DEAD |

> **教训**：本轮排查中多次因为只看 HTTP 200 而得出相反结论（先判 63 死、64 活，
> 后又反过来）。**账号判定必须基于 SSE 完整性 + 多次采样**，单次探测不足以下结论。

### 3.2 粘性会话会把整个会话钉在死号上

sub2 的粘性会话 key 格式：

```
sticky_session:{groupID}:{sessionHash}
```

`sessionHash` 默认从「首条用户消息 + system 前缀 + 客户端 IP/UA/APIKeyID」推导（见
`GatewayService.GenerateSessionHash`，`gateway_service.go` 约 900 行）。**同一段对话的
hash 全程不变**，这是为了让上游 prompt cache 生效。

副作用：会话一旦绑到某个账号，即使该账号随后变坏，后续请求仍会先打它。

日志形态：

```
sticky.scheduler_entry  sticky_account_id: 29, sticky_source: "cache", excluded_count: 1
```

`excluded_count: 1` 表示死号被排除、正在重新选号——但这**多了一次无效往返**，
并且如果 failover 落到另一个坏号（如 64 的截断流），请求就会挂到超时。

**清理方法**（改了账号池之后必做）：

```bash
# 列出某分组的全部粘性绑定
docker exec sub2api-redis redis-cli --no-auth-warning KEYS "sticky_session:18:*"

# 批量删除（分组 1 和 18）
docker exec sub2api-redis redis-cli --no-auth-warning DEL $(...)
```

> `sub2api-redis` 未设密码，不要用 `-a`，否则会报 `AUTH called without any password configured`。

### 3.3 admin API 的 `group_ids` 不携带 priority

`PUT /api/v1/admin/accounts/:id` 的 body 只接受 `{"group_ids": [18, 1]}`，**没有 priority 字段**。

服务端 `BindGroups`（`account_repo.go:1931`）的实现是：

```go
for i, groupID := range groupIDs {
    txClient.AccountGroup.Create().
        SetAccountID(accountID).
        SetGroupID(groupID).
        SetPriority(i + 1),   // ← 按数组下标赋 1,2,3...
}
```

关键问题：`i+1` 是**以单个账号的 group_ids 数组为维度**的。所以：

- 账号 63 传 `[18, 1]` → 在组 18 里 priority=1，组 1 里 priority=2
- 账号 27 传 `[18]` → 在组 18 里 priority=**1**（撞车）

两个账号各自提交时都会把自己设为 1，**跨账号必然重复**，无法区分先后。

**正确做法**：直接改 `account_groups.priority`，再插 outbox 事件触发调度器重建。

```sql
UPDATE account_groups SET priority=1 WHERE group_id=18 AND account_id=63;
UPDATE account_groups SET priority=2 WHERE group_id=18 AND account_id=27;
INSERT INTO scheduler_outbox (event_type, account_id, group_id, payload)
VALUES ('account_groups_changed', 63, 18, NULL);
```

排序语义：`account_groups.priority ASC, accounts.priority ASC`（小者优先）。

---

## 四、上游硬约束（不是 sub2 的问题）

### 4.1 `claude-opus-5-5` 必须开启 adaptive thinking

不允许 `thinking.type` 为 `disabled` 或 `enabled`；只接受**省略**或 `adaptive`。

### 4.2 两条会直接 400 的路径

| 请求特征 | 上游返回 |
|---|---|
| `tool_choice: "required"` 或 `{"type":"function","name":...}` | `claude-opus-5-5 does not support forced tool_choice; use auto or none` |
| `reasoning.effort: "none"` | `claude-opus-5-5 does not support reasoning effort "none"; use low, medium, high, xhigh or max` |

sub2 侧在 `gateway_request.go:578` 的 `validateClaude55Request` 会提前拦截并返回 400，
不会打到上游。

**因此**：客户端（wb）配置里必须设 `reasoning.canDisableThinking: false`，否则用户
一关思考就会失败。

### 4.3 effort 只有 5 档

`low / medium / high / xhigh / max`。注意 wb 的兼容层在**没有配 `thinkingLevelMap`** 时
会把 `xhigh`/`max` 折叠成 `high`（`LegacyXhighFallbackRule`），所以必须显式配映射，
否则用户选「最高档」实际发出去是 high。

---

## 五、利润控制（profit control）的用法与陷阱

### 5.1 判定公式

```
threshold = D × (1 − profit_min_margin − profit_safety_buffer)
通过条件： account.rate_multiplier <= threshold
```

其中 `D` = 分组的 `rate_multiplier`（下游售价），**`account.rate_multiplier` 被当作上游成本**。

平台支持：`openai / anthropic / gemini / grok / antigravity`（`group.go:463`）。

### 5.2 【必读】必须先填真实的账号倍率

生产环境这五个 Claude 账号的 `rate_multiplier` 原本**全是 1.0**（默认值），与真实上游
成本不符。直接开利润控制的结果：

| 组 | 售价 D | 阈值（margin=0.05） | 账号 63 实际成本 0.5 | 判定 |
|---|---|---|---|---|
| 1 | 0.50 | 0.425 | 0.5 | ❌ **VETO，整组不可用** |
| 18 | 1.08 | 0.918 | 0.5 | ✅ PASS |

所以本轮先做了配套修正：

| 账号 | 真实上游倍率 | 修正后 `rate_multiplier` |
|---|---|---|
| 63 | 0.50 | 0.5 |
| 27 | 1.00 | 1.0（原本就是） |

**自建号池时，每个账号必须按实际采购成本填 `rate_multiplier`。**

### 5.3 组 1 为什么没开

组 1 售价 0.5、上游成本 0.5，**零毛利**。任何 `margin > 0` 都会让阈值 < 0.5，
把唯一的 Claude 账号否决掉。所以按原样保留 `profit_control_enabled=false`。

预演数据：

| 参数 | 阈值 | 63(0.5) | 27(1.0) |
|---|---|---|---|
| margin=0.05, buffer=0.02 | 0.465 | VETO | VETO |
| margin=0.10, buffer=0.05 | 0.425 | VETO | VETO |
| margin=0.0, buffer=0.05 | 0.475 | VETO | VETO |

**结论：零毛利的分组不能开利润控制，只能靠调价或换更便宜的上游。**

---

## 六、WorkBuddy（wb）接入配置

### 6.1 推荐配置（组 18，`claude-opus-5-5`）

写入 `C:\Users\Lenovo\.workbuddy\models.json`：

```json
{
  "id": "claude-opus-5-5",
  "name": "claude-opus-5-5 (满血)",
  "vendor": "Custom",
  "api": "openai-responses",
  "url": "https://api.zeroxcore.tech/v1",
  "apiKey": "<组 18 的 Key>",
  "maxInputTokens": 200000,
  "maxOutputTokens": 64000,
  "supportsToolCall": true,
  "supportsImages": true,
  "supportsReasoning": true,
  "useCustomProtocol": false,
  "thinkingLevelMap": {
    "off": null,
    "low": "low",
    "medium": "medium",
    "high": "high",
    "xhigh": "xhigh",
    "max": "max"
  },
  "reasoning": {
    "canDisableThinking": false,
    "defaultEffort": "medium",
    "supportedEfforts": ["low", "medium", "high", "xhigh", "max"]
  }
}
```

### 6.2 每个字段为什么必须这么写

| 字段 | 原因 |
|---|---|
| `api: "openai-responses"` | wb 只会实例化 OpenAI SDK 的两种模型之一；只有这个值会走 `/v1/responses`，从而保留签名思考链 |
| `useCustomProtocol: false` | 该字段真实语义是「URL 透传不补全」，**不是**启用 Anthropic 协议。设 true 会拼错路径 |
| `thinkingLevelMap` | 不配的话 wb 会把 `xhigh`/`max` 折叠成 `high`（见 §4.3） |
| `canDisableThinking: false` | 防止用户关思考导致上游 400（见 §4.2） |
| `maxInputTokens` / `maxOutputTokens` | wb 内置模型目录里没有 `claude-opus-5-5`，不填会告警且压缩预算不准 |

### 6.3 wb 不支持的

- **不支持直连 Anthropic `/v1/messages`**：wb 底层只有 OpenAI Chat Completions 与
  Responses 两套实现，没有 Anthropic Messages 适配器。必须靠 sub2 做协议转换。

---

## 七、本次变更记录（2026-11-27）

### 7.1 已执行的变更

| 动作 | 对象 | 说明 |
|---|---|---|
| 摘除死号 | 28 / 29 / 64 | 移出组 1、组 18，`schedulable=false` |
| 保留可用号 | 27 / 63 | 63 恢复 `schedulable=true` |
| 修正账号倍率 | 63 → 0.5；27 → 1.0 | 供利润控制使用 |
| 优先级调整 | 组 18：63=1, 27=2；组 1：63=1 | 让低成本账号优先 |
| 开启利润控制 | 组 18 | margin=0.05, buffer=0.02 |
| 清理粘性缓存 | 组 1、组 18 | 共删除 20+ 条 `sticky_session:*` |

### 7.2 备份文件

| 文件 | 内容 |
|---|---|
| `backup-groups-1-18-accounts-schedulable-20261127.json` | 首次改可调度性前快照 |
| `backup-groups-1-18-before-dead-removal-20261127.json` | 摘死号前 `account_groups` 快照 |
| `backup-groups-1-18-priority-profit-20261127.json` | 改优先级/利润控制前快照 |

### 7.3 回滚方法

**恢复某个死号**：

```sql
-- 1. 恢复可调度
UPDATE accounts SET schedulable=true WHERE id=64;
-- 2. 重新绑定分组
INSERT INTO account_groups (account_id, group_id, priority, created_at)
VALUES (64, 18, 2, NOW()) ON CONFLICT DO NOTHING;
-- 3. 触发调度器重建
INSERT INTO scheduler_outbox (event_type, account_id, group_id, payload)
VALUES ('account_groups_changed', 64, 18, NULL);
-- 4. 清粘性缓存
```

**关闭利润控制**：`PUT /api/v1/admin/groups/18 {"profit_control_enabled": false}`

### 7.4 验证结果

| 项 | 结果 |
|---|---|
| 组 18 端到端 | **6/6 全 200**，1.5~2.9s |
| 组 1 端到端 | **4/4 全 200**，1.7~2.7s |
| 近 24h `ops_error_logs` | **0 条** |
| 配置持久化 | 20 小时后复查，字段无回弹 |

---

## 八、自建号池时的检查清单

搭新上游账号时，按这个顺序验证：

1. **模型清单**：`GET {base_url}/v1/models`，确认目标模型在列表里。
   > 案例：63 号只有 5 个模型，`claude-opus-5-5` 虽然列出但调用报
   > `400 unknown provider for model claude-opus-5.5`——**列表里有不等于可用**。
2. **单次调用**：`POST /v1/messages`，`stream=true`，确认 HTTP 200 且**有文本输出**。
3. **SSE 完整性**：确认 `message_start` / `message_delta` / `message_stop` 三个事件齐全
   （§3.1）。**这一步不能省。**
4. **多次采样**：至少 4~6 次，区分「真死」和「临时抖动」。
   > 案例：63 号曾在 10 分钟内从「7/8 正常」变成「3/3 全 400」再变回「4/4 正常」。
5. **报价核对**：`GET {base_url}/v1/sub2api/billing` 读 `effective_rate_multiplier`，
   填进账号的 `rate_multiplier`（§5.2）。
6. **加组前**：确认分组 `claude_code_only=false`、白名单 `enabled=false`（或把模型加进白名单）。
7. **加组后**：清 `sticky_session:{groupID}:*` 缓存。
8. **验证**：通过分组 Key 走 `/v1/responses` 打一次，确认落到预期账号
   （查 `usage_logs` 的 `account_id`）。

---

## 九、待办

- [ ] 组 1 零毛利（售价 0.5 = 上游 0.5），需调价或换更低成本上游
- [ ] 两组 Claude 池实际只有 63 一个稳定号（27 仅在组 18 兜底），单点风险
- [ ] 28 / 29（wocnm.xyz）整条通道 502，需核实上游账号状态
- [ ] 64 的 SSE 截断问题需联系 zyuou 侧排查
