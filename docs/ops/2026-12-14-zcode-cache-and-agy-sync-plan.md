# Sub2API 运维与同步计划：ZCode 缓存补丁上线 & 后续 AGY/Gemini 号池同步清单

- **日期**：2026-12-14
- **适用环境**：`zeroxcore` 生产环境（`/home/ubuntu/sub2api`）
- **当前线上基线**：
  - 镜像：`sub2api-ag-quota:zcode-cache-88edfcc9b`
  - 分支 / 提交：`fix/zcode-prompt-cache` @ `88edfcc9b`（基于原生产提交 `c4ca0e65c`）
  - 回滚点：`/home/ubuntu/sub2api/docker-compose.yml.bak_zcode_cache_20261213`（原镜像 `sub2api-ag-quota:maxtokens-c4ca0e65c`）
  - 审计基准：`main` (`dce623494`) vs `upstream/main` (`v0.2.17`, `b0a02a330`，领先 81 个非合并提交)

---

## 一、本次已上线：ZCode / deepseek-harness Prompt Cache 修复（`88edfcc9b`）

### 根因
1. **ZCode `/v1/responses`（Codex OAuth 普通 HTTP SSE，非透传、非 compact、指纹 `off`/`device`）**
   - ZCode 只通过 HTTP Header 发送 `session_id`，未在 body 中传 `prompt_cache_key`。
   - `openai_gateway_forward.go` 出站前会无条件删除原始 `session_id` / `conversation_id`，且仅在 body 存在 `prompt_cache_key` 时重建，导致上游未收到任何缓存亲和键。
2. **deepseek-harness `/v1/chat/completions`**
   - `shouldAutoInjectPromptCacheKeyForCompat` 白名单仅覆盖 GPT-5 / Codex / GPT-6 / GPT-6.1-sol，漏掉了 `gpt-6.2-*` 与 `gpt-6.3-*`。

### 改动清单
- `backend/internal/service/openai_gateway_forward.go`：在账号身份隔离前，对普通 HTTP SSE `/v1/responses` 且 body 未传 `prompt_cache_key` 的请求，用 `explicitOpenAIHeaderSessionID(c)` 回填种子，完整复用账号/租户隔离与出站 header 重建逻辑；显式 body `prompt_cache_key` 仍保持最高优先级。
- `backend/internal/service/openai_compat_prompt_cache_key.go` & `openai_gateway_chat_completions.go`：新增 Chat Completions 专用白名单 `shouldAutoInjectPromptCacheKeyForChatCompletions`，精确补齐 `gpt-6.2`、`gpt-6.2-sol`、`gpt-6.2-astra`、`gpt-6.3`、`gpt-6.3-astra`，不改动 Messages 回放/续接共用判定。
- `backend/internal/service/openai_gpt61_reasoning_compat(.go/_test.go)`：从 `3c3a00700` 补齐原线上镜像携带但未入库 `c4ca0e65c` 的文件，确保分支可独立编译。
- `backend/internal/service/openai_zcode_prompt_cache_test.go`：新增单测；与既有身份隔离/指纹/Chat 缓存单测共 12 项全部通过（`go test -tags unit ./internal/service`）。

### 快速回滚命令（在 `zeroxcore` 执行）
```bash
cp /home/ubuntu/sub2api/docker-compose.yml.bak_zcode_cache_20261213 /home/ubuntu/sub2api/docker-compose.yml
cd /home/ubuntu/sub2api && sudo docker compose up -d sub2api
```

---

## 二、后续铺 AGY（Antigravity）/ Gemini 号池的同步计划

> **前提**：不做商业内购/在线支付，不用 `gpt-6.1-sol` 等旧模型，核心关注 **AGY/Gemini 号池稳定性、配额观测** 与 **Codex OAuth 基础护栏**。不建议全量硬合 `v0.2.17` 全部 81 个提交，建议基于当前稳定基线 `88edfcc9b` 按需 cherry-pick。

### 1. 优先合入：本地仓库已有、尚未上线的两个 AGY 利器
| 本地提交 | 所在分支 | 作用 |
|---|---|---|
| `eee4dcdcf` | `fix/capacity-shed-stream-accounting` | 后台展示 Antigravity 配额来源、按分组的配额桶、以及刷新失败原因（排查号池掉号/限流很直观） |
| `3c3a00700` | `feat/auto-pool-model-exclusion` | 支持账号级 `credentials.auto_exclude_models`（点名可用、但不被 `auto` 轮询抽中，适合高低价模型混挂） |

### 2. 推荐 cherry-pick：上游无冲突 / 低冲突高价值补丁（`main..upstream/main`）

#### A. AGY / Gemini 号池稳定性（核心）
| Commit | 价值 |
|---|---|
| `cfbbfd6b3` | Antigravity 图片模型限流隔离，防止生图 429 拖累同账号文本/代码额度进入冷却 |
| `feab6d80d` | Antigravity 保留 `tool_result` 图片、`functionCall`、`thoughtSignature` 及 `/v1beta` 兼容 |
| `89ad4c2ca` | Vertex / Gemini 429 退避与错误处理优化 |
| `20c4bf5ae` | 失效账号自动换号，减少号池假死 |
| `14cd58717` | 避免重复错误判定导致误冷却 |
| `64211de8d` | Gemini 思考档位（thinking effort）与流式思考摘要支持 |

#### B. Codex OAuth / Responses 护栏（顺带一起拿）
| Commit | 价值 |
|---|---|
| `16611a8ee` | Codex OAuth 多 workspace 导入隔离，防止后续加号互相覆盖 |
| `d19265ddb` | composite 路由 OAuth 凭据防串协议保护 |
| `983cf297d` `c15d858ec` `63800c50d` | Responses 结构化输入回退、语义保留与安全重试 |

### 3. 按需手工合并（与本地 `c4ca0e65c` 存在冲突，需人工处理）
| 上游 Commit | 适用场景 | 冲突与处理方式 |
|---|---|---|
| `373d43533` `c6c9935ae` | AGY 号池需要上线 **Gemini 4 Argon** 时才合 | 会改写默认模型映射；合并时必须保留本地的 `gemini-4-hydrogen` 与 Gemini 3.7/3.8 清理 |
| `9d3cc4507` | AGY 号池同时转发 **Claude 5.5** 时才合 | 只摘取 Claude 5.5 计费修复，**不要**引入其恢复的 Gemini 3.7 默认透传 |

### 4. 明确跳过（不需要同步）
- **EasyPay / 支付宝退款整组**（`1b92038ea`、`7c6f70680`、`44e35fbf8`、`83337a0c6`、`f37b69b77`）：无内购/支付需求。
- **GPT-6.1 Sol 计费/上下文**（`071858126`、`43768680d`）：旧模型不使用。
- **GPT-5.5 退役处理**（`26aab6dc0`、`86f844304`）：存在破坏性映射风险。
- **上游 `2a8cb088a`（可配置 `min_output_tokens`）**：上游的 `preserveChatCompletionTokenLimit` 仍会用原始请求值覆盖转换结果，不能替代本地 `c4ca0e65c` 的 `antigravityCompatMinMaxTokens` 与 `StoppedOnTokenBudget()` 空流保护。
- **Gemini 显式缓存整组**（`d5a802f84`、`26b31a83e`、`43a3c197c`、`05d7946af`、`f0ee427f0`）：改动面大，除非重度使用原生 Gemini 显式缓存 API，否则暂不合入。

---

## 三、执行建议顺序（后续启动 AGY 号池时）
1. 从 `fix/zcode-prompt-cache`（`88edfcc9b`）新建发布分支（如 `feat/agy-pool-sync`）。
2. 先 cherry-pick 本地 `eee4dcdcf`（如需要也合 `3c3a00700`）。
3. 再 cherry-pick 上表 **第 2 节 A + B 组**（共 11 个低冲突提交）。
4. 若需要 Gemini 4 Argon 或 Claude 5.5，再按第 3 节手工合并并复核 `account.go` 与 `antigravity_gateway_compat*.go`。
5. 跑 `go test -tags unit ./internal/service`，交叉编译 `linux/amd64` 二进制（`-tags embed`），按本次方式叠加构建新镜像并留好 `docker-compose.yml` 备份后发布。
