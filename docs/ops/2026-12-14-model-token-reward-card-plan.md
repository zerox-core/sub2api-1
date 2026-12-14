# Sub2API 执行计划：定向模型 Token 奖励卡（含 3D 全息卡包与邮箱/站内双渠道推送）

- **日期**：2026-12-14
- **适用基线**：`fix/zcode-prompt-cache` @ `88edfcc9b`（线上镜像 `sub2api-ag-quota:zcode-cache-88edfcc9b`）
- **审批状态**：已通过本地 Codex CLI（`gpt-6.3-astra` / `high` 推理）只读架构评审（Approve with required changes，全部 8 项 P0 修正已纳入本计划）

---

## 一、核心业务规则与架构原则

> **核心原则**：奖励卡不是“事后免费减免标记”，而是一种**有模型范围、可原子预留、可同事务结算、可对账**的独立支付额度。

1. **绑定与优先级**
   - 绑定到用户账号（`user_id`），用户无需更换 API Key，名下任意具备对应分组权限的 Key 均可触发。
   - 扣费优先级：**① 定向模型 Token 奖励卡 → ② 当前分组原有支付方式（订阅额度或用户余额）**。
   - 多张同模型奖励卡消费顺序：`ORDER BY priority DESC, expires_at ASC NULLS LAST, id ASC`。
   - 卡片支持两种发放态：`pending_claim`（待用户在弹窗/卡包点领取后激活并开始计时）或直接 `active`（发放即生效）。
2. **零余额可用 & 防并发透支**
   - 允许余额为 `$0`（或有效订阅额度已耗尽但仍具分组访问资格）的用户，使用可全额覆盖本次请求的奖励卡正常调用目标模型。
   - 禁止通过奖励卡绕过：用户禁用状态、API Key 禁用/过期/总额/5h-1d-7d 窗口限额、分组白名单、平台配额上限（余额模式）、并发及 RPM 限制。
3. **Token 整数单位与折算权重（首版默认）**
   - 内部统一使用整数 `units` 计量，避免大量小请求通过浮点舍入白嫖缓存：
     - `1 奖励 Token = 10 units`
     - `Input / Output / CacheCreation Tokens`：`10 units / token`（`1×`）
     - `CacheRead Tokens`：`1 unit / token`（`0.1×`）
   - 图片、视频、语音、搜索附加费首版不走奖励卡抵扣（仍走原有付费路径）。
   - 若单次请求超出卡内剩余额度：先耗尽当前卡（并顺延下一张同模型有效卡），仍不足的部分按剩余 Token 对应的精确价目明细折算 `ActualCost`，回落到用户订阅或余额；零余额用户若无法覆盖整次请求上界，则在预留阶段直接限制最大输出或拒绝。

---

## 二、数据库设计与 SQL 迁移（遵循现有 Go Embed SQL 机制）

> 仓库通过 `backend/migrations/migrations.go` 加载 SQL 并维护 `schema_migrations`，不使用 Atlas 替代线上迁移；同时同步维护 `backend/ent/schema/`。当前最高编号为 `242`（实施前再确认一次）。

### 1. `backend/migrations/243_add_model_token_cards.sql`
- **`user_model_token_cards`**（奖励卡主表）
  - 核心字段：`id`, `user_id`, `title`, `theme` (`obsidian-gold` / `holo-prism` / `cyber-cyan`), `source` (`admin_grant` / `redeem_code`), `grant_operation_id`
  - 范围与额度：`model_patterns JSONB`, `platforms JSONB`, `total_units BIGINT`, `used_units BIGINT`, `reserved_units BIGINT`, `priority INT`, `weight_policy_version INT`
  - 状态与时间：`status` (`pending_claim` / `active` / `exhausted` / `expired` / `revoked`), `starts_at`, `expires_at`, `claimed_at`, `revoked_at`, `created_by`, `created_at`, `updated_at`
  - 强约束：`CHECK (total_units > 0)`, `CHECK (used_units >= 0)`, `CHECK (reserved_units >= 0)`, `CHECK (used_units + reserved_units <= total_units)`
- **`user_model_token_card_reservations`**（请求级原子预留表）
  - 字段：`id`, `reservation_id UNIQUE`, `card_id`, `user_id`, `api_key_id`, `request_id`, `estimated_model`, `reserved_units`, `settled_units`, `status` (`reserved` / `settled` / `released` / `expired`), `expires_at`, `created_at`, `settled_at`
- **`user_model_token_card_ledgers`**（消费流水表）
  - 字段：`id`, `card_id`, `user_id`, `api_key_id`, `request_id`, `reservation_id`, `usage_log_id NULL`, `requested_model`, `effective_billing_model`, `units_deducted`, `token_breakdown JSONB`, `covered_cost NUMERIC(20,8)`, `remaining_after`, `created_at`
  - 幂等唯一键：`UNIQUE (request_id, api_key_id, card_id)`（兼容单请求跨多卡消耗）

### 2. `backend/migrations/244_add_reward_usage_log_fields.sql`
- 扩展 `usage_logs`：
  - `effective_billing_model VARCHAR`
  - `gross_actual_cost NUMERIC(20,8)`（奖励抵扣前倍率后费用）
  - `reward_covered_cost NUMERIC(20,8)`（奖励卡实际抵扣金额）
  - `reward_units_used BIGINT`（消耗的奖励额度）
  - `billing_status VARCHAR`（明确区分 `settled` / `failed` / `pending_reconcile`）
- **关键修复**：`backend/internal/repository/usage_log_repo.go:30` 原有 `ul.actual_cost > 0` 成功请求过滤条件必须改为基于 `billing_status`（兼容历史行），防止全额抵扣（`actual_cost = 0`）请求从平台和用户统计中消失。

### 3. `backend/migrations/245_add_reward_notifications.sql`
- **`user_notifications`**（独立个人站内通知表，避免普通公告全员广播与 20 分钟缓存限制）
  - 字段：`id`, `user_id`（建索引）, `event_type`, `title`, `content`, `notify_mode` (`silent` / `popup`), `metadata JSONB`, `read_at`, `created_at`, `expires_at`
- **`reward_notification_outbox`**（事务邮件发件箱）
  - 字段：`id`, `card_id`, `user_id`, `event_type`, `recipient_policy` (`login_email` / `notify_emails` / `both`), `recipients JSONB`, `status` (`pending` / `sent` / `failed`), `retry_count`, `next_retry_at`, `last_error`, `created_at`, `sent_at`
  - 唯一防重约束：`UNIQUE (card_id, event_type)`

---

## 三、后端核心集成路径与风控

### 1. 两阶段准入与原子预留
- **鉴权放行放宽**（`backend/internal/server/middleware/api_key_auth.go:193-267`、`api_key_auth_google.go:150-207`）：
  - 用户余额为 `0` 或订阅额度耗尽时，若存在任意 `active` 且未过期的奖励卡，允许延迟到网关模型解析阶段再做判定。
- **网关预检与预留**（`billing_cache_service.go:735-782`、`gateway_inflight_reservation.go:45-95`）：
  - 解析出 `EffectiveBillingModel` 后，按优先级锁定匹配卡并原子增加 `reserved_units`。
  - 若奖励卡足以覆盖本次请求上界且用户零余额，直接豁免 `MinimumBalanceReserve` 与余额在途预留；若预留不足且用户无余额，则拒绝或压低上游 `max_tokens` 上限。
  - 若推理失败未产生用量，立即释放预留；流式中断且已产生用量，按实际用量结算。

### 2. 单事务统一结算与异步保障
- **权威扣费入口**：`backend/internal/repository/usage_billing_repo.go`（`repo.Apply()`）。
  - 在同一 PostgreSQL 事务内完成：`claimUsageBillingKey` → 校验并核销 `reservation_id` → 扣减 `user_model_token_cards.used_units` / 释放 `reserved_units` → 写入 `user_model_token_card_ledgers` → 仅对剩余未覆盖费用扣减用户余额或订阅 → 保留 `GrossActualCost` 累加 API Key 额度与 `user_platform_quotas`。
  - **禁用降级路径**：携带奖励卡预留/命中的请求严禁回落到无事务的 `postUsageBilling()`。
- **高可靠异步任务与 WebSocket**：
  - 奖励卡请求的记账必须调用 `gateway_handler.go:2552` 的 `submitMandatoryUsageRecordTask`，禁止在队列压力下被静默丢弃；配套定时任务回收超时未结算的 `reserved` 记录。
  - 首版覆盖 Anthropic、OpenAI Chat、OpenAI Responses、Gemini 的 HTTP 入口；WebSocket 需改为 `BeforeTurn`/`AfterTurn` 逐轮预留后再启用奖励卡。

---

## 四、双渠道消息推送机制

### 1. 邮件通道（复用 `NotificationEmailService`）
- 在 `backend/internal/service/notification_email_service.go` 新增事件 `reward_card.granted` 及中英双语卡片样式 HTML 模板。
- 发卡事务同事务写入 `reward_notification_outbox`，后台 Worker 异步消费发送（SMTP 异常只进重试队列，不阻断发卡）。
- 收件人解析复用 `balance_notify_service.go:303` `filterVerifiedEmails()` 与 `isReservedEmail()`（过滤 OAuth 合成邮箱），忽略大小写去重，并严格区分**用户个人通知邮箱（`NotifyEmailEntry`）**与**站点管理员配额告警邮箱**，遵守该事件的退订开关。

### 2. 站内通道（`user_notifications` + 复用公告铃铛 UI）
- 发卡事务同时写入一条 `notify_mode = popup` 的 `user_notifications` 记录，携带 `metadata`: `{"type":"reward_card.granted","card_id":1024,"theme":"holo-prism","action":"claim"}`。
- 前端独立拉取个人通知未读数，并在用户登录、页面激活（visibilitychange）、打开铃铛或 SSE 推送时即时拉取（**不受公告 20 分钟节流影响**），与普通公告共用全局弹窗队列防止重叠加弹窗。
- 严格解耦三个状态：**消息已读（点击关闭/查看）≠ 卡片已领取（点击开箱按钮调用原子领取接口）≠ 卡片已耗尽**。

---

## 五、前端架构与 3D 全息动效设计

- **技术栈**：全部复用现有 `Vue 3.5 + Tailwind CSS 3.4 + @vueuse/core (useMouseInElement) + @lobehub/icons (ModelIcon.vue)`，零新增重型 3D 库。
- **页面与入口**：
  - 新增 `frontend/src/views/user/RewardCardsView.vue`（路由 `/reward-cards`，侧边栏 `AppSidebar.vue` 与「我的订阅 / 兑换码」同级）。
  - `DashboardView.vue` 增加有效奖励额度摘要与待领取横幅；`UsageView.vue` 展示每笔请求的奖励卡抵扣金额与消耗 Token；`ProfileView.vue` 增加奖励邮件通知策略偏好；管理后台新增发卡表单（选用户、模型、Token 额度、有效期、皮肤、邮件策略）。
- **组件结构**（`frontend/src/components/rewards/`）：
  - `RewardCardHolographic.vue`：标准卡比例 `aspect-[1.586/1]`，`useMouseInElement` 驱动 `perspective(1000px) rotateX/Y` + `mix-blend-mode: color-dodge` 镭射流光层 + `@property` 流光描边；左上角显示模型图标与目标模型标签，中部带滚动数字与渐变余量条（`<15%` 琥珀脉冲），耗尽自动切换灰阶印章态。
  - `RewardCardClaimModal.vue`：开箱弹窗（卡套抽出 → 点击拆封发起原子领取 API → `rotateY(180deg)` 翻转 + 轻量星尘粒子 → 确认收下入库），支持跳过动效与 `prefers-reduced-motion`，领取失败保持可重试状态。

---

## 六、分阶段实施清单与验收标准

| 阶段 | 核心交付 | 关键验收点 |
|---|---|---|
| **Phase 1：数据模型与卡生命周期** | `migrations/243` + Ent Schema + `model_token_card_service.go` + 用户/管理端 CRUD 与原子领取 API | 重复发放幂等、并发重复领取仅成功一次、越权访问拦截、过期状态流转 |
| **Phase 2：计费核心与并发保护** | `model_token_card_matcher/reservation/billing.go` + 鉴权两阶段放行 + `repo.Apply()` 同事务结算 | 100 并发争抢小额卡无超扣、零余额足额放行/不足拒绝或限流、API Key/平台配额不被绕过、多卡按优先级顺序扣减 |
| **Phase 3：用量日志与对账** | `migrations/244` + `usage_log*.go` + 统计过滤改造 + 异常预留超时回收任务 | `GrossActualCost = RewardCoveredCost + SubscriptionCharged + BalanceCharged` 恒等；全额抵扣请求在统计报表完整可见 |
| **Phase 4：双渠道通知** | `migrations/245` + `NotificationEmailService` 扩展 + `user_notifications` + Outbox Worker | 三种邮箱策略精准去重、OAuth 占位邮箱过滤、SMTP 失败不影响发卡且可重试 |
| **Phase 5：前端 3D 卡包与管理台** | `RewardCardsView.vue` + 全息卡/开箱弹窗组件 + 铃铛/首页/用量联动 + 后台发卡页 | PC 3D 视差与移动端触摸反馈正常、关闭弹窗不误领取、个人通知实时触达不受 20 分钟公告节流影响 |
| **Phase 6：回归压测与灰度上线** | 14 项必测场景回归 + 三开关配置（发卡 / 消费 / 通知） | 功能开关关闭时原计费路径行为 100% 不变；已预留请求在关闭消费开关后仍可正常完成结算 |
