# copilot-search-b 能力实测报告

- 测试时间：2026-11-26 10:45 ~ 11:05 (+08)
- 方法：直连上游 `copilot-api:4141`，绕过 sub2
- 问题：`copilot-search-b` 是不是只能聊天？

---

## 一、直接回答

**不是「只能聊天」，恰恰相反——它的通用能力相当好，唯独 function calling 这一项坏了。**

更准确的说法是：**它是个正常的大模型，但 function calling 通道没接通。**

---

## 二、身份识别

问它「你是谁」，它回答：

> I am **Gemma 4**, a Large Language Model developed by Google DeepMind. I can process and generate text, understand images, and answer questions based on the information I have been trained on.

上游元数据：

```json
{"id":"copilot-search-b","owned_by":"Fireworks","display_name":"Copilot Search B"}
{"id":"copilot-search-a","owned_by":"Fireworks","display_name":"Copilot Agent A"}
```

注意两者的 display_name 差异：
- A 是 **Agent** A
- B 是 **Search** B

名字暗示 B 本来定位是检索场景，但实际跑的是 Gemma 4——**命名和实际模型不符**，这可能是配置错位的根源。

---

## 三、能力矩阵实测

### 3.1 通用对话 ✅

```
问：Explain what an API is in one sentence.
答：An Application Programming Interface (API) is a set of rules and protocols
    that allows different software applications to communicate with each other.
```

准确、简洁、无异常。

### 3.2 数学推理 ✅

```
问：What is 17*23? Reply with just the number.
答：391          ← 正确
```

```
问：A bat and ball cost $1.10. The bat costs $1 more than the ball. How much is the ball?
答：Here's how to solve the problem:
    **Let:** $B$ be the cost of the bat, $L$ be the cost of the ball
    **We have two equations:**
    1. Total Cost: $B + L = 1.10$
    2. Cost Difference: $B = L + 1.00$
    **Substitute:** $(L + 1.00) + L = 1.10$
    ...
```

推理过程规范，能正确建立方程组。

### 3.3 代码生成 ✅

```
问：Write a python function that reverses a string.
答：Here are several ways ... ranging from the most idiomatic (Pythonic) to more explicit methods.
    ### 1. The Pythonic Way (Slicing) - Recommended
    ```python
    ...
```

对照 A 的表现：

```
A 答：```python
      def reverse_string(s):
          return s[::-1]
      ```
      使用 [::-1] 切片notation，从后往前遍历整个字符串。
```

**A 更简洁，B 倾向于展开列举**。这是风格差异，不是能力缺失。

### 3.4 翻译 ✅

```
问：Translate to English: 今天天气很好
答：There are several ways to translate "今天天气很好" into English, depending on the desired nuance:
    * The weather is nice today. (Very common and natural)
    * It's a beautiful day today. (More expressive)
    * The weather is great today. (Enthusiastic)
```

翻译准确，还给了语体变体。

### 3.5 严格 JSON 输出 ✅

```
问：Output exactly this JSON with no other text: {"status":"ok"}
答：{"status":"ok"}      ← 逐字合规，6 tokens
```

### 3.6 指令遵循（极简约束）✅

```
问：Capital of Japan? One word only.
答：Tokyo                ← 严格遵守"one word"
```

### 3.7 多模态（外部 URL）❌ 但属正常限制

```
传图片 URL → {"error":"validating image item: external image URLs are not supported"}
```

这是稳定的安全限制（不接受外链图片），不是模型缺陷。base64 内联图片可能可行，未测。

### 3.8 Function calling ❌ **唯一真正坏的**

**流式：**

```
tool_choice=auto      0 帧  finish_reason=stop
tool_choice=required  0 帧  finish_reason=stop
tool_choice=none      0 帧  finish_reason=stop
```

**非流式：**

```json
{"message":{"content":"<tool_call>get_weather{city:<|\"|>Tokyo<|\"|>}</tool_call>"}}
```

`has_tool_calls: False`。即使 `tool_choice=required`（强制要求调用工具），它也只是**把工具调用当文本写出来**，不填 `tool_calls` 字段。

---

## 四、为什么 FC 会坏

从输出形态能看出机制：

```
<tool_code>get_weather{city:<|"|>Tokyo<|"|>}</tool_code>     ← 流式
<tool_call>get_weather{city:<|"|>Tokyo<|"|>}</tool_call>     ← 非流式
```

三个观察：

1. **它知道该调工具**，内容、参数名、参数值全对
2. **格式是文本模板**，不是 OpenAI 的结构化 `tool_calls`
3. **`<|"|>` 原样输出**——这是模型词表里的特殊 token，正常应由上游 detokenizer 转成 `"`，但没转

结论：**上游的 tool-call 解析层没有对这个模型生效**。模型本身按训练时的格式生成了工具调用，但上游没把它翻译成标准 JSON 结构。

这是上游侧的适配缺失，不是模型不会。

---

## 五、A 和 B 的实质差异

| 维度 | copilot-search-a | copilot-search-b |
|---|---|---|
| 自述身份 | — | Gemma 4 (Google DeepMind) |
| display_name | Copilot **Agent** A | Copilot **Search** B |
| 通用对话 | ✅ | ✅ |
| 数学 | ✅ | ✅ |
| 代码 | ✅ 简洁 | ✅ 详尽 |
| 翻译 | ✅ | ✅ |
| 严格 JSON | ✅ | ✅ |
| 多模态 | 未测 | ❌ 外链图片被拒 |
| **Function calling** | ✅ 9 帧标准结构 | ❌ **0 帧，退化为文本** |

**唯一功能性差异就是 FC。**

---

## 六、实际影响

### 6.1 对纯聊天场景

`copilot-search-b` 完全可以胜任，能力不比 A 差，只是回答风格更啰嗦。

### 6.2 对 Agent / 工具调用场景

**完全不可用**。这类请求会拿到一段 `<tool_call>...</tool_call>` 文本，客户端如果解析不出结构化 tool_calls，就会：
- 把这段文本当普通回复显示给用户
- 或者报解析错误

### 6.3 对 sub2 分组 14

已通过 mapping 隔离，见 `FIX-COPILOT-FC-2026-11-26.md`。当前 mapping：

```json
{"copilot": "gpt-4.1", "gpt-4-merged": "gpt-4.1", "gpt-4o-merged": "gpt-4o-2024-11-20"}
```

`copilot-search-b` 已不在候选池，FC 请求不会再撞到它。

---

## 七、可以怎么用

### 场景 A：完全弃用（当前做法）

mapping 里已经摘掉。最简单，适合以 Agent 工作流为主的场景。

### 场景 B：留给纯聊天

如果想让池子更大，可以把 B 挂在一个**不含工具调用**的客户端名下：

```json
{
  "copilot-chat": "copilot-search-b"    ← 新基名，只用于纯对话
}
```

这样聊天请求能用到它（成本为 0，见下），而带 tools 的请求走 gpt-4.1。

### 场景 C：等上游修

它是 Fireworks 上的模型，上游可能会补 FC 适配。届时可以直接加回来。

---

## 八、一个附带发现：成本为 0

每次响应的 `copilot_usage` 字段都显示：

```json
{"token_details":[
  {"batch_size":1000000,"cost_per_batch":0,"model":"copilot-search-b","token_count":64,"token_type":"input"},
  {"batch_size":1000000,"cost_per_batch":0,"model":"copilot-search-b","token_count":20,"token_type":"output"}
],"total_nano_aiu":0}
```

`cost_per_batch` 全是 0，`total_nano_aiu: 0`——**这个模型不走 Copilot 的计费通道**。

配合 display_name「Search B」，推测它是附带的检索/辅助模型，所以免费但能力受限（FC 未适配）。

---

## 九、一句话总结

`copilot-search-b` 不是「只能聊天」的残废模型，它是**一个通用能力合格的 Gemma 4，唯独 function calling 通道上游没给它接通**——模型知道该调什么工具、参数也对，但输出的是 `<tool_call>...</tool_call>` 文本模板而非结构化 JSON。纯聊天、代码、翻译、数学、严格 JSON 都没问题，只是回答偏啰嗦。

是否要用它，取决于你的场景需要不需要工具调用。
