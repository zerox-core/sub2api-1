# 发布：反重力 max_tokens 抬底 + 默认映射清理（2026-11-27）

- 发布窗口：2026-11-27 01:48 ~ 02:05 (+08)
- 提交：`c4ca0e65c` `fix(antigravity): stop tiny max_tokens from exhausting the account pool`
- 镜像：`sub2api-ag-quota:maxtokens-c4ca0e65c`
- 镜像 ID：`sha256:93e81948514684416a16f74c278e8060f65b5943ebe6d307b17897612d28d35d`
- 状态：**已上线，健康检查通过，端到端验证通过**

---

## 一、本次发布解决的两个问题

### 问题 1：WorkBuddy 极小 max_tokens 打爆整个分组（用户主诉）

WorkBuddy 探测时发 `max_tokens: 1/5/16`。sub2api 的 Antigravity Chat Completions 兼容层把该值**原样透传**，Gemini 思考模型把预算全花在 thoughts 上，正文为空 + `finishReason: MAX_TOKENS`。sub2api 判定为「空流」，同号重试 3 次 → `temp-unschedule` 20s（连续则 2m）→ 最后 `502 All available accounts exhausted`。

**实测复现（修复前）**：对 `gemini-3.8-flash` 发 `max_tokens: 1`，连续空流 → 两个账号相继进冷却 → 502。

### 问题 2：默认映射表产出的 404（会话中排查发现）

`DefaultAntigravityModelMapping` 含两个有毒条目：

```go
"gemini-3.7-flash": "gemini-3.7-flash"   // 整代退役，必然 404
"gemini-3.8-flash": "gemini-3.8-flash"   // 裸名自映射，抑制变体推导 → 404
```

前端建号时把整张表写进 `credentials.model_mapping`，一旦落库就被判为「用户意图」、跳过变体推导，裸名直接发上游 → 404。账号 66 就是这样坏掉的。

---

## 二、改动清单

### 2.1 max_tokens 抬底（`antigravity_gateway_compat.go`）

```go
const (
    antigravityCompatMaxTokens    = 64000
    antigravityCompatMinMaxTokens = 128   // 新增
)

func preserveChatCompletionTokenLimit(...) {
    ...
    if limit != nil && *limit > 0 {
        clamped := max(*limit, antigravityCompatMinMaxTokens)  // 新增下限
        claudeRequest.MaxTokens = min(clamped, antigravityCompatMaxTokens)
    }
}
```

与 `apicompat` 桥接层的 `minMaxOutputTokens = 128` 对齐。此前只有上限、没有下限。

### 2.2 空流判定豁免 MAX_TOKENS（`stream_transformer.go` + `antigravity_gateway_compat_stream.go`）

- `StreamingProcessor` 新增 `finishReason` 字段并记录上游最后一次结束原因
- 新增 `FinishReason()` / `StoppedOnTokenBudget()` 查询方法
- `finish()` 与 `handleAntigravityCompatEmptyStream()` 两处空流判定：若 `finishReason == MAX_TOKENS`，按**正常收尾**处理，不再换号/冷却
- 新增 `flushPendingEvents()`：把此前因「无语义内容」扣押的 `message_start` / `message_delta` / `message_stop` 放行，客户端才能拿到 `finish_reason`

**为什么必须 flush**：首次实现只改了判定、忘了放行缓冲事件，客户端收到的是 `finish_reason: "stop"` 的空回复——技术上不再 502，但语义仍是错的。测试暴露了这一点后修正。

### 2.3 默认映射清理（`domain/constants.go`）

- 删除 `gemini-3.7-flash` 整代 5 个键（上游整代退役，实测裸名与全部档位变体均 404）
- 删除 `gemini-3.8-flash` 裸名自映射（保留 4 个档位变体）

### 2.4 运行时注入调整（`service/account.go`）

- 移出 3.7 整代（退役模型不该注入成死候选）
- 加入四氢 5 个键（裸名 + 4 档位），裸名保留变体推导

---

## 三、验证

### 3.1 本地单元测试

| 测试 | 结果 |
|---|---|
| `TestPreserveChatCompletionTokenLimitClampsTinyValuesUp` | PASS（新增） |
| `TestPreserveChatCompletionTokenLimitCapsOversizedValues` | PASS（新增） |
| `TestAntigravityCompatTokenBudgetStopIsNotTreatedAsEmptyStream` | PASS（新增） |
| `TestAntigravityCompatRealEmptyStreamStillFailsOver` | PASS（新增，反向保护） |
| `TestAntigravityDefaultMapping_NoBareNameSelfMappingThatWould404` | PASS（新增） |
| `TestAntigravityRuntimePassthroughs_IncludeGemini38AndHydrogen` | PASS（新增） |
| `TestAntigravityRuntimePassthroughs_BareModelsStillResolveVariants` | PASS（新增） |
| `TestAntigravityCompatPreservesChatTokenLimit` | PASS（更新断言：8→128、13→128） |
| `go build ./...` / `GOOS=linux go build` | 通过 |
| `gofmt -l`（9 个改动文件） | 干净 |

### 3.2 生产端到端（部署后实测）

**WorkBuddy 场景（组 12，`gemini-3.8-flash`）**：

```
max_tokens=1   #1 http=200 3.76s  content="Hello! How can I help you toda..."
max_tokens=1   #2 http=200 3.41s  content="Hello! How can I help you toda..."
max_tokens=1   #3 http=200 2.83s  content="Hello! How can I help you toda..."
max_tokens=5   http=200
max_tokens=16  http=200
```

修复前该场景稳定复现 `502 All available accounts exhausted`。**现在全部 200 且有正文**。

`usage_logs` 记录（5 笔全部成功，无冷却）：

```
121632 | gemini-3.8-flash | gemini-3.8-flash-high | account 61 | out=57 | ttft=3640ms
121633 | gemini-3.8-flash | gemini-3.8-flash-high | account 61 | out=32 | ttft=3339ms
121634 | gemini-3.8-flash | gemini-3.8-flash-high | account 61 | out=66 | ttft=2664ms
121635 | gemini-3.8-flash | gemini-3.8-flash-high | account 61 | out=34 | ttft=3802ms
121636 | gemini-3.8-flash | gemini-3.8-flash-high | account 61 | out=55 | ttft=4417ms
```

**三协议回归**：

| 链路 | 结果 |
|---|---|
| `/v1/chat/completions` 3.8-flash max_tokens=512 | 200 |
| `/v1/chat/completions` 4-hydrogen max_tokens=256 | 200 |
| `/v1/messages` 3.8-flash（Claude 协议） | 200，`stop_reason: end_turn`，正确返回 PONG |
| `/v1/responses` deepseek-v4.1-flash | 200，`status: completed` |

**错误**：近 5 分钟 `ops_error_logs` **0 条**。

### 3.3 部署校验

```
IMAGE=sub2api-ag-quota:maxtokens-c4ca0e65c
STATUS=running
HEALTH=healthy
/health → HTTP 200

expected: sha256:93e81948514684416a16f74c278e8060f65b5943ebe6d307b17897612d28d35d
running : sha256:93e81948514684416a16f74c278e8060f65b5943ebe6d307b17897612d28d35d   ✅ 一致
```

---

## 四、备份与回滚

### 备份

| 项 | 位置 |
|---|---|
| 数据库全量 | 容器 `sub2api-postgres:/tmp/pre_deploy_20261127_015217.dump`（20.9MB） |
| compose | 宿主机 `~/sub2api/docker-compose.yml.bak_maxtokens_20261127T020125` |
| 上一版镜像 | `sub2api-ag-quota:account-quota-20261123_042023`（`eacf5d7b3a53`）仍在 |

### 回滚

```bash
cd ~/sub2api
cp docker-compose.yml.bak_maxtokens_20261127T020125 docker-compose.yml
sudo docker compose up -d sub2api
```

回滚后服务回到 `account-quota-20261123_042023`，WorkBuddy 的 502 会**重新出现**。

---

## 五、附带产生的数据库变更（本次会话前序，已生效）

本次发布不包含数据库改动，但同一会话中已单独完成、且与本次代码上线配套生效：

| 对象 | 变更 |
|---|---|
| 账号 61 | `model_mapping` 补 4 个 3.8 变体（35→39 键，裸名仍不落库以保留推导） |
| 账号 61 | 补四氢 5 键（10:35 完成，已验证 5/5 可用） |
| 账号 66 | 删除 `gemini-3.8-flash` 裸名自映射（66→65 键），当前 `schedulable=false` |
| 组 12 / 23 | 补 neon 官方定价（$3/$15/$0.15 per MTok） |

这些是纯配置改动，回滚代码不需要回滚它们。

---

## 六、遗留问题（未处理）

1. **`TestAntigravityGeneric429RequiresLimitEvidence` 失败**——既有基线问题，文件本次未改动，与发布无关。

2. **`TestConstants_值正确` 失败**（`oauth_test.go:697` UserAgent 不匹配）——既有基线问题。

3. **`TestResolveAccountStatsCost_Gemini36FlashTierUsesFallbackPricing` 失败**——测试名写 3.6，实际测 `gemini-4-hydrogen-low`，期望 9.15 但正确值为 9.075（`1.5+7.5+0.075`）。**是测试期望值写错了**，非代码 bug。本次未修。

4. **hydrogen 大上下文空流**——上游行为，本次未改。仍会在超大上下文（50 万 token）时偶发空流并触发同号重试。缓解方向：调整 `same_account_retry_max`，但会降低成功率，需权衡。

---

## 七、一句话总结

两项修复一起上线：`max_tokens` 现在有 128 的下限（此前只截上限），且上游因预算耗尽收尾时不再被误判为空流去冷却账号——WorkBuddy 的极小探测不会再打爆分组；同时默认映射表清掉了整代退役的 3.7 和会导致 404 的 3.8 裸名自映射，新导入的反重力账号不会再踩 66 那个坑。
