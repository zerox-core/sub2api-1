# 反重力 / Copilot 渠道运维手册（2026-11-27）

- 编写时间：2026-11-27 17:20 (+08)
- 覆盖范围：组 12 / 14 / 23 / 29 / 46、账号 34/45/46/52/61/66
- 生产镜像：`sub2api-ag-quota:maxtokens-c4ca0e65c`
- 本文所有数据均来自生产实测，非推断

---

## 零、快速排障索引

| 症状 | 先看 | 章节 |
|---|---|---|
| `502 All available accounts exhausted` | 账号是否被冷却 | §4.1 |
| `503 no available accounts` | mapping 是否能力不齐 | §4.2 |
| `404 Requested entity was not found` | 裸名自映射 | §4.3 |
| 慢（100 秒级） | 是否落到慢节点 | §4.4 |
| 模型 `not available for this group` | 白名单 | §4.5 |
| 改完配置没生效 | 缓存未失效 | §3 |

---

## 一、现状快照（2026-11-27 17:20）

### 1.1 组 14「国模免费快快的薅羊毛」

```
id=14  platform=openai  rate_multiplier=1.0
白名单: ["auto::rr","auto","copilot","copilot::rr","aistudio","aistudio::rr"]   (6 条)
账号  : 45 Copilot直连、46 谷歌AIStudio直连
```

白名单从 **153 条收敛到 6 条**，删掉的 147 条全部是「白名单写着但组内无账号能提供」的孤儿。

客户端可见模型只有 3 个：`copilot`、`aistudio`、`auto`。

> `auto::rr` / `copilot::rr` / `aistudio::rr` 是**策略哨兵**，不是客户端模型名。
> 客户端直接请求它们会得到 `404 model_not_found`，这是设计行为，不是故障。

### 1.2 账号 45「Copilot直连」

```
mapping:
  copilot       → gpt-4o-2024-11-20
  gpt-4o-merged → gpt-4o-2024-11-20
```

**已摘除 `gpt-4.1`（慢节点）和 `gpt-4-merged`。** 详见 §5.1。

### 1.3 反重力账号

**可调度（参与服务）**：

| ID | 名称 | 说明 |
|---|---|---|
| 52 | 大号 | 正常 |
| 61 | google小号 | 正常，mapping 39 键（详见 §1.4） |

**不可调度（不参与服务）**：

| ID | 名称 | 原因 |
|---|---|---|
| 34 | 反重力-hayesshermeka | TOS 封禁，测试 403 |
| 66 | 小小怪 | Free 号，`antigravity-quota` 查询 403，已手动关闭 |

**历史遗留（已软删，仅排查时注意，不影响服务）**：

| ID | 名称 | 状态 |
|---|---|---|
| 51 | 虾兵 | `status=error`，`deleted_at=2026-10-23` |
| 59 | geminizy | `deleted_at=2026-10-29` |

> 51 / 59 的 `model_mapping` 里仍有 `gemini-3.6/3.7/3.8-flash` 裸名自映射等历史脏数据。
> 它们已不在任何分组、不参与调度，**不需要清理**；但查裸名问题时会把它们扫出来，别被误导。

### 1.4 账号 61「google小号」

```
mapping 总键数 : 39
含 hydrogen    : 6 个（裸名 + low/medium/high/xhigh/sonar）
含 3.8 变体    : 4 个（high/low/medium/tiered）
含 3.8 裸名    : 0 个  ← 必须为 0，见 §4.3
```

### 1.5 Gemini 4 定价（组 12 / 23 / 29 / 46）

| 模型 | 输入 /MTok | 输出 /MTok | 缓存读 /MTok | 状态 |
|---|---|---|---|---|
| hydrogen | 1.5e-6 | 7.5e-6 | 0.075e-6 | 12/23/46 有显式配置，29 走代码兜底 |
| neon | 3e-6 | 15e-6 | 0.15e-6 | 仅 12/23 有显式配置，其余走兜底 |

与 Google 官方价一致（litellm / Vertex / Copilot / OpenRouter 四源交叉验证）。

---

## 二、核心机制（改配置前必读）

### 2.1 裸名 vs 变体

Antigravity 上游目录**只有带后缀的变体**（`gemini-3.8-flash-high`），没有裸名。

```
客户端请求 gemini-3.8-flash
  → 查 credentials.model_mapping
  → 命中裸名自映射？是 → 原样发上游 → 404 ❌
  → 未命中 → 走运行时注入（只在内存）
  → accountRawModelMappingHasKey = false
  → resolveGeminiThinkingVariant 按 thinkingConfig 选变体
  → 发上游 gemini-3.8-flash-high ✅
```

**结论：裸名只能靠推导，绝不能写进 `credentials.model_mapping`。**

### 2.2 运行时注入列表

`backend/internal/service/account.go` 的 `ensureAntigravityDefaultPassthroughs` 会补常用模型的裸名。这些条目**只进内存、不落库**，因此不抑制推导。

当前注入：`claude-opus-5-5*`、`claude-sonnet-5-5*`、`gemini-3-flash`、`gemini-3.1-pro-*`、`gemini-3.8-flash*`、`gemini-4-hydrogen*`。

> 已移除 `gemini-3.7-flash*`：整代上游退役（实测裸名与全部档位一致 404）。

### 2.3 组内账号能力必须对齐

组 14 的调度池 = 组内有 mapping 支撑的模型。

**如果一个别名只加在部分账号上，轮询到另一个账号就会失败。** 这是 2026-11-27 实际踩到的坑，详见 §5.2。

### 2.4 auto 池怎么算

```
auto = 全组池 = (各账号 mapping 键 ∪ [存在无映射账号时] 白名单) ∩ 白名单
                − sentinel − 基名自身
```

白名单里的孤儿**不参与** auto 池构建 —— 所以清理孤儿不会影响 auto。

---

## 三、改完配置必须清缓存（最容易忘）

直接改数据库**不会**自动失效进程内缓存。

```bash
sudo docker exec sub2api-redis redis-cli PUBLISH channel_cache_updated refresh
```

| 配置 | 缓存类型 | TTL | 直接改库后 |
|---|---|---|---|
| `accounts.credentials.model_mapping` | 账号对象（指针+签名） | 无固定 TTL | 通常立即生效，稳妥起见仍建议清一次 |
| `groups.model_allowlist` | Channel 进程内快照 | **10 分钟** | **必须 PUBLISH** |
| `groups.model_pricing` | 同上 | **10 分钟** | **必须 PUBLISH** |

> 走管理端 UI 修改会自动发这条消息；直接改库必须手动发。

**验证缓存是否已失效**：改一批价，打一次请求，反推单价是否变化。

---

## 四、故障排查手册

### 4.1 `502 All available accounts exhausted`

**含义**：组内所有账号都被临时冷却。

```sql
SELECT id, name, temp_unschedulable_until, temp_unschedulable_reason
FROM accounts WHERE platform='antigravity' AND deleted_at IS NULL;
```

常见 `reason`：

| reason | 触发 | 恢复 |
|---|---|---|
| `empty stream response (auto temp-unschedule 20s)` | 首次空流 | 20 秒自动 |
| `empty stream response (auto temp-unschedule 2m0s)` | 5 分钟内连续空流 | 2 分钟自动 |
| `400: invalid project resource name` | project_id 配错 | 需修配置 |

**无需手动清理**，都是临时状态。

**若反复出现**：查是否大上下文请求（50 万 token 级）—— hydrogen 在这种规模下上游容易空流。这是上游行为，代码侧只能靠重试。

### 4.2 `503 no available accounts`

日志会带诊断信息：

```json
"error": "no available OpenAI accounts supporting model: X
          (pool=2, filtered: model_not_supported=2)"
```

`filtered: N` 就是被过滤掉的账号数。**出现这个说明组内账号 mapping 不对齐**，见 §2.3。

排查：

```sql
-- 组内每个账号能提供哪些模型
SELECT a.id, a.name, k AS model
FROM account_groups ag
JOIN accounts a ON a.id = ag.account_id
CROSS JOIN LATERAL jsonb_object_keys(COALESCE(a.credentials->'model_mapping','{}'::jsonb)) k
WHERE ag.group_id = 14 AND a.status='active' AND a.schedulable
ORDER BY a.id, k;
```

### 4.3 `404 Requested entity was not found`

**这是上游 404，不是本地白名单拒绝。** 本地拒绝的文案是 `not available for this group`。

最常见原因：**裸名自映射**。

```sql
-- 检查是否有人把裸名写进了 mapping（应为 0 行）
SELECT a.id, e.key
FROM accounts a, jsonb_each_text(a.credentials->'model_mapping') e
WHERE a.platform='antigravity'
  AND e.key IN ('gemini-3.8-flash','gemini-3.7-flash','gemini-3.6-flash')
  AND e.value = e.key;
```

**修复**：删掉那条自映射，保留变体。

```sql
UPDATE accounts
SET credentials = jsonb_set(credentials,'{model_mapping}',
      (credentials->'model_mapping') - 'gemini-3.8-flash', true),
    updated_at = now()
WHERE id = <账号ID>;
```

> 注意：删掉后裸名仍可调度（走运行时注入 + 推导），不会变 404。

### 4.4 慢（100 秒级）

**判据**：

```sql
SELECT upstream_model, count(*) n,
       round(percentile_cont(0.5) WITHIN GROUP (ORDER BY duration_ms)) p50,
       round(percentile_cont(0.9) WITHIN GROUP (ORDER BY duration_ms)) p90,
       count(*) FILTER (WHERE duration_ms > 30000) over_30s
FROM usage_logs
WHERE account_id = 45 AND created_at > now() - interval '7 days'
GROUP BY 1 ORDER BY n DESC;
```

**已知结论（2026-11-27 实测 7 天数据）**：

| 节点 | 调用 | p50 | p90 | >30s | 判定 |
|---|---|---|---|---|---|
| `gpt-4.1` | 65 | 3.6s | **96s** | **15** | 慢 |
| `gpt-4o-2024-11-20` | 64 | 1.4s | 5.5s | **0** | 快 |
| `copilot-search-b` | 28 | 1.0s | — | 0 | 快 |

慢节点吞吐只有 **6.9~8.8 token/s**，快节点 **110~120 token/s**，差 14 倍。

**处理**：把慢节点从 mapping 摘掉，见 §5.1。

### 4.5 `Model "X" is not available for this group`

本地白名单拒绝。要么加进 `model_allowlist`，要么这台服务器确实不提供该模型。

```sql
SELECT model_allowlist->'models' FROM groups WHERE id = 14;
```

---

## 五、典型操作

### 5.1 剔除慢节点（已执行，作为范例）

**背景**：`copilot::rr` 在 mapping 所有键之间轮询，3 个键里 2 个指向慢节点 `gpt-4.1`，等于 2/3 概率踩雷。

**操作**：让 `copilot` 改指快节点，并摘掉指向慢节点的键。

```sql
UPDATE accounts
SET credentials = jsonb_set(credentials,'{model_mapping}',
      jsonb_build_object(
        'copilot',       'gpt-4o-2024-11-20',
        'gpt-4o-merged', 'gpt-4o-2024-11-20'
      ), true),
    updated_at = now()
WHERE id = 45;
```

**效果**：连打 10 次全部 1.0~2.2 秒，零慢节点，多轮工具循环正常。

**回滚**：

```sql
UPDATE accounts
SET credentials = jsonb_set(credentials,'{model_mapping}',
      '{"copilot":"gpt-4.1","gpt-4-merged":"gpt-4.1","gpt-4o-merged":"gpt-4o-2024-11-20"}'::jsonb, true),
    updated_at = now()
WHERE id = 45;
```

### 5.2 【重要】不要往生产 mapping 加临时别名

**这是本次实际踩的坑**：为对比模型，给账号 45 加了 `probe-41` / `probe-4o` 两个别名，并加入组 14 白名单。结果：

```
copilot #1 200      ← 轮询到账号 45
copilot #2 503      ← 轮询到账号 46（AIStudio），没有 probe 别名 → 被过滤
copilot #3 503
```

**根因**：组内两个账号，别名只加在 45 上，轮询到 46 就 `model_not_supported`。

**正确做法**：要测某个上游模型，**直连上游容器 IP**，不动生产配置：

```bash
# 1) 拿容器 IP
IP=$(sudo docker inspect llm-copilot --format '{{range .NetworkSettings.Networks}}{{.IPAddress}} {{end}}' | awk '{print $1}')

# 2) 拿上游 key
PW=$(grep -E '^POSTGRES_PASSWORD=' .env | cut -d= -f2-)
KEY=$(sudo docker exec -e PGPASSWORD="$PW" sub2api-postgres psql -U sub2api -d sub2api -t -A \
      -c "SELECT credentials->>'api_key' FROM accounts WHERE id=45")

# 3) 直接打
curl -s -X POST "http://$IP:4141/v1/chat/completions" \
  -H "Authorization: Bearer $KEY" -H "Content-Type: application/json" \
  -d '{"model":"gpt-4.1","messages":[{"role":"user","content":"hi"}],"max_tokens":100}'
```

> 容器内没有 `python3`，`wget` 可用但 `-S` 参数在此版本行为异常，建议宿主机 curl + 容器 IP。

### 5.3 收敛分组白名单

**先算清哪些条目有支撑**：

```sql
-- 白名单条目 vs 组内可调度账号的 mapping 键
SELECT 'ALLOW' AS kind, m AS name
FROM groups g, jsonb_array_elements_text(g.model_allowlist->'models') m WHERE g.id=14
UNION ALL
SELECT 'MAP', k
FROM account_groups ag JOIN accounts a ON a.id=ag.account_id
CROSS JOIN LATERAL jsonb_object_keys(COALESCE(a.credentials->'model_mapping','{}'::jsonb)) k
WHERE ag.group_id=14 AND a.deleted_at IS NULL AND a.status='active' AND a.schedulable;
```

**必须保留**：有 mapping 支撑的 + sentinel 族（`auto`、`*::rr`、`*::rand`）。

**执行前必做**：查近 30 天真实需求，别误删有人用的模型。

```sql
SELECT requested_model, count(*) FROM usage_logs
WHERE group_id=14 AND created_at > now() - interval '30 days' GROUP BY 1;
```

**收敛后**：清缓存 + 验证保留项全部 200。

### 5.4 给反重力账号补模型档位

以补 3.8 变体为例（**不写裸名**）：

```sql
UPDATE accounts
SET credentials = jsonb_set(credentials,'{model_mapping}',
      (credentials->'model_mapping') || '{
        "gemini-3.8-flash-high":   "gemini-3.8-flash-high",
        "gemini-3.8-flash-low":    "gemini-3.8-flash-low",
        "gemini-3.8-flash-medium": "gemini-3.8-flash-medium",
        "gemini-3.8-flash-tiered": "gemini-3.8-flash-tiered"
      }'::jsonb, true),
    updated_at = now()
WHERE id = 61;
```

**验证裸名仍可推导**（关键）：

```bash
# 期望：日志里 upstream_model 是 -high/-low/-medium，不是裸名
curl -s -X POST http://127.0.0.1:8080/v1/chat/completions \
  -H "Authorization: Bearer $KEY" -H "Content-Type: application/json" \
  -d '{"model":"gemini-3.8-flash","messages":[{"role":"user","content":"hi"}],"max_tokens":16}'
```

### 5.5 清掉误记的 unsupported_models

`unsupported_models` 会**反向排除账号**（`IsModelMarkedUnsupported`），但它是按状态码记账的，**本地白名单拒绝也会被误记成「上游 404」**。

```sql
-- 查看
SELECT e.key, e.value->>'reason' AS reason, e.value->>'count' AS cnt
FROM accounts a, jsonb_each(COALESCE(a.extra->'unsupported_models','{}'::jsonb)) e
WHERE a.id = 61;

-- 删除误记项
UPDATE accounts
SET extra = jsonb_set(extra,'{unsupported_models}',
      (extra->'unsupported_models') - 'gemini-4-hydrogen-low' - 'gemini-4-hydrogen-medium',
      true),
    updated_at = now()
WHERE id = 61 AND extra ? 'unsupported_models';
```

> 判断真假：查 `ops_error_logs` 的 `error_message`。
> `model X not in whitelist` = 误记（本地拒绝）；`upstream_404_model_not_found` 且上游确实没有 = 真记录。

---

## 六、验证用例集

改完任何模型相关配置，跑这几条：

```bash
KEY=<组内可用的 key>
IP=<上游容器 IP>

# 1) 基本可用性
curl -s -o /dev/null -w '%{http_code} %{time_total}s\n' \
  -X POST http://127.0.0.1:8080/v1/chat/completions \
  -H "Authorization: Bearer $KEY" -H "Content-Type: application/json" \
  -d '{"model":"copilot","messages":[{"role":"user","content":"say OK"}],"max_tokens":16}'

# 2) 极小 max_tokens（WorkBuddy 探测场景，必须 200）
for i in 1 2 3; do
  curl -s -o /dev/null -w "  probe#$i %{http_code}\n" \
    -X POST http://127.0.0.1:8080/v1/chat/completions \
    -H "Authorization: Bearer $KEY" -H "Content-Type: application/json" \
    -d '{"model":"gemini-3.8-flash","messages":[{"role":"user","content":"hi"}],"max_tokens":1}'
done

# 3) 多轮工具循环（copilot 独有能力）
curl -s -X POST http://127.0.0.1:8080/v1/chat/completions \
  -H "Authorization: Bearer $KEY" -H "Content-Type: application/json" \
  -d '{"model":"copilot","messages":[{"role":"user","content":"weather in Tokyo? use tool"}],
       "tools":[{"type":"function","function":{"name":"get_weather","description":"w",
       "parameters":{"type":"object","properties":{"city":{"type":"string"}},"required":["city"]}}}],
       "max_tokens":128}'
# 断言：finish_reason == "tool_calls"

# 4) 模型列表
curl -s http://127.0.0.1:8080/v1/models -H "Authorization: Bearer $KEY"
```

**检查错误**：

```sql
SELECT error_phase, error_type, status_code, count(*)
FROM ops_error_logs WHERE created_at > now() - interval '10 minutes'
GROUP BY 1,2,3 ORDER BY 4 DESC;
```

---

## 七、备份与回滚

### 7.1 本次变更的备份（仍在服务器上）

**注意位置差异**：数据库 dump 在**容器内**，其余 JSON 备份在**宿主机** `/tmp`。

| 内容 | 位置 | 位置类型 |
|---|---|---|
| 数据库全量 | `/tmp/pre_deploy_20261127_015217.dump`（20.9MB） | **容器内** `/tmp` |
| 组 14 白名单（153 条原始） | `/tmp/g14_allow_before_20261127-162550.json` | **宿主机** `/tmp` |
| 组 14 白名单（删 qwen 前，7 条） | `/tmp/g14_allow_before_qwen_20261127-163633.json` | **宿主机** `/tmp` |
| 账号 45 mapping | `/tmp/ag45_map_before_20261127-023446.json` | **宿主机** `/tmp` |
| 账号 61 mapping（加 3.8 前） | `/tmp/ag61_map_before38_20261127-002551.json` | **宿主机** `/tmp` |
| compose | `~/sub2api/docker-compose.yml.bak_maxtokens_20261127T020125` | 宿主机 home |

**查容器内备份**：

```bash
sudo docker exec sub2api-postgres ls -lh /tmp/pre_deploy_20261127_015217.dump
```

**查宿主机备份**：

```bash
ls -lh /tmp/g14_allow_before_*.json /tmp/ag45_map_before_*.json /tmp/ag61_map_before38_*.json
```

> 容器内 JSON 备份用 `pg_read_file` 恢复前，需先 `docker cp` 到容器内。

### 7.2 镜像回滚

```bash
cd ~/sub2api
cp docker-compose.yml.bak_maxtokens_20261127T020125 docker-compose.yml
sudo docker compose up -d sub2api
```

上一版镜像：`sub2api-ag-quota:account-quota-20261123_042023`（`eacf5d7b3a53`）

> 回滚代码会让 WorkBuddy 的 502 重现。

### 7.3 配置回滚

```sql
-- 组 14 白名单恢复
UPDATE groups SET model_allowlist =
  pg_read_file('/tmp/g14_allow_before_20261127-162550.json')::jsonb,
  updated_at = now() WHERE id = 14;

-- 账号 45 mapping 恢复
UPDATE accounts SET credentials = jsonb_set(credentials,'{model_mapping}',
  '{"copilot":"gpt-4.1","gpt-4-merged":"gpt-4.1","gpt-4o-merged":"gpt-4o-2024-11-20"}'::jsonb, true),
  updated_at = now() WHERE id = 45;
```

**回滚后必须**：

```bash
sudo docker exec sub2api-redis redis-cli PUBLISH channel_cache_updated refresh
```

---

## 八、代码层要点（2026-11-27 上线）

镜像 `maxtokens-c4ca0e65c` 含两项修复：

**1. max_tokens 抬底**

`preserveChatCompletionTokenLimit` 原来只有上限 64000，没有下限。极小值（1/5/16）原样透传导致思考模型空正文，被判空流 → 冷却账号 → 502。

现加下限 `antigravityCompatMinMaxTokens = 128`。

**2. 空流判定豁免 MAX_TOKENS**

`StreamingProcessor` 记录 `finishReason`；`finish()` 与 `handleAntigravityCompatEmptyStream()` 遇 `MAX_TOKENS` 时按正常收尾处理，并 `flushPendingEvents()` 让客户端拿到 `finish_reason=length`（Chat）/ `incomplete_details.reason=max_output_tokens`（Responses）。

**反向保护**：无 `MAX_TOKENS` 的真空流仍然换号（有测试锁定）。

---

## 九、已知限制

| 项 | 说明 | 影响 |
|---|---|---|
| hydrogen 大上下文空流 | 50 万 token 级请求上游易返回空流 | 触发同号重试，单请求可能 2~3 分钟 |
| aistudio 冷启动 | 首次连接偶发 12~20 秒 | 后续请求 1 秒级 |
| `unsupported_models` 记账污染 | 本地白名单拒绝被记成上游 404 | 需人工清理，见 §5.5 |
| 3.7 全代 | 上游退役 | 已从默认表移除，请求会 `not available` |

---

## 十、常用 SQL 速查

```sql
-- 账号冷却状态
SELECT id, name, temp_unschedulable_until, temp_unschedulable_reason
FROM accounts WHERE platform='antigravity' AND deleted_at IS NULL;

-- 组内模型覆盖
SELECT a.id, a.name, count(*) AS models
FROM account_groups ag JOIN accounts a ON a.id=ag.account_id
CROSS JOIN LATERAL jsonb_object_keys(COALESCE(a.credentials->'model_mapping','{}'::jsonb)) k
WHERE ag.group_id=14 AND a.schedulable GROUP BY 1,2 ORDER BY 1;

-- 延迟分布
SELECT upstream_model, count(*) n,
       round(percentile_cont(0.5) WITHIN GROUP (ORDER BY duration_ms)) p50,
       round(percentile_cont(0.9) WITHIN GROUP (ORDER BY duration_ms)) p90
FROM usage_logs WHERE account_id=45 AND created_at > now() - interval '7 days'
GROUP BY 1 ORDER BY n DESC;

-- 裸名自映射检查
-- 注意：只需关注 status='active' AND schedulable=true 的账号。
-- 已停用/已删除账号里的历史脏数据不影响服务，不必清理。
SELECT a.id, a.name, a.status, a.schedulable, e.key
FROM accounts a, jsonb_each_text(a.credentials->'model_mapping') e
WHERE a.platform='antigravity' AND e.value = e.key
  AND e.key ~ '^gemini-3\.[678]-flash$'
  AND a.deleted_at IS NULL AND a.schedulable
ORDER BY a.id;
```

> 2026-11-27 现状：该查询对可调度账号返回 **0 行**。
> 全表（含已停用/已删除）另有 7 行历史脏数据，分布在账号 51（已软删）、59（已软删）、66（手动关闭），均不影响服务。

---

## 十一、变更日志

| 时间 | 变更 | 执行人 |
|---|---|---|
| 11-26 10:35 | 账号 61 mapping 补四氢 5 键 | DSH |
| 11-26 12:26 | 组 12/23 补 neon 官方定价 | DSH |
| 11-26 13:59 | 账号 66 删 3.8 裸名自映射 | DSH |
| 11-27 00:25 | 账号 61 补 3.8 变体 4 键（35→39） | DSH |
| 11-27 02:05 | **代码上线** maxtokens-c4ca0e65c | DSH |
| 11-27 02:34 | 账号 45 切快节点，摘 gpt-4-merged | DSH |
| 11-27 16:25 | 组 14 白名单 153→7 | DSH |
| 11-27 16:36 | 组 14 删 qwen3.8-max-0902（153→6 过程收尾） | DSH |
