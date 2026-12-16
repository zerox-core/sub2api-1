# 对《sub2-upstream-issue.md》的独立复核

- 复核时间：2026-11-26 10:05 ~ 10:35 (+08)
- 复核方法：**绕开 sub2，直连上游 `copilot-api:4141`** 做同参数对照实验
- 结论：**报告的核心归因（问题在 sub2 的 SSE 转换层）不成立**，真实原因是一个模型坏了

---

## 一、先看报告错在哪

报告的关键推理是：

> 非流式正常、流式退化 → 上游模型输出本身没错，**问题在 sub2 的 SSE 转换层**

这一步有两个问题：

1. **逻辑跳跃**：非流式正常只能说明「上游非流式路径能产出结构化 tool_calls」，不能排除「上游流式路径自己就没解析」。这两条路径在上游很可能是完全不同的代码。
2. **事实错误**：`copilot-search-b` 的**非流式也退化了**，不是「正常」（证据见下）。

报告还犯了一个观测混淆：它把 `tool_choice` 当成变量，但实际变量是**模型轮询**——`copilot` 这个基名背后有 4 个上游模型在轮转，每次都打不同模型。

---

## 二、决定性证据：直连上游，绕过 sub2

### 2.1 `copilot-search-b` 非流式原始响应

```
POST http://copilot-api:4141/v1/chat/completions   (直连，不经过 sub2)
{"model":"copilot-search-b","stream":false,"tool_choice":"auto", ...}
```

返回：

```json
{"choices":[{"finish_reason":"stop","message":{
  "content":"<call:get_weather{city:<|\"|>Tokyo<|\"|>}\n<call:get_weather{city:<|\"|>Tokyo<|\"|>}\n<call:get_weather{city:<|\"|>Tokyo<|\"|>}",
  "padding":"abcdefghijklmnopqr","role":"assistant"}}]}
```

**没有任何 `tool_calls` 字段**，`finish_reason` 是 `stop`。

### 2.2 对照组 `copilot-search-a` 同样请求

```json
{"choices":[{"finish_reason":"tool_calls","message":{
  "content":"","tool_calls":[{"function":{"arguments":"{\"city\": \"Tokyo\"}","name":"get_weather"},
  "id":"chatcmpl-tool-...","type":"function"}]}}]}
```

**结构完全正确。**

### 2.3 结论

同一个上游服务、同一个请求、只换模型名：

| 模型 | 非流式 | 流式 |
|---|---|---|
| `copilot-search-a` | ✅ tool_calls | ✅ 9 帧 |
| `copilot-search-b` | ❌ 文本退化 | ❌ 0 帧 |

**sub2 根本没参与这个实验**，退化照样发生。所以问题不在 sub2。

---

## 三、`tool_choice` 与退化完全无关

报告认为 `tool_choice:required` 导致退化。我直连上游，每个值测 2 次：

```
copilot-search-b tool_choice=auto      frames=0  finish_reason="stop"
copilot-search-b tool_choice=auto      frames=0  finish_reason="stop"
copilot-search-b tool_choice=required  frames=0  finish_reason="stop"
copilot-search-b tool_choice=required  frames=0  finish_reason="stop"
copilot-search-b tool_choice=none      frames=0  finish_reason="stop"
copilot-search-b tool_choice=none      frames=0  finish_reason="stop"
```

`auto` / `required` / `none` **三个值全部退化**。再加 5 次 auto，仍然 0 帧。

**累计 11 次测试，`copilot-search-b` 一次都没产出结构化 tool_calls。** 报告观察到「`auto` 正常」是碰巧轮到了别的模型。

---

## 四、报告矛盾的真正来源：轮询

组 14 里 `copilot` 是个**轮询基名**，不是具体模型。

### 账号 45 的映射

```json
{
  "copilot":                "copilot-search-b",      ← 基名
  "copilot-search-merged":  "copilot-search-b",      ← 同一个坏模型
  "gpt-4-merged":           "gpt-4.1",               ← 好
  "gpt-4o-merged":          "gpt-4o-2024-11-20"      ← 好
}
```

### 白名单

```
copilot
copilot::rr
```

`copilot::rr` 让 sub2 在**该账号声明的全部 mapping 键**里轮询，共 4 个候选：
`copilot-search-b` / `copilot-search-merged` / `gpt-4.1` / `gpt-4o-2024-11-20`

**但其中 2 个都指向同一个坏模型 `copilot-search-b`**，所以实际是：
- 坏：`copilot-search-b`、`copilot-search-merged` → 都打到 copilot-search-b
- 好：`gpt-4.1`、`gpt-4o-2024-11-20`

### 实测 5 次 `copilot`

```
#1 frames=7  model=gpt-4o-2024-11-20   finish_reason=tool_calls   ✅
#2 frames=0  model=copilot-search-b    finish_reason=stop         ❌
#3 frames=7  model=gpt-4.1             finish_reason=tool_calls   ✅
#4 frames=7  model=gpt-4o-2024-11-20   finish_reason=tool_calls   ✅
#5 frames=0  model=copilot-search-b    finish_reason=stop         ❌
```

**3 好 2 坏，随机分布。** 报告单次采样得出「auto 正常 / required 失败」，本质是抽样噪声。

---

## 五、关于 `<|"|>` 这个证据

报告说：

> `<|"|>` 是模型词表的特殊 token，正常应该被 tokenizer 吃掉、变成 JSON 的引号。它原样漏进 content，说明解析层只做了文本透传，没做结构化提取。

这个观察是对的，但**推论方向反了**。

`<|"|>` 出现在直连上游的原始响应里（见 2.1 节），sub2 全程未参与。所以它不是「sub2 解析层漏提取」的证据，而是「**上游把未经 tokenizer 处理的原始解码文本直接当 content 吐出来**」的铁证。

换句话说：`copilot-search-b` 这个模型根本没走 function calling 通道，它只是把训练时见过的工具调用模板当普通文本生成了一遍。`<|"|>` 是它词表里的特殊 token 字面量，正常应该由上游的 detokenizer 转换，但该路径没做。

---

## 六、报告其他部分的核对

报告说同分组可用性很糟，列了 `auto`→400、`glm-5.2/5.3` 等→404、`sensenova`→429。

这部分**基本属实，但已经过时**——那些是我在处理组 14 之前的状态。当前实际状态：

| 项 | 报告说的 | 当前实际 |
|---|---|---|
| `auto` | 400 无可用实例 | ✅ 正常（组 14 已清理，只剩 45/46） |
| `glm-5.2` / `glm-5.3` | 404 | 404（账号 44/43 已移出组 14，属预期） |
| `deepseek-v4-flash/pro` | 404 | 404（同上） |
| `kimi-k3` | 404 | 404（同上） |
| `qwen3.8-max` | 404 | 404（同上） |
| `sensenova` | 429 | 429（上游真限流，账号 44 已停用） |
| `aistudio` | 2/4 稳定 | 组 14 内正常，走账号 46 |

报告说「只有 gemini-3.8 是 3/3 可靠」——但现在组 14 里 `gemini-3.8-flash` 已经不在账号 46 的 mapping 里了。

---

## 七、真正的根因

**`copilot-search-b` 这个上游模型不支持 function calling。**

它的 owner 是 Fireworks，display_name「Copilot Search B」——从名字和实测行为看，它是个**纯检索型模型**，被错误地当成了通用对话模型接入。

### 坏在哪

1. 账号 45 的 mapping 把 `copilot` 基名和 `copilot-search-merged` 两个键**都指向这个坏模型**，导致轮询池里 4 个候选有 2 个是坏的
2. 组 14 白名单只放了 `copilot` / `copilot::rr`，所以用户只能用这个混着坏模型的池子

### 实际失败率

`copilot` 池子 4 个候选、2 个坏 → 理论失败率 **50%**，实测 5 次中 2 次坏（40%），吻合。

---

## 八、修复建议

### 立刻可做（配置层，无需改代码）

**方案 A：把坏模型从 mapping 里摘掉**

```sql
UPDATE accounts
SET credentials = jsonb_set(credentials, '{model_mapping}',
    (credentials->'model_mapping') - 'copilot' - 'copilot-search-merged'),
    updated_at = now()
WHERE id = 45;
```

摘掉后 mapping 只剩 `gpt-4-merged` → `gpt-4.1`、`gpt-4o-merged` → `gpt-4o-2024-11-20` 两个好模型。

但注意：`copilot` 是白名单里的客户端书写名，mapping 删掉「copilot」这个键后，`copilot` 请求会 404。所以配合方案 B。

**方案 B：把 `copilot` 重新指向好模型**

```sql
UPDATE accounts
SET credentials = jsonb_set(credentials, '{model_mapping}',
    jsonb_set((credentials->'model_mapping') - 'copilot-search-merged',
              '{copilot}', '"gpt-4.1"')),
    updated_at = now()
WHERE id = 45;
```

效果：`copilot` → `gpt-4.1`（稳定支持流式 FC），周长池变干净。

### 更彻底（需要改代码）

报告提的「排除不支持 FC 的上游」是对的方向，但落在 sub2 侧意义不大——sub2 无法预知哪个上游模型支持 FC。更好的做法是：

1. 接入时验证模型能力（发一个最小 tools 请求探测）
2. 把「不支持 FC」记进 `accounts.extra.unsupported_models`（这套机制代码里已有，见 `account_unsupported_models.go`），带 tools 的请求自动跳过该账号
3. 现有 `unsupported_models` 只记录 404，可以扩展到「参数不被支持」类失败

---

## 九、给上游的诉求需要修正

报告给上游列了三条，基于错误归因，需要改：

| 原诉求 | 是否成立 | 修正 |
|---|---|---|
| 修 SSE 解析，检测 `<tool_call:` 解析成结构化 | ❌ 前提错 | 上游流式解析没问题，是模型本身不支持 FC |
| 统一 copilot 分组，排除不支持 FC 的上游 | ✅ 方向对 | 保留，但理由是「模型能力不匹配」，不是「解析 bug」 |
| 给一个稳定支持流式 FC 的具体模型名 | ✅ 成立 | **`copilot-search-a`**（实测 9 帧全对）、`gpt-4.1`、`gpt-4o-2024-11-20` 都稳定 |

---

## 十、实测数据汇总

### 直连上游（绕过 sub2），流式 + tools

| 模型 | auto | required | none | 非流式 |
|---|---|---|---|---|
| `copilot-search-a` | ✅ 9 帧 | ✅ 9 帧 | — | ✅ |
| `copilot-search-b` | ❌ 0 | ❌ 0 | ❌ 0 | ❌ |
| `gpt-4.1` | ✅ 7 帧 | ✅ 7 帧 | — | ✅ |
| `gpt-4o-2024-11-20` | ✅ 7 帧 | ✅ 7 帧 | — | ✅ |

### 经 sub2 网关，`copilot` 基名轮询 5 次

```
#1 ✅ gpt-4o-2024-11-20
#2 ❌ copilot-search-b
#3 ✅ gpt-4.1
#4 ✅ gpt-4o-2024-11-20
#5 ❌ copilot-search-b
```

### 模型名可用性（组 14）

| 名称 | 结果 |
|---|---|
| `copilot` | 200 ✅（轮询） |
| `copilot::rr` | 404（sentinel 不作为客户端模型名） |
| `copilot-search-merged` | 404（不在白名单） |
| `gpt-4-merged` | 404（不在白名单） |

---

## 十一、一句话总结

不是 sub2 的 SSE 转换层有问题，是 **`copilot-search-b` 这个上游模型压根不支持 function calling**——它把工具调用当普通文本生成，`<|"|>` 是上游 detokenizer 没处理的残留。报告因为单次采样碰巧轮到 `gpt-4.1`/`gpt-4o` 就误判成「参数差异」，`copilot` 基名的轮询把这个噪声放大成了看似稳定的规律。

**修复只需一行 SQL**：把 `copilot` 基名从 `copilot-search-b` 改指向 `gpt-4.1`，并把 `copilot-search-merged` 从 mapping 摘掉。
