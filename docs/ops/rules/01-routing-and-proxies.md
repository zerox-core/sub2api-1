# 01. 出口路由、代理与 IP 质量策略

## 1. 渠道出口分层原则

1. **第三方中转 `apikey` 渠道（一律东京直连，`proxy_id = NULL`）**
   - 覆盖上游：`api.zyuou.com`、`wocnm.xyz`、`1for.cc` 等全部第三方 API Key 渠道。
   - 理由：东京直连 200 Mbps 带宽，实测握手延迟 `290-550 ms`（比走代理快 `2x-6x`），且第三方中转不依赖住宅 IP。

2. **本地自建上游（一律东京直连）**
   - `#45 Copilot直连`：指向东京同网络容器 `http://copilot-api:4141/v1`（`llm-copilot` 直连 GitHub Copilot）。
   - `/audio/` 路由：由东京 Nginx 反向代理回北京 `https://152.136.204.41/audio/`。

3. **Google AI Studio 官方接口（`#46`，走 `#6 iproyal-jp-isp`）**
   - 原因：东京腾讯云 IP `43.165.176.55` 为广播 IP，Google GeoIP 会返回 `400 FAILED_PRECONDITION (User location is not supported for the API use.)`。
   - 当前统一绑定 `proxy_id = 6`（`#6 iproyal-jp-isp`，实测 `333 ms` 返回 75 模型；`#2 mihomo-yk-jp` 保留为备用），切勿直接清空代理。

4. **OpenAI OAuth Plus 号池（统一走 `#6 iproyal-jp-isp` 静态 ISP）**
   - 当前全部 21 个 `type = 'oauth'` 账号统一绑定 `proxy_id = 6`（`#6 iproyal-jp-isp`，日本静态 ISP `175.29.20.55:12323`，IPPure `fraudScore = 9`，`backup_proxy_id = 5`）。
   - 原则：不再将 OAuth 号池放到腾讯云数据中心直连（此前 `#80` 在直连期间出现 `401 Token revoked`）；单条静态 ISP 建议控制活跃并发号数量，后续扩池或增购第二条静态 ISP 时按静态 ISP 条目均衡分配。

## 2. 常用出口测试接口

- **IP 纯净度与属性**：`https://my.ippure.com/v1/info`（关注 `fraudScore`、`isResidential`、`isBroadcast`、`asOrganization`）
- **ChatGPT 实际出口与 CF 节点**：`https://chatgpt.com/cdn-cgi/trace`（核对 `ip=` 与 `colo=`）
- **官方 API 握手连通性**：`https://api.openai.com/v1/models`、`https://generativelanguage.googleapis.com/v1beta/models`、`https://api.anthropic.com/v1/messages`
- **命令行测试注意**：Python `urllib.request.ProxyHandler` 对 `#6` 的 `CONNECT` 鉴权不会预发 `Proxy-Authorization`（会报 `403`），CLI 探测请使用 `curl -x http://...` 或 `curl -x socks5h://...`（Go `sub2api` 原生正常）。

## 3. 静态家宽（ISP）运维与续费

- **当前线上配置**：`#6 iproyal-jp-isp`（`175.29.20.55:12323`，`expires_at = 2027-01-20 23:59:59+08`，`expiry_warn_days = 7`，`backup_proxy_id = 5`，100 GB / 30 天 FUP）。
- **采购与隔离红线**：严禁使用按流量计费的动态轮换家宽（频繁换 IP 会导致 OAuth 会话失效）；静态 ISP 仅绑定 **OAuth 号池 + `#46` AIStudio**，第三方 `apikey` 与 `#45` Copilot 继续保留东京直连以节省流量与降低延迟。
