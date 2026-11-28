# 交接文档：反重力（Antigravity）分组在 wb 中不可用 —— 排查、修复与收尾

- 交接时间：2026-11-28 19:20 (+08)
- 窗口期：2026-11-26 23:59 ~ 2026-11-28 19:20（约 43.5 小时）
- 分支：`fix/capacity-shed-stream-accounting`（比 `origin` 领先 5 个提交，**尚未 push / 未开 PR**）
- 生产镜像：`sub2api-ag-quota:maxtokens-c4ca0e65c`（Up 41 小时，healthy，RestartCount=0）

---

## 一、一句话结论

用户主诉「反重力分组在 wb 里用不了」**不是分组坏了，也不是账号坏了**。根因是 wb（WorkBuddy）连通性探测会发极小的 `max_tokens`（1/5/16），sub2api 的 Antigravity Chat Completions 兼容层把该值**原样透传给 Gemini**；思考模型把预算全花在思考上，正文为空且 `finishReason=MAX_TOKENS`，被判定为「空流」→ 同账号重试 3 次 → 账号临时冷却（20s，连续则 2m）→ 最后整组返回 `502 All available accounts exhausted`。

修复分两层（代码已上线）：**抬底 `max_tokens` 到 128** + **`MAX_TOKENS` 收尾不再算空流**。

---

## 二、用户可见症状（截图对应）

截图三条为同一用户（`api_key_id=75`，分组 12「反重力」）的连续失败：

| 时间 | 模型 | 状态 | 报错 |
|---|---|---|---|
| 11-26 23:49:42 | gemini-3.8-flash | 499 | Client disconnected before upstream response |
| 11-26 23:50:06 | gemini-3.8-flash | 502 | All available accounts exhausted |
| 11-26 23:50:39 | gemini-3.8-flash-medium | 502 | All available accounts exhausted |

同一客户端（`user_agent=node`）在 23:46:19 / 23:47:13 用同样的小 `max_tokens` 打组 16 的 `gpt-6.2-astra` / `gpt-6.2-sol` 却全部 200 —— 说明**不是客户端坏，是 Antigravity 兼容链路特有**。

---

## 三、诊断证据链

### 3.1 生产流水（`ops_error_logs` 6817–6819）

请求体只有 **113 / 120 字节**，对应 `{"model":...,"messages":[{"role":"user","content":"hi"}],"max_tokens":5-ish,"stream":true}` 量级；日志里连续出现：

```
Empty Antigravity compatibility stream, triggering failover
gateway.failover_same_account_retry  account_id=61  same_account_retry_count=1..3
[handler] temp_unscheduled account=61 reason="empty stream response (auto temp-unschedule 20s)"
gateway.failover_switch_account  account_id=61 → 52
... 账号 52 同样连续空流 → 502
```

### 3.2 网关复现（生产容器内 curl）

| 请求 | 修复前 |
|---|---|
| `/v1/chat/completions` `gemini-3.8-flash` `max_tokens=1` | 超时/`502 All available accounts exhausted` |
| 同上 `max_tokens=5` / `16` | 间歇 200、间歇 502（取决于账号是否已被冷却） |
| 同上不带 `max_tokens` 或 `max_tokens ≥ 128` | **稳定 200** |

### 3.3 绕过 sub2api 直连上游（决定性证据）

对 `daily-cloudcode-pa.googleapis.com/v1internal:streamGenerateContent?alt=sse` 做矩阵探测：

| maxOutputTokens | 上游返回 |
|---|---|
| 1 / 5 / 16 | `parts` 只有空文本 + `thoughtSignature`，`finishReason: MAX_TOKENS`，`thoughtsTokenCount>0`，**无正文** |
| 32 / 64 | 部分模型开始有正文，仍可能 `MAX_TOKENS` |
| **128** | 全系稳定有正文 |

结论：**上游行为本身正常，是 sub2api 把「预算耗尽」误判成「空流」并惩罚账号。**

### 3.4 代码定位

- `backend/internal/service/antigravity_gateway_compat.go` 的 `preserveChatCompletionTokenLimit()` 只截上限 64000，**没有下限**，把 `apicompat` 桥接层已抬到 128 的值又覆盖回原值。
- `antigravity_gateway_compat_stream.go` 的 `hasMeaningfulData()` 只认 text/thinking/tool_use，空正文即判空流 → 触发 `tempUnscheduleEmptyResponse`。

---

## 四、修复内容（已上线）

### 4.1 两层防御

1. **抬底**：新增 `antigravityCompatMinMaxTokens = 128`，与 `apicompat.minMaxOutputTokens` 对齐，`max_tokens`/`max_completion_tokens` 正数一律夹到 `[128, 64000]`。
2. **不惩罚账号**：`StreamingProcessor` 记录最后一次 `finishReason`；`finish()` 与 `handleAntigravityCompatEmptyStream()` 遇 `MAX_TOKENS` 按正常收尾，并 `flushPendingEvents()` 让客户端拿到 `finish_reason=length`（Chat）/ `incomplete_details.reason=max_output_tokens`（Responses）。

**反向保护**：无 `MAX_TOKENS` 的真正空流仍换号，有测试锁定，冷却保护未被削弱。

### 4.2 顺带修掉的两个隐患（同一提交）

- `DefaultAntigravityModelMapping` 删除 `gemini-3.7-flash`（整代上游退役）与 `gemini-3.8-flash` 裸名自映射（抑制变体推导 → 404）。
- 运行时注入列表移出 3.7 整代、补入四氢 5 键（裸名保留推导）。

---

## 五、本窗口提交清单

| 提交 | 时间 | 内容 | 文件数 |
|---|---|---|---|
| `c4ca0e65c` | 11-27 01:48 | `fix(antigravity): stop tiny max_tokens from exhausting the account pool` —— 核心修复 + 默认映射清理 | 8 |
| `bdea402d1` | 11-28 19:07 | `docs(ops): add antigravity/copilot runbook and handoff notes` —— 运维手册 + 上线记录 + 交接 | 5 |
| `eee4dcdcf` | 11-28 19:15 | `feat(antigravity): surface quota source, per-group buckets, and refresh failures` —— 配额 UI 收尾 | 4 |
| `bf87cffad` | 11-28 19:17 | `docs(ops): add Anthropic group runbook and rollback points` —— Claude 侧手册 + 恢复点 | 4 |
| 本文档 | 11-28 19:22 | `docs(ops): hand off the max_tokens/empty-stream window`（自身提交，哈希见 `git log --oneline -1`） | 1 |

### 5.1 关于 `eee4dcdcf`（本次窗口补提交）

此前工作区里躺着 4 个未提交的配额相关文件，本次核对后提交（原本是半成品）：

- 后端 `antigravity_quota.go`：配额查询端点改走 `resolveAntigravityForwardBaseURL()`（付费号与网关转发同源），并在快照里暴露 `source`；分组键从「display_name 含 gemini」改为按稳定显示名精确分类，**Gemini 4 Argon 单独成 `argon` 桶**，不再被并进 Gemini 或被误报为第三方。
- 前端 `AntigravityQuotaCell.vue`：拉取失败时不再空白，改为显示「额度未知 / 额度刷新失败·旧数据」并保留上次快照；桶 key 改为 `(display_name, bucket_id, window)` 去重；加并发刷新保护。
- 新增 `AntigravityQuotaCell.spec.ts`（2 个用例）。

**验证**：`go build ./...` 通过；`npx vitest run src/components/account/AntigravityQuotaCell.spec.ts` 2 passed；`gofmt -l` 干净。

> 该提交**尚未部署**。当前生产镜像仍是 `maxtokens-c4ca0e65c`，不包含配额 UI 这些改动。

---

## 六、验证结果

### 6.1 本地

| 项 | 结果 |
|---|---|
| `go build ./...` | 通过 |
| `GOOS=linux GOARCH=amd64 go build ./cmd/server` | 通过 |
| `go test -tags unit ./internal/service -run "TestAntigravityCompat\|TestPreserveChatCompletionTokenLimit"` | PASS |
| 新增 `AntigravityQuotaCell.spec.ts` | 2 passed |
| `gofmt -l`（改动文件） | 干净 |

### 6.2 生产端到端（部署后实测）

```
max_tokens=1  #1 200 3.76s "Hello! How can I help you toda..."
max_tokens=1  #2 200 3.41s
max_tokens=1  #3 200 2.83s
max_tokens=5  200
max_tokens=16 200
```

修复前同一场景稳定 502。三协议回归（`/v1/chat/completions`、`/v1/messages`、`/v1/responses`）均 200。

### 6.3 当前生产快照（2026-11-28 19:05–19:20 实测）

```
docker ps : sub2api  sub2api-ag-quota:maxtokens-c4ca0e65c  Up 41 hours (healthy)
inspect   : RestartCount=0  Health=healthy
/health   : 200
```

可调度账号 22 个（openai 16 / anthropic 2 / antigravity 2 / grok 2）。
反重力侧：52「大号」、61「google小号」为 `schedulable=true`；34（TOS 403）、66（Free 号 403）已关闭。

近 32 小时：请求 1,015 次（openai 958 / anthropic 48 / antigravity 10），antigravity 错误 10 条，其中 6 条是 11-27 22:36–22:41 的 `429 Resource has been exhausted`（上游配额，非本次 bug），其余为已恢复的 200 记录。

---

## 七、今天的现场异常（不是回归，需知晓）

19:02–19:09 有两次 `/v1/responses` 大上下文请求（`gemini-4-hydrogen`，请求体 **2.59 MB**）出现连续空流：

```
19:02:37 → 19:03:42  账号 61 三连空流 → temp_unschedule 20s
19:04:22 → 19:05:29  账号 52 三连空流 → temp_unschedule 20s
19:06:57 → 19:08:04  账号 61 再次三连 → temp_unschedule 2m
最终：19:05:30 与 19:09:20 均返回 200（延迟 213s / 164s）
```

**这是已知遗留项「hydrogen 大上下文空流」（上游行为）**，不是 max_tokens 修复回归 —— 本次修复只处理「预算耗尽被误判」这一路径，大上下文的真空白仍按原逻辑重试。特征：请求体 MB 级、最终可能成功但耗时 2–4 分钟。

次数统计：`ops_error_logs 6931` 仅 1 条落地（200 + recovered），其余重试未单独留档。

---

## 八、遗留问题与待办

| # | 项 | 状态 | 建议 |
|---|---|---|---|
| 1 | 5 个提交未 push、未开 PR | 待办 | `git push -u origin fix/capacity-shed-stream-accounting` 后开 PR |
| 2 | 配额 UI 改动（`eee4dcdcf`）未部署 | 待办 | 需要时按既有流程构建镜像并替换容器 |
| 3 | hydrogen 大上下文空流 | 未处理 | 上游行为；可考虑调 `same_account_retry_max`，但会拉低成功率，需权衡 |
| 4 | `unsupported_models` 记账污染 | 未修 | 本地白名单拒绝被记成「上游 404」，反向排除账号；需在写入侧区分 `reason` |
| 5 | 既有基线测试失败 | 未修 | `TestAntigravityGeneric429RequiresLimitEvidence`、`TestConstants_值正确`（UA 不匹配）、`TestResolveAccountStatsCost_Gemini36FlashTierUsesFallbackPricing`（期望值写错，应为 9.075）。均与本次改动无关 |
| 6 | 不带 `-tags unit` 跑 `./internal/service` 无法编译 | 既有 | `notification_email_service_test.go:313` 引用未定义的 `emailCacheStub`（该 stub 定义在 `//go:build unit` 文件里）。跑该包测试请带 `-tags unit` |
| 7 | `/tmp` 下的配置备份会过期 | 待办 | 建议转存到 `~/sub2api/backup/` |
| 8 | 仓库 GC 告警 | 提示 | `git` 反复提示 unreachable loose objects，可择机 `git prune` |

---

## 九、相关文档索引

| 文件 | 内容 |
|---|---|
| `HANDOFF-2026-11-28-antigravity-copilot.md` | 本窗口前半段交接（含 Copilot 慢节点、组 14 白名单收敛） |
| `DEPLOY-MAXTOKENS-2026-11-27.md` | `c4ca0e65c` 上线记录、镜像 ID、回滚步骤 |
| `docs/ops/2026-11-27-antigravity-copilot-runbook.md` | 反重力/Copilot 运维手册（症状索引、逐症状 SQL、验证用例集） |
| `docs/ops/2026-11-27-claude-anthropic-groups-opus55-runbook.md` | Anthropic 分组 / `claude-opus-5-5` 手册 |
| `GV61-HYDROGEN-2026-11-26.md` | 账号 61 四氢接入记录 |
| `SUB2-UPSTREAM-VERIFY-2026-11-26.md` | 上游能力独立复核 |

---

## 十、回滚

### 10.1 代码 / 镜像

```bash
ssh zeroxcore
cd ~/sub2api
cp docker-compose.yml.bak_maxtokens_20261127T020125 docker-compose.yml
sudo docker compose up -d sub2api
```

回滚后 wb 的 502 会**重新出现**（`max_tokens=1` 场景）。

上一版镜像：`sub2api-ag-quota:account-quota-20261123_042023`

### 10.2 数据库全量

在容器内：`/tmp/pre_deploy_20261127_015217.dump`（20.9 MB）

```bash
sudo docker exec -i sub2api-postgres pg_restore -U sub2api -d sub2api -c \
  /tmp/pre_deploy_20261127_015217.dump
```

### 10.3 配置项

本次窗口未新增数据库改动（配置变更均在前半段完成，见 `HANDOFF-2026-11-28-antigravity-copilot.md` 第四节）。回滚代码不需要回滚配置。

---

## 十一、接手动作建议（按优先级）

1. **push + 开 PR**（5 个提交已在本地，origin 落后）
2. 决定配额 UI 是否值得单独发一版（纯展示层，风险低）
3. 若再做反重力排障，**先看 `docs/ops/2026-11-27-antigravity-copilot-runbook.md` 的排障索引**，不要重复本轮诊断
4. 遇到 `502 All available accounts exhausted`：先查 `accounts.temp_unschedulable_until`，再看是否 MB 级请求体（大上下文空流）

---

## 十二、错误记录（避免重复）

1. 起初把「反重力分组不可用」当作分组/账号配置问题排查，实际**分组与账号都正常**，方向一度偏了约 20 分钟。教训：**先看请求体大小和 `max_tokens`，再看配置**。
2. 用 PowerShell heredoc 传多行脚本到远端时，`<<'PY'` 结尾标记被吞，多次出现 `NameError: name 'PY' is not defined`（脚本主体已执行成功，只是收尾报错）。远端执行建议用 `bash -s` 直接从 stdin 读，或写临时脚本文件。
3. `git commit -F` 用 `Out-File -Encoding utf8` 生成的提交信息带 **BOM**，导致 subject 首字符变成 `?feat(...)`；已用 `--amend` + 无 BOM 文件修正。
