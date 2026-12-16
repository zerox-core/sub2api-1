# 分组 14 检测报告

- 分组：`14` / **国模免费快快的薅羊毛**（羊毛池，便宜货）
- 平台：`openai`，`is_exclusive = true`，`daily_limit_usd = 20`
- 检测时间：2026-11-26 08:20 ~ 08:45 (+08)
- 检测方式：生产库只读查询 + 上游直连探测 + 网关端到端 + 管理端单账号测试

---

## 一、结论先说

`auto` 不是「虚拟模型失效」，而是**它背后的候选池里 9 个模型只有 3 个真的活着**。
你测到的三种报错来自三个完全不同的账号、三条不同的失败路径：

| 你看到的 | 真实来源 | 性质 |
|---|---|---|
| `400 matched user group has no available model instance` | **商汤上游**（账号 44）返回，sub2 原样透传 | 账号 44 的 mapping 里有它根本不提供的模型 |
| `502 Upstream service temporarily unavailable` | **百炼上游**（账号 43）403「免费额度耗尽」被 sub2 映射成 502 | 百炼免费额度已用尽 |
| `404 Model "auto" is not supported by any configured account` | sub2 自己判定 | `auto` 轮到的模型没有任何账号声明 |
| `429 限流` | 商汤 sensenova-lite | 上游 TPM/RPM 真限流 |

**关键点：`400 matched user group has no available model instance` 这句话不是 sub2api 说的。**
直接 `curl https://token.sensenova.cn/v1/...` 拿到的是同一个 body，原始结构是：

```json
{"error":{"code":"9","message":"matched user group has no available model instance","type":"failed_precondition_error"}}
```

sub2api 只是把 `failed_precondition_error` 包装成 `invalid_request_error` 后透传（`gateway_upstream_response.go:479` 的 `case 400` 直接 `c.Data(400, body)`）。

---

## 二、分组的实际构成

### 2.1 账号（只有 4 个）

| ID | 名称 | 类型 | 状态 | 组优先级 | 并发 | 代理 | 映射模型数 |
|---|---|---|---|---|---|---|---|
| 43 | 百炼(阿里云) | apikey | active / 可调度 | 10 | 5 | 无 | 74 |
| 44 | 商汤直连 | apikey | active / 可调度 | 1 | 5 | 无 | 3 |
| 45 | Copilot直连 | apikey | active / 可调度 | 1 | 10 | 无 | 4 |
| 46 | 谷歌AIStudio直连 | apikey | active / 可调度 | 1 | 10 | `mihomo-yk-jp` | 7 |

### 2.2 白名单严重虚胖：153 条里 144 条没有账号支撑

```
白名单条目总数          153
有账号 mapping 能服务      9
纯孤儿条目              144   ← 命中必 404
```

能真正进入候选的只有这 9 个：

```
aistudio  copilot  deepseek-v4-flash  deepseek-v4-pro-0813  glm-5.2
glm-5.3   kimi-k3  qwen3.8-max-0902  sensenova-6.8-flash-lite
```

剩下 144 条（`qwen-max`、`glm-5`、`MiniMax/*`、`siliconflow/*`、`vanchin/*`、`kimi/kimi-k2.7-*` 以及 `qwen-image-*` 等）**没有任何账号声明**，属于历史遗留没清理。
注意 `model_routing` 仍把 `qwen-image-*` / `wan2.7-image*` / `z-image-turbo` 指到组 43——但组 43 里没有 43 号分组，这条路由是坏的。

---

## 三、逐账号真实健康度（上游直连实测）

### 账号 43 百炼(阿里云) — 部分可用

| 模型 | 上游状态 | 判定 |
|---|---|---|
| `qwen3.8-max-0902` | **200** | ✅ 通，1.7~2.4s |
| `qwen3.8-omni-flash` | **200** | ✅ 通（但不在白名单里） |
| `deepseek-v4-pro-0813` | 403 | ❌ `Free quota exhausted... disable "use free tier only"` |
| `glm-5.3` | 403 | ❌ 同上 |
| `kimi-k3` | 403 | ❌ 同上 |
| `deepseek-v4.1-flash` | 403 | ❌ 同上 |

- 百炼**免费额度已耗尽**，只有 qwen3.8 系列还在免费档内。
- 但 sub2 自己的账本显示 `quota_used=0.145 / quota_limit=5`，**面板一切正常**——两边口径不一致，看不出来。
- 账号 `error_message` 还挂着一句陈旧的 `Authentication failed (401): Invalid API-key provided.`，实际 key 是好的（models 列表 200），这条陈旧错误很误导。

### 账号 44 商汤直连 — 3 个模型全废

| 映射声明的模型 | 上游状态 | 判定 |
|---|---|---|
| `glm-5.2` | 400 `no available model instance` | ❌ 这个 key 压根没有 glm-5.2 |
| `deepseek-v4-flash` | 400 `no available model instance` | ❌ 列表里有，但没开通实例 |
| `sensenova-6.8-flash-lite` | 429 `tpm/rpm limit` | ❌ 真限流（间隔 20s 重试 2 轮仍 429） |

`/v1/models` 返回的真实可用清单：

```
deepseek-flash, deepseek-v4-flash, glm-5.3, kimi-k3,
sensenova-6.8-flash, sensenova-6.8-flash-lite, sensenova-u1.5-lite
```

**注意：`glm-5.2` 不在这个清单里**，是 mapping 写错了（或上游下架了该型号）。
更讽刺的是这个 key 有 `glm-5.3` 和 `kimi-k3`，但账号 44 的 mapping 没声明，反而去声明了没有的 `glm-5.2`。
账号 44 最后一次成功调用是 **2026-11-02 15:10**，之后 24 天没有任何成功记录——基本可以判定为死号。

### 账号 45 Copilot直连 — 完全健康，且最快

| 模型 | 实测 |
|---|---|
| `copilot` → `copilot-search-b` | ✅ 535~1247ms |
| `copilot` 轮询到 `gpt-4-merged` | ✅ |
| `copilot` 轮询到 `gpt-4o-merged` | ✅ |
| `copilot` 轮询到 `copilot-search-merged` | ✅ |

4/4 稳定，和你测到的「2.1s，4/4 稳定」一致。这是全组唯一可靠的算力。

### 账号 46 谷歌AIStudio直连 — 健康，但冷启动慢

- 管理端测试：`{"type":"test_complete","success":true}` ✅
- 网关实测 `aistudio`：200，1.3~3.0s
- 之前那条 **499** 是客户端在冷启动时主动断开，不是上游故障
- 走 `mihomo-yk-jp` 代理；从容器网络探测 Google 返回 200 ✅

⚠️ 一个待查异常：网关请求 `aistudio` 返回体里 `model` 字段是 `gemini-robotics-er-2-preview`，而 mapping 写的是 `models/gemini-flash-latest`。响应可用但模型名对不上，建议单独核一次。

---

## 四、白名单 153 → 9 → 3

```
白名单 153 条
  └─ 有 mapping 支撑   9 条  （144 条必 404）
       └─ 上游真实可用   3 条  （copilot / aistudio / qwen3.8-max-0902）
            其余 6 条：403 免费额度×3 + 400 无实例×2 + 429 限流×1
```

所以 `auto` 的单次成功率理论上限 ≈ 3/9 ≈ **33%**，实测 10 次：3 成功 / 4×502 / 3×404，与理论吻合。

---

## 五、为什么会这样（代码层）

1. **`auto` 池不看健康度**。`auto_router.go` 的 `buildPool()` 只做 `mapping ∩ allowlist − sentinel`，纯静态计算，缓存 30s（`autoGroupCacheTTL`）。上游死不死完全不影响池子，它也不知道。

2. **403 被抹成 502，真实原因消失**。
   `gateway_upstream_response.go:493` / `openai_gateway_handler.go:3707`：所有 403 统一映射成 `502 Upstream service temporarily unavailable`。
   于是「百炼免费额度耗尽」这个可操作信息，到客户端手里变成了无意义的「上游暂时不可用」。

3. **400 不触发 failover**。`case 400` 直接把上游 body 回吐，不会换号重试。所以只要 `auto` 轮到 `glm-5.2`，请求就当场死在商汤，永远不会自动跳过。

4. **百炼的 403 没被识别为「额度耗尽」**。
   `ratelimit_cn_providers.go` 的 `isCNProviderQuotaExhausted403()` 要求 `IsCNProvider() && IsCodingPlan()`；账号 43 是 `platform=openai` + `apikey`，两个条件都不满足，于是走通用 403 升级逻辑，冷却很短，**下次照样往百炼上撞**。

5. **白名单只增不减**。仓库里 `tmp_g14_allowlist_backup_20261018-191105.json` 显示 10-18 时白名单还有 `gpt-4-merged`/`gpt-4o-merged`/`copilot-search-merged`/`ais-*` 一组，现在这些已从账号 mapping 移除，但白名单没同步删——孤儿就是这么攒出来的。

---

## 六、建议动作（按性价比排序）

### P0：立刻止血
| # | 动作 | 理由 |
|---|---|---|
| 1 | 账号 44「商汤直连」置 `schedulable=false`（或直接停用） | 3 个模型全废，24 天零成功，留在池里只会产生 400 |
| 2 | 账号 43 的 mapping 删掉 `deepseek-v4-pro-0813`/`glm-5.3`/`kimi-k3` | 免费额度耗尽，留着必 502 |
| 3 | 白名单 153 → 收敛到实际可服务的十几个 | 144 条孤儿造成大量 404 |

### P1：让分组真正可用
| # | 动作 | 理由 |
|---|---|---|
| 4 | 账号 44 改用 `glm-5.3` / `kimi-k3` 重建 mapping | 它的 key 其实有这两个，只是没声明 |
| 5 | 百炼侧确认是充值还是关掉 `use free tier only` | 决定 dw/glm/kimi 三条线能否恢复 |
| 6 | 补上 `qwen3.8-omni-flash` 到白名单 | 百炼实测可用，但白名单里没有 |
| 7 | 修 `model_routing` 里指向组 43 的 `qwen-image-*` 路由 | 目标组不存在，路由是坏的 |

### P2：产品层改进（需要改代码）
| # | 动作 |
|---|---|
| 8 | `buildPool()` 接入健康度/最近成功时间，死模型自动降权或剔除 |
| 9 | 403 保留上游语义（额度耗尽 / 权限不足 / 地区限制），不要一律 502 |
| 10 | `isCNProviderQuotaExhausted403()` 放开 platform 限制，或按响应文案兜底识别 `Free quota exhausted` |
| 11 | 白名单加「孤儿模型」巡检告警：allowlist 条目无任何账号 mapping 支撑时提示 |

---

## 七、一句话总结

`auto` 的池子里 9 个候选只有 3 个活着，其余分别是**商汤 mapping 写错（400）、百炼免费额度耗尽（403→502）、sensenova 限流（429）**，加上白名单里 144 条纯孤儿必然 404；唯一稳的是 Copilot 账号 45，其次是 AIStudio 46 和百炼的 qwen3.8-max-0902。
