# 05. 补号与号池维护规范（OpenAI OAuth Plus）

本规范定义 `api.zeroxcore.tech` 新增 OpenAI OAuth Plus 账号（补号）、分组挂载、出口分配及坏号下线的标准流程。

## 1. 补号触发时机

- 监控告警邮箱 `zeroxcore@qq.com` 收到额度告警或号池异常通知。
- 可用 Plus 号中 `codex_5h_used_percent = 100` 占比过高，导致请求频频回落到低并发兜底账号（触发 `429 gateway_queue_full`）。
- 巡检发现现有账号出现 `status = 'error'`、封号、或 `subscription_expires_at` 临近到期。
- 常用采购入口：云猫寄售小店 `https://catfk.com/shop/Q4C5A6Q1`（本机 Clash Verge Rev 已持久化 `DOMAIN-SUFFIX,catfk.com,YKKCLOUD`）。

## 2. 标准入库配置（`sub2api-data` JSON 导入）

收到用户提供的 `sub2api-data` JSON 后，在 `zeroxcore-tokyo` 的 `sub2api-postgres` 中按以下基线入库（全程通过脚本传参，**严禁在聊天或日志中打印任何 `access_token` / `refresh_token` / `id_token`**）：

1. **去重检查**：先按 `name`（邮箱）查询 `accounts` 表，避免重复导入；若已存在则按需更新凭据并恢复 `status = 'active'`、`schedulable = true`。
2. **账号基础字段**：
   - `platform = 'openai'`、`type = 'oauth'`
   - `status = 'active'`、`schedulable = true`
   - `concurrency = 10`、`priority = 1`
3. **分组绑定（`account_groups`，必须全部挂载）**：
   - `13`：`codex-低价`
   - `16`：`codex_PRO`
   - `47`：`无限跑`
4. **`extra` 必配参数**：
   - `privacy_mode`: `"training_off"`
   - `openai_oauth_responses_websockets_v2_enabled`: `true`
   - `openai_oauth_responses_websockets_v2_mode`: `"ctx_pool"`
   - `openai_long_context_billing_enabled`: `false`
5. **出口路由分配（默认静态 ISP `#6`）**：
   - 新导入的 OpenAI OAuth Plus 账号默认绑定 `proxy_id = 6`（`#6 iproyal-jp-isp`，故障备用已配置 `backup_proxy_id = 5`）。
   - 后续如增购第二条静态 ISP，按各条静态 ISP 上活跃号数量均衡分配，避免把 OAuth 号重新放回数据中心直连 IP。

## 3. 入库后四项必检验收

1. **表数据回读**：`SELECT` 回读新账号的 `id`、`status`、`schedulable`、`concurrency`、`priority`、`proxy_id` 及 `account_groups`（确认 `13/16/47` 均已写入）。
2. **订阅校验**：核对 `plan_type = 'plus'` 与 `subscription_expires_at` 到期日期，向用户汇报新号 ID 与到期日。
3. **用量同步确认**：确认 `codex_5h_used_percent`、`codex_7d_used_percent` 正常刷新，无 401/403 认证报错。
4. **坏号清理**：对长期 `status = 'error'` 或已失效的旧号，先在后台释放其粘性会话，再将 `schedulable = false` 下线，避免拖慢路由切号。
