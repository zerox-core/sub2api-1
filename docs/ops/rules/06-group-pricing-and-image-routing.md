# 06. OpenAI 分组定价、兜底队列、生图路由与奖励卡红线

> 最后核对：2026-12-24（基于东京 `sub2api-postgres` 实测配置与路由代码）

## 1. 核心 OpenAI 分组与同池分层策略

| 分组 ID | 分组名 | 分组倍率 (`rate_multiplier`) | 生图开关 (`allow_image_generation`) | 状态 | 定位说明 |
| --- | --- | --- | --- | --- | --- |
| `13` | `codex-低价` | `0.1200` | `true` | `active` | 主力走量低价组，共享 OAuth 号池 |
| `16` | `codex_PRO` | `0.2000` | `true` | `active` | 高毛利 Pro 组（同池定价为低价组的 `1.667×`，+66.7%） |
| `47` | `无限跑` | `1.0000` | `false` | `active` | 专属高倍率分组（禁生图） |
| `11` | `生图` | `1.0000` | `true` | `inactive` | 旧独立生图组，已清空账号并停用 |
| `24` | `羊毛组生图` | `1.0000` | `true` | `inactive` | 旧独立生图组，已清空账号并停用 |

- **号池构成**：`13`、`16`、`47` 共用 21 个活跃 OAuth 账号（17 个 Plus + 4 个 Team `#87/#88/#89/#93`，统一 `priority = 1–2`、`concurrency = 10`、出口绑定 `#6 iproyal-jp-isp`）。

## 2. 上游 `apikey` 兜底顺位与长上下文计费红线

当 OAuth 号池高并发满载时，低价组与 Pro 组按以下顺序回落至第三方 `apikey` 兜底渠道（东京直连，`proxy_id = NULL`）：

- **`13:codex-低价` 调度顺位**：
  1. 21 个 OAuth 号池（`priority 1–2`）
  2. `#1 zyuou-008`（`priority 9`，`openai_long_context_billing_enabled = true`）
  3. `#3 zyuou-备用渠道`（`priority 10`，`openai_long_context_billing_enabled = true`）
- **`16:codex_PRO` 调度顺位**：
  1. 21 个 OAuth 号池（`priority 1–2`）
  2. `#23 zyuou-011`（`priority 9`，上游实测 `0.12×`，Pro 专属首选兜底，`openai_long_context_billing_enabled = true`）
  3. `#3 zyuou-备用渠道`（`priority 10`，`openai_long_context_billing_enabled = true`）

**计费红线**：
1. 凡是挂载在文本/代码分组做兜底的第三方 `apikey` 账号，**必须开启 `openai_long_context_billing_enabled = true`**，防止上游对超长上下文按双倍计费而站内只按普通单价扣费导致倒挂。
2. 所有 OAuth 号池账号保持 `openai_long_context_billing_enabled = false`。
3. 严禁把上游 `1.0×` 原价通道（如 `#5 zyuou-生图原价`）挂回 `0.12× / 0.20×` 低倍率分组。

## 3. 生图路由与官方原价计费规则

1. **统一组内直调，不再使用独立生图组**：
   - `11:生图` 与 `24:羊毛组生图` 已设为 `inactive` 停用。
   - 用户配置对应业务分组的 API Key 后，无论是对话内 `/v1/responses` 的 `image_generation` 工具还是直调 `/v1/images/generations`，均严格在当前分组内调度，不会跨组。
2. **100% 走自有 OAuth 号池**：
   - `#5 zyuou-生图原价` 已从 `13`、`16` 解绑，避免直调生图接口时优先命中 `1.0×` 原价中转造成倒挂。
   - 池内 Plus 与 4 个 Team 席位（`#87/#88/#89/#93`）均已实测通过 `gpt-image-1` 正常出图（14–19 秒）；单号偶发上游报错时 `openai_images.go` 自动 failover 至池内下一个可用账号。
3. **官方原价实扣配置（`1K: $0.134` / `2K: $0.201` / `4K: $0.268`）**：
   - Sub2API 按张生图扣费公式为 `actual_cost = image_price × rate_multiplier`。为使低价组与 Pro 组的用户实际扣费均对齐 **1.0× 官方原价**，分组字段按 `目标实扣 ÷ rate_multiplier` 写入：

| 分组 | `rate_multiplier` | `image_price_1k` | `image_price_2k` | `image_price_4k` | 用户实扣 (`1K / 2K / 4K`) |
| --- | --- | --- | --- | --- | --- |
| `13:codex-低价` | `0.1200` | `1.11666667` | `1.67500000` | `2.23333333` | `$0.134` / `$0.201` / `$0.268` |
| `16:codex_PRO` | `0.2000` | `0.67000000` | `1.00500000` | `1.34000000` | `$0.134` / `$0.201` / `$0.268` |

- **变更联动纪律**：今后若调整 `13` 或 `16` 的 `rate_multiplier`，必须同步按 `目标实扣 ÷ 新倍率` 更新 `image_price_1k / 2k / 4k`，避免生图价格随文本倍率被误打折或翻倍。

## 4. 奖励卡（eToken）用户侧展示红线

- 用户侧 API、前端页面（个人空间/卡片详情/透明化展示）、广播与中英文邮件均**禁止暴露等效卡面金额字段**（`max_covered_cost`、`used_covered_cost`、`reserved_covered_cost`、`covered_cost`、`remaining_cost_after`），仅向用户展示 `eToken` 流水与余额。
- 管理后台（用户数据面板、发放奖励卡、备注列及邮箱/用户名切换视图）与后端双口径核算逻辑保持完整可见。
