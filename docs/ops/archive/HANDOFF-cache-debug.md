# Antigravity Gemini 缓存诊断 — 抓包交接单

> 交接时间：2026-10-25 20:35（服务器时间 CST）
> 目标：抓取同一会话连续两轮 `gemini-3.8-flash` 的**转换后上游请求体**，定位 Gemini 隐式缓存只命中前约 6.6 万 token 的原因。

---

## 一、背景（新窗口只需读这段）

- 近两天 Claude Desktop（`claude-cli/2.1.308`，key 105）走 Gemini 3.8 Flash 时，缓存命中率仅 **8%~14%**；同一账号、同一模型的 DSH 客户端（走 Responses → Gemini 原生链路）命中率 **86%~92%**。
- 逐请求数据：大会话输入从 21.3 万涨到 22.7 万 token，`cache_read` 却冻结在 **~66,200**；同一轮的重试（18:07:19，账号 52）出现过 `input=0 / cache=313,393` 的整段命中。
- 结论方向：**缓存本身可用**，问题在相邻两轮请求的前缀从某个固定位置开始不一致；需要看真实转换结果。

---

## 二、已经准备好的东西（不要重复构建）

| 项目 | 路径 / 说明 |
| :--- | :--- |
| 本地干净 worktree | `F:\sub2api-debug`（detached HEAD `94ffabe97`，与生产镜像同源） |
| 诊断二进制 | `F:\sub2api-debug\sub2api-cache-debug`（119 MB，linux/amd64，已带 embed 前端） |
| 诊断补丁 | `backend/internal/service/antigravity_debug_dump.go`（新增）+ `antigravity_gateway_claude.go` 转换后一行调用 |
| 对比工具 | `F:\sub2api-debug\tools\diff_bodies.py`，用 `py -I` 运行 |
| 生产服务器 | `ssh zeroxcore`（152.136.204.41，ubuntu） |
| 运行目录 | `/home/ubuntu/sub2api` |
| 构建目录 | `/home/ubuntu/sub2api-build` |
| 当前生产镜像 | `sub2api-ag-quota:waf-fallback-94ffabe97` |
| 临时镜像名 | `sub2api-ag-quota:cache-debug` |

**未部署、未改动生产 compose。** 当前生产容器仍是原镜像。

---

## 三、冷却状态

- 账号 34：18:07 报 429（resets in 2h53m）→ 约 **21:00** 恢复。
- 账号 52：18:42 报 429（resets in 4h24m）→ 约 **23:06** 恢复。
- 抓包用账号 34 即可，21:00 之后开始。

确认是否恢复（可选）：

```bash
cd /home/ubuntu/sub2api && PW=$(grep -E '^POSTGRES_PASSWORD=' .env | cut -d= -f2-) && sudo docker exec -e PGPASSWORD="$PW" sub2api-postgres psql -U sub2api -d sub2api -c "
select to_char(created_at at time zone 'Asia/Shanghai','MM-DD HH24:MI') t, account_id, status_code
from ops_error_logs where account_id=34 and status_code=429 and created_at > now() - interval '2 hours';"
```

---

## 四、执行步骤

### 1. 上传二进制并构建临时镜像

```bash
scp F:/sub2api-debug/sub2api-cache-debug zeroxcore:/home/ubuntu/sub2api-build/
```

```bash
ssh zeroxcore 'cd /home/ubuntu/sub2api-build && printf "%s\n" "FROM sub2api-ag-quota:waf-fallback-94ffabe97" "COPY --chown=sub2api:sub2api sub2api-cache-debug /app/sub2api" > Dockerfile.cache-debug && sudo docker build -f Dockerfile.cache-debug -t sub2api-ag-quota:cache-debug .'
```

### 2. 切镜像并开启转储

```bash
ssh zeroxcore 'cd /home/ubuntu/sub2api && sudo cp -n docker-compose.yml docker-compose.yml.bak-cache-debug && sudo sed -i "s|image: sub2api-ag-quota:.*|image: sub2api-ag-quota:cache-debug|" docker-compose.yml && sudo sed -i "/GOMEMLIMIT=512MiB/a\      - SUB2API_DEBUG_GATEWAY_BODY=/tmp/antigravity_debug" docker-compose.yml && sudo docker compose up -d sub2api && sleep 6 && sudo docker ps --filter name=^sub2api$ --format "{{.Image}} {{.Status}}" && curl -s -o /dev/null -w "health=%{http_code}\n" http://127.0.0.1:8080/health'
```

### 3. 让用户发两轮 Gemini 请求

- 在 Claude 里把模型切到 `gemini-3.8-flash`，**同一个会话连续发两轮**（不要换会话、不要切模型、不要切账号）。
- 等两轮都成功返回后再继续。转储文件：容器内 `/tmp/antigravity_debug.antigravity.log`。

### 4. 拉回转储

```bash
ssh zeroxcore 'sudo docker cp sub2api:/tmp/antigravity_debug.antigravity.log /home/ubuntu/ag_dump.log && ls -lh /home/ubuntu/ag_dump.log'
scp zeroxcore:/home/ubuntu/ag_dump.log F:/sub2api-debug/ag_dump.log
```

### 5. 对比（取最后两条）

```bash
py -I F:/sub2api-debug/tools/diff_bodies.py F:/sub2api-debug/ag_dump.log
```

输出会给出两条请求的 meta，以及**第一处内容不一致的行号 + 上下文**。

### 6. 立即回滚（务必执行）

```bash
ssh zeroxcore 'cd /home/ubuntu/sub2api && sudo cp docker-compose.yml.bak-cache-debug docker-compose.yml && sudo docker compose up -d sub2api && sleep 6 && sudo docker ps --filter name=^sub2api$ --format "{{.Image}} {{.Status}}" && curl -s -o /dev/null -w "health=%{http_code}\n" http://127.0.0.1:8080/health'
```

清理（确认回滚成功后再做）：

```bash
ssh zeroxcore 'rm -f /home/ubuntu/ag_dump.log /home/ubuntu/sub2api-build/sub2api-cache-debug /home/ubuntu/sub2api-build/Dockerfile.cache-debug && sudo docker rmi sub2api-ag-quota:cache-debug || true'
```

---

## 五、拿到 diff 后看什么

1. **第一处不一致的位置**：是 systemInstruction、tools，还是 contents 里某条历史消息？
2. 如果差异含 `thought` / `thoughtSignature`：说明 Claude 历史里的 thinking 块在破坏缓存 → 修复方向是 Gemini 模型下把历史 thinking 降级为普通文本或统一用 `skip_thought_signature_validator`。
3. 如果差异是 `sessionId` 或 `requestId`：说明上游按会话/请求分桶 → 修复方向是对 Gemini 模型不再透传 sessionId。
4. 如果差异是 `<system-reminder>`/环境信息一类文本：属于客户端注入，需要考虑在转换层做归一化。

---

## 六、恢复生产镜像（若中途出问题）

```bash
ssh zeroxcore 'cd /home/ubuntu/sub2api && grep -n "image: sub2api" docker-compose.yml'
# 期望看到：image: sub2api-ag-quota:waf-fallback-94ffabe97
```

如需强制指定：

```bash
ssh zeroxcore 'cd /home/ubuntu/sub2api && sudo sed -i "s|image: sub2api-ag-quota:.*|image: sub2api-ag-quota:waf-fallback-94ffabe97|" docker-compose.yml && sudo docker compose up -d sub2api'
```

---

## 七、注意事项

- 转储会写入请求体（仅 antigravity 链路的流量，即自用组的请求），抓完立即删除。
- 不要用当前 `F:\sub2api` 工作区构建：里面有未提交的其它改动，会把无关变更带上线。
- compose 改动前已备份为 `docker-compose.yml.bak-cache-debug`，回滚用备份而不是手改。
