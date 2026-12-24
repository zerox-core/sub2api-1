# 02. 仓库同步、构建发布与回滚规范

## 1. Git 仓库与分支基准

- 远端仓库：`origin` -> `https://github.com/zerox-core/sub2api-1.git`
- 上游仓库：`upstream` -> `https://github.com/Wei-Shaw/sub2api.git`
- 本地开发主工作区：`F:\sub2api-zcode-cache`（当前活跃生产分支 `feat/model-token-reward-card`）
- **同步纪律**：
  - 每次向生产发布镜像前，必须先将所有真实业务改动提交并推送到 `origin`，确保 GitHub 仓库与东京线上运行镜像一一对应。
  - 严禁把临时调试脚本、Shell 重定向残留文件、`.local-dev-data/`、`frontend/.portal-qa/`、任何 `.env` 或密钥备份文件加入 Git。
  - Windows 本地推送 GitHub 如遇直连超时，显式通过本地代理执行：
    `git -c http.proxy=http://127.0.0.1:37830 -c https.proxy=http://127.0.0.1:37830 push origin <branch>`

## 2. Sub2API 生产构建与部署流程

`api.zeroxcore.tech` 前端页面通过 Go `-tags embed` 打包进后端二进制，**任何前端改动都必须重新构建前端并重编 Go 镜像**。

1. **备份当前配置**：
   - 在东京 `/home/ubuntu/sub2api/` 先备份 `docker-compose.yml`（例如 `docker-compose.yml.bak_YYYYMMDD`）。
2. **构建带时间戳的新镜像**：
   - 使用语义化版本标签（例如 `sub2api-ag-quota:<feature>-YYYYMMDD`），不覆盖旧标签以便秒级回滚。
3. **切换并验证**：
   - 更新 `docker-compose.yml` 镜像标签并 `sudo docker compose up -d --no-deps sub2api`（不触碰 PostgreSQL 与 Redis）。
   - 必须验证：`curl -fsS https://api.zeroxcore.tech/health` 返回 `200`，检查 `sudo docker logs --tail 50 sub2api` 无启动报错，并完成一次真实对话/接口冒烟测试。
4. **秒级回滚**：
   - 若新版本异常，直接恢复备份的 `docker-compose.yml` 并 `sudo docker compose up -d --no-deps sub2api`。
5. **镜像扁平化与磁盘清理红线**：
   - 严禁连续使用 `FROM sub2api-ag-quota:<prev>` 叠加二进制层（多次叠加会导致镜像膨胀至 2GB+）。
   - 统一维护干净的运行基础镜像 `sub2api-runtime-base:alpine3.21`（复刻仓库 `Dockerfile` Stage 3 & Stage 4：本地 `postgres:18-alpine` 的 `pg_dump/psql/libpq.so.5*` + `alpine:3.21` 9 个运行时包 + `sub2api` 1000:1000 + `resources/` + `docker-entrypoint.sh`，保持默认 `root` 启动由 `su-exec` 降权）。后续每次发版仅 `FROM sub2api-runtime-base:alpine3.21` 叠加单层 `/app/sub2api`。
   - 清理旧镜像与 Build Cache 前，必须确保线上新镜像稳定且至少保留一份可独立恢复的扁平回滚镜像；严禁触碰任何 Docker 卷或业务数据目录。

## 3. 数据库直改规范

- 所有通过 `psql` 对 `sub2api-postgres` 执行的 `UPDATE` / `INSERT` 操作：
  1. 修改前必须先 `SELECT` 确认目标行精确 ID 与当前值。
  2. 修改语句必须带精确 `WHERE` 条件并更新 `updated_at = NOW()`。
  3. 修改后必须立刻 `SELECT` 回读验证写入值完全正确（避免转义字符或 JSON 格式污染）。
  4. 写入 JSON 数组字段优先使用 Postgres 原生函数（如 `json_build_array(...)::text`），避免手工拼引号。
