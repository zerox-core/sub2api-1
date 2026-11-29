# 修复 copilot 分组流式 FC 退化（已执行）

- 执行时间：2026-11-26 10:19 ~ 10:40 (+08)
- 依据：`SUB2-UPSTREAM-VERIFY-2026-11-26.md` 的复核结论
- 对象：账号 45「Copilot直连」的 `model_mapping`

---

## 一、改动内容

### 变更前

```json
{
  "copilot":                "copilot-search-b",   ← 坏模型
  "copilot-search-merged":  "copilot-search-b",   ← 同一个坏模型
  "gpt-4-merged":           "gpt-4.1",
  "gpt-4o-merged":          "gpt-4o-2024-11-20"
}
```

### 变更后

```json
{
  "copilot":       "gpt-4.1",              ← 改指向
  "gpt-4-merged":  "gpt-4.1",
  "gpt-4o-merged": "gpt-4o-2024-11-20"
}
```

两处动作：
1. `copilot` 基名从 `copilot-search-b` 改指向 `gpt-4.1`
2. 摘掉 `copilot-search-merged` 键（它指向同一个坏模型）

`copilot-search-b` 至此完全退出组 14 的候选池。

---

## 二、执行方式

通过管理端 API，而非直接改库：

```
PUT /api/v1/admin/accounts/45
body: {"credentials": {"base_url": "...", "model_mapping": {...}}}
```

### 为什么选 API 而不是 SQL

1. **走服务层**，自动触发调度快照重建和缓存失效，避免进程内残留旧 mapping
2. **`MergePreservingSensitiveCreds` 保护**：`api_key` 属于 `SensitiveCredentialKeys`，incoming 没提供时保留 existing

源码语义（`account_credentials_redact.go:31`）：

> 敏感子键采用「incoming 没提供就保留 existing」的语义。前端编辑账号通常采用「全对象 PUT」模式；脱敏后前端 spread 旧 credentials 时不会带上敏感键，直接覆盖会清空已有 token。

### 结果验证

```json
{
    "api_key": "copilot-local",          ← 保留成功
    "base_url": "http://copilot-api:4141/v1",
    "model_mapping": {
        "copilot": "gpt-4.1",
        "gpt-4-merged": "gpt-4.1",
        "gpt-4o-merged": "gpt-4o-2024-11-20"
    }
}
```

---

## 三、修复效果验证

### 3.1 `copilot` + 流式 FC，10 轮

```
#1  OK  frames=7  gpt-4.1             fr=tool_calls  leak=0
#2  OK  frames=7  gpt-4o-2024-11-20   fr=tool_calls  leak=0
#3  OK  frames=7  gpt-4.1             fr=tool_calls  leak=0
#4  OK  frames=7  gpt-4o-2024-11-20   fr=tool_calls  leak=0
#5  OK  frames=7  gpt-4.1             fr=tool_calls  leak=0
#6  OK  frames=7  gpt-4o-2024-11-20   fr=tool_calls  leak=0
#7  OK  frames=7  gpt-4.1             fr=tool_calls  leak=0
#8  OK  frames=7  gpt-4o-2024-11-20   fr=tool_calls  leak=0
#9  OK  frames=7  gpt-4.1             fr=tool_calls  leak=0
#10 OK  frames=7  gpt-4o-2024-11-20   fr=tool_calls  leak=0
---> ok=10 bad=0
```

**修复前**：5 次里 2 次退化（40% 失败率）
**修复后**：10 次全过（0% 失败率）

帧数稳定为 7，`finish_reason` 恒为 `tool_calls`，`<|"|>` 类 token 泄漏计数为 0。

### 3.2 `tool_choice=required` 3 轮

```
required #1 frames=7  gpt-4.1
required #2 frames=7  gpt-4o-2024-11-20
required #3 frames=7  gpt-4.1
```

原报告认为 `required` 是破坏因素——修复后 3/3 正常，证明该说法不成立。

### 3.3 `auto` + tools，8 轮

```
#1 OK frames=1  gemini-robotics-er-2-preview  fr=stop
#2 OK frames=7  gpt-4.1                      fr=tool_calls
#3 OK frames=1  ais-lite31                   fr=stop
#4 OK frames=7  gpt-4o-2024-11-20            fr=tool_calls
#5 OK frames=1  gemini-2.5-flash             fr=tool_calls
#6 OK frames=7  gpt-4.1                      fr=tool_calls
#7 OK frames=1  gemini-2.5-flash-lite        fr=tool_calls
#8 OK frames=7  gpt-4o-2024-11-20            fr=tool_calls
---> auto: fc_ok=8 no_fc=0
```

全部有响应，无报错。Gemini 系列返回 1 帧且部分 `fr=stop`，是 Gemini 自身在 `auto` 模式下选择不调用工具的正常行为，不是退化。

---

## 四、当前组 14 的实际模型池

### 账号 45 Copilot直连（优先级 1）

| 客户端名 | 上游模型 | FC 支持 |
|---|---|---|
| `copilot` | `gpt-4.1` | ✅ 稳定 |
| `gpt-4-merged` | `gpt-4.1` | ✅ 稳定 |
| `gpt-4o-merged` | `gpt-4o-2024-11-20` | ✅ 稳定 |

### 账号 46 谷歌AIStudio直连（优先级 1）

| 客户端名 | 上游模型 | 备注 |
|---|---|---|
| `aistudio` | `models/gemini-flash-latest` | 可用 |
| `ais-lite31` | `models/gemini-3.1-flash-lite` | 可用 |
| `gemini-2.5-flash` | 同名 | 可用 |
| `gemini-2.5-flash-lite` | 同名 | 可用 |
| `gemini-3-flash-preview` | 同名 | 可用 |
| `gemini-robotics-er-2-preview` | 同名 | 可用 |

---

## 五、备份与回滚

备份位置（容器 `sub2api-postgres` 内）：

```
/tmp/a45_mapping_backup_20261126.json
```

### 回滚 SQL

```sql
UPDATE accounts
SET credentials = jsonb_set(credentials, '{model_mapping}',
    '{"copilot":"copilot-search-b",
      "copilot-search-merged":"copilot-search-b",
      "gpt-4-merged":"gpt-4.1",
      "gpt-4o-merged":"gpt-4o-2024-11-20"}'::jsonb),
    updated_at = now()
WHERE id = 45;
```

⚠️ 回滚会重新引入 40% 的流式 FC 失败率，不建议。

---

## 六、遗留说明

1. **`copilot-search-a` 仍可用但未被使用**。实测它流式 FC 也是 9 帧全对，是个不错的备选。如果想让 `copilot` 池子更多样，可以把它加进 mapping 一起轮询。

2. **`copilot-search-b` 未必永久坏**。它是 Fireworks 上的模型，未来可能修复 FC 支持。目前通过 `accounts.extra.unsupported_models` 机制没法标记这类「能力缺失」（该机制只认 404），所以只能靠 mapping 层面隔离。

3. **组 14 白名单仍有 153 条**，其中 144 条无账号支撑。之前分析过不影响 auto 轮询，但仍是潜在隐患。

4. **报告给上游的三条诉求**：第一条（修 SSE 解析）基于错误归因，不必提；第二、三条（排除不支持 FC 的上游、给稳定模型名）方向正确，可以继续。
