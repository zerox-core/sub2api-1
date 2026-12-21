# 01. 出口路由、代理与 IP 质量策略

## 1. 渠道出口分层原则

1. **第三方中转 `apikey` 渠道（一律东京直连，`proxy_id = NULL`）**
   - 覆盖上游：`api.zyuou.com`、`wocnm.xyz`、`1for.cc` 等全部第三方 API Key 渠道。
   - 理由：东京直连 200 Mbps 带宽，实测握手延迟 `290-550 ms`（比走代理快 `2x-6x`），且第三方中转不依赖住宅 IP。

2. **本地自建上游（一律东京直连）**
   - `#45 Copilot直连`：指向东京同网络容器 `http://copilot-api:4141/v1`（`llm-copilot` 直连 GitHub Copilot）。
   - `/audio/` 路由：由东京 Nginx 反向代理回北京 `https://152.136.204.41/audio/`。

3. **Google AI Studio 官方接口（`#46`，必须走 `#2 mihomo-yk-jp`）**
   - 原因：东京腾讯云 IP `43.165.176.55` 为广播 IP，Google GeoIP 会返回 `400 FAILED_PRECONDITION (User location is not supported for the API use.)`。
   - 保持 `proxy_id = 2`（`llm-mihomo-gemini`），切勿直接清空代理。

4. **OpenAI OAuth Plus 号池（A/B 分流，禁止一次性全切单 IP）**
   - 现状采用对半分流观察：
     - **东京直连组**（`proxy_id = NULL`）：`#69`、`#73`、`#76`、`#80`
     - **代理对照组**（`proxy_id = 5`，`llm-mihomo-ag61-auto`）：`#71`、`#75`、`#81` 及冷却中的 `#68/#72/#74/#78/#79`
   - 原则：直连组稳定运行 1-2 周且无 403/CF 盾/批量掉号后，再决定是否扩大直连比例。

## 2. 常用出口测试接口

- **IP 纯净度与属性**：`https://my.ippure.com/v1/info`（关注 `fraudScore`、`isResidential`、`isBroadcast`、`asOrganization`）
- **ChatGPT 实际出口与 CF 节点**：`https://chatgpt.com/cdn-cgi/trace`（核对 `ip=` 与 `colo=`）
- **官方 API 握手连通性**：`https://api.openai.com/v1/models`、`https://generativelanguage.googleapis.com/v1beta/models`、`https://api.anthropic.com/v1/messages`

## 3. 静态家宽（ISP）升级判断标准

- 仅当 OAuth 号池扩展到 10+ 个，或直连组出现持续风控/验证码/掉号时才采购。
- 必须采购 **独享静态 ISP / 双 ISP 固定 IP**（日本或美国），严禁使用按流量计费的动态轮换家宽（频繁换 IP 会导致 OAuth 会话失效）。
- 采购后仅绑定 **OAuth 号池 + `#46` AIStudio**，第三方 `apikey` 与 `#45` Copilot 继续保留东京直连。
