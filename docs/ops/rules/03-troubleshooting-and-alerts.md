# 03. 排障剧本与告警巡检

## 1. 延迟突增排查顺序

遇到某段时间首字慢或总耗时高时，按以下顺序 30 秒定位：

1. **先查宿主资源与容器状态**：
   - `ssh zeroxcore-tokyo "uptime && free -m && sudo docker ps --format 'table {{.Names}}\t{{.Status}}'"`
   - 正常基线：load < 1.0，可用内存 > 800 MiB，Swap < 100 MiB。
2. **再查 `usage_logs` 的上下文规模与推理档位**：
   - 核对 `input_tokens`、`cache_read_tokens`、`output_tokens`、`reasoning_effort`、`first_token_ms`、`duration_ms`。
   - 若单会话上下文超过 `300K-400K` 且 `reasoning_effort = high`，首字 `10-28s` 属于上游 prefill + 深度推理正常现象，需同时看输出 TPS（40+ tok/s 即正常）。
3. **最后核对出口代理与错误日志**：
   - 区分命中账号是东京直连（`proxy_id IS NULL`）还是 Mihomo 代理（`proxy_id = 5`），并排查 `ops_error_logs` 是否有上游 429 重试切号。

## 2. 常见 `ops_error_logs` 报错判读

| 状态码 / 错误码 | 归属 | 典型原因与处理 |
| --- | --- | --- |
| `400 invalid_prompt` | 上游 OpenAI | Prompt 或系统提示词触发官方安全分类器；与网关/代理无关，提示用户调整措辞或新开会话。 |
| `429 gateway_queue_full` | Sub2API 网关 | 上游号池集中触发额度 429 切号时，兜底账号（如低并发 `apikey` 渠道）排队槽位被打满；可适当提高兜底账号 `concurrency` 或补充可用 OAuth 号。 |
| `429 The usage limit has been reached` | 上游 OpenAI | 单个 Plus 账号 5h/7d 窗口耗尽，网关会自动切号恢复（`status_code = 200` 表示已自动恢复）。 |
| `400 FAILED_PRECONDITION (User location...)` | Google AI Studio | 走了腾讯云广播 IP 直连；检查 `#46` 是否仍绑定 `proxy_id = 2`。 |

## 3. 告警邮件与 SSL 证书

- **监控告警邮箱**：`zeroxcore@qq.com`（SMTP `smtp.qq.com:465` SSL，`account_quota_notify_enabled = true`，`ops_email_notification_config.alert` 已开启，`rate_limit_per_hour = 10`）。
- **SSL 证书**：Let's Encrypt ECDSA（`api.zeroxcore.tech`），由 `certbot.timer` 自动续期；修改 Nginx 配置前必须备份并执行 `sudo nginx -t` 后再 `reload`。
- **Redis 检查**：`sudo docker exec sub2api-redis env -u REDISCLI_AUTH redis-cli PING`。
