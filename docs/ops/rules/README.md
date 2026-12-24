# ZeroX Core Sub2API 运维规则与手册

本目录是 `api.zeroxcore.tech` 生产集群（东京主节点 + 北京副节点）的唯一运维基准文档，所有部署、路由变更、补号、排障与账号操作均须遵循本目录规范。

## 1. 双机生产拓扑

| 节点 | SSH 别名 | 公网 IP | 规格 / 带宽 | 职责范围 |
| --- | --- | --- | --- | --- |
| **东京主节点** | `zeroxcore-tokyo` | `43.165.176.55` | 2 vCPU / 2 GB RAM (+2 GB Swap) / 200 Mbps | `api.zeroxcore.tech` 全量流量、Sub2API、PostgreSQL、Redis、5 个 Mihomo 出口容器、`llm-copilot`、Let's Encrypt SSL |
| **北京副节点** | `zeroxcore` | `152.136.204.41` | 5 Mbps 出站 | 其余 12 个子域名（`www/@/dl/admin/hub/hermes/dsh/diary/beiwo/rtc/shizun/reverse-tutor`）及 `/audio/` (`127.0.0.1:8790` `uvicorn`) |

## 2. 东京核心容器清单（网络：`llm-hub_llmnet`）

| 容器名 | 镜像 / 用途 | 内存限制 | 备注 |
| --- | --- | --- | --- |
| `sub2api` | `sub2api-ag-quota:admin-users-panel-20261224` | `768m` | 核心网关（Go 嵌入前端，监听 `127.0.0.1:8080`；后续发版统一基于 `sub2api-runtime-base:alpine3.21` 扁平构建） |
| `sub2api-postgres` | `postgres:18-alpine` | - | 库名 `sub2api`，用户 `sub2api` |
| `sub2api-redis` | `redis:8-alpine` | - | 无密码；执行 `redis-cli` 时需 `env -u REDISCLI_AUTH` |
| `llm-copilot` | `llm-hub-copilot-api:patching-20261130` | `192m` | 网络别名 `copilot-api`，监听 `4141`，东京直连 |
| `llm-mihomo` | `metacubex/mihomo:latest` (`proxy #1`) | `128m` | 别名 `mihomo`，端口 `7890` |
| `llm-mihomo-gemini` | `metacubex/mihomo:latest` (`proxy #2`) | `128m` | 端口 `7890`，用于 `#46` Google AI Studio |
| `llm-mihomo-fast` | `metacubex/mihomo:latest` (`proxy #3`) | `128m` | 端口 `7890` |
| `llm-mihomo-google-hk` | `metacubex/mihomo:latest` (`proxy #4`) | `128m` | 端口 `7890` |
| `llm-mihomo-ag61-auto` | `metacubex/mihomo:latest` (`proxy #5`) | `128m` | 端口 `7890`，OpenAI OAuth 代理对照组 |

## 3. 规则文件索引

- [01-routing-and-proxies.md](./01-routing-and-proxies.md) - 出口路由分层、代理策略、IP 质量实测与家宽升级标准
- [02-deploy-and-sync.md](./02-deploy-and-sync.md) - Git 仓库同步、前后端打包发布、容器回滚与数据库变更规范
- [03-troubleshooting-and-alerts.md](./03-troubleshooting-and-alerts.md) - 延迟/报错排障剧本、邮件告警配置与证书续期检查
- [04-security-redlines.md](./04-security-redlines.md) - 安全红线、只读先行与变更回读验证纪律
- [05-account-replenishment.md](./05-account-replenishment.md) - OpenAI OAuth Plus 补号入库标准、分组挂载、A/B 出口分配与坏号下线
- [06-group-pricing-and-image-routing.md](./06-group-pricing-and-image-routing.md) - OpenAI 分组分层定价、API Key 兜底队列、长上下文计费、生图原价配置与奖励卡口径红线
