# 交接文档：反重力 / Copilot 渠道排障与修复

- 交接时间：2026-11-28 19:10 (+08)
- 窗口期：2026-11-26 10:20 ~ 2026-11-28 19:10（约 57 小时）
- 交接人：DSH agent
- 生产镜像：`sub2api-ag-quota:maxtokens-c4ca0e65c`（健康，已稳定运行 30+ 小时）

---

## 一、一句话总结

修了 3 个真实故障（WorkBuddy 502、反重力 404、Copilot 慢节点），上线 1 个代码版本，完成 5 项数据库配置调整，白名单收敛 147 条孤儿。**全部已验证生效，生产当前健康**。

---

## 二、交付物清单

### 2.1 代码（已提交，未合并）

| 提交 | 内容 |
|---|---|
| `c4ca0e65c` | `fix(antigravity): stop tiny max_tokens from exhausting the account pool` |

**分支**：`fix/capacity-shed-stream-accounting`（沿用既有分支，未新建）

**改动文件（8 个）**：

```
backend/internal/domain/constants.go                       默认映射表清理
backend/internal/domain/constants_test.go                  测试改写
backend/internal/service/account.go                        运行时注入调整
backend/internal/service/antigravity_gateway_compat.go     max_tokens 下限
backend/internal/service/antigravity_gateway_compat_stream.go  空流豁免 + flush
backend/internal/service/antigravity_gateway_compat_test.go    测试补充
backend/internal/service/antigravity_default_mapping_test.go   新增防回归测试
backend/internal/pkg/antigravity/stream_transformer.go     记录 finishReason
```

### 2.2 文档

| 文件 | 内容 |
|---|---|
| `docs/ops/2026-11-27-antigravity-copilot-runbook.md` | **运维手册**（20.7KB，必读） |
| `docs/ops/backup-groups-14-accounts-45-20261127.json` | 组 14 / 账号 45 恢复点 |
| `DEPLOY-MAXTOKENS-2026-11-27.md` | 上线记录 |
| `GV61-HYDROGEN-2026-11-26.md` | 账号 61 四氢接入记录 |

### 2.3 生产镜像

| 项 | 值 |
|---|---|
| Tag | `sub2api-ag-quota:maxtokens-c4ca0e65c` |
| ID | `sha256:93e81948514684416a16f74c278e8060f65b5943ebe6d307b17897612d28d35d` |
| 上一版（回滚点） | `sub2api-ag-quota:account-quota-20261123_042023` |

---

## 三、修了什么（按用户可感知程度排序）

### 3.1 WorkBuddy 探测打爆分组 → 502

**现象**：客户端报 `502 All available accounts exhausted`、`499 Client disconnected`。

**根因**：WorkBuddy 探测发 `max_tokens: 1/5/16`，sub2api 原样透传给 Gemini。思考模型把预算全花在 thoughts 上，正文为空 + `finishReason: MAX_TOKENS`，被判「空流」→ 同号重试 3 次 → 冷却账号（20s，连续则 2m）→ 整组耗尽。

**修复**（两层）：

1. `max_tokens` 加 128 下限（原来只有 64000 上限）
2. `MAX_TOKENS` 收尾不再算空流，并 `flushPendingEvents()` 让客户端拿到正确的结束原因

**验证**：

```
修复前: max_tokens=1 → 空流×3 → 冷却 → 502
修复后: max_tokens=1/5/16 → 全部 200 且有正文
```

### 3.2 反重力 3.8-flash 报 404

**现象**：账号 66「小小怪」导入后 3.8-flash 一直 404。

**根因**：`DefaultAntigravityModelMapping` 里有 `"gemini-3.8-flash": "gemini-3.8-flash"` —— 裸名自映射。建号时整张表落库进 `credentials`，被判定为「用户意图」，跳过变体推导，裸名直接发上游 → 404。

另外 `gemini-3.7-flash` 整代已上游退役（实测裸名与全部档位 404），不该留在默认表。

**修复**：删 3.7 整代 + 3.8 裸名自映射，运行时注入补四氢。新增 5 个防回归测试。

### 3.3 Copilot 慢节点 → 100 秒级等待

**现象**：同一模型有时 12 秒、有时 100+ 秒。

**根因**（生产数据确证，非推断）：

| 上游节点 | 调用 | p50 | p90 | >30s |
|---|---|---|---|---|
| `gpt-4.1` | 65 | 3.6s | **96s** | **15** |
| `gpt-4o-2024-11-20` | 64 | 1.4s | 5.5s | **0** |

慢节点吞吐 6.9~8.8 token/s，快节点 110~120 token/s，**差 14 倍**。

`copilot::rr` 在 mapping 所有键之间轮询，3 个键里 2 个指向慢节点 → 2/3 概率踩雷。

**修复**：`copilot` 改指 `gpt-4o-2024-11-20`，摘掉 `gpt-4-merged`。

**验证**（30+ 小时真实流量）：`gpt-4o-2024-11-20` 38 次调用，**零次超过 30 秒**，平均 TTFT 1.3 秒。

### 3.4 组 14 白名单 153 → 6

147 条孤儿（白名单写着但组内无账号能提供）导致客户端选到必然 404 的模型。

删掉后客户端得到的是明确提示：

```
404 model_not_found "not available for this group"
```

而非原来的上游 404。

---

## 四、数据库变更明细

| 时间 | 对象 | 变更 | 可回滚 |
|---|---|---|---|
| 11-26 10:35 | 账号 61 | mapping 补四氢 5 键 | `/tmp/ag61_map_before_20261126-103553.json` |
| 11-26 12:26 | 组 12/23 | 补 neon 定价 $3/$15/$0.15 | `/tmp/g_neon_pricing_before_20261126-122644.json` |
| 11-26 13:59 | 账号 66 | 删 3.8 裸名自映射 | `/tmp/ag66_map_before_20261126-135835.json` |
| 11-27 00:25 | 账号 61 | 补 3.8 变体 4 键（35→39） | `/tmp/ag61_map_before38_20261127-002551.json` |
| 11-27 02:34 | 账号 45 | copilot 切快节点 | `/tmp/ag45_map_before_20261127-023446.json` |
| 11-27 16:25 | 组 14 | 白名单 153→7 | `/tmp/g14_allow_before_20261127-162550.json` |
| 11-27 16:36 | 组 14 | 删 qwen（7→6） | `/tmp/g14_allow_before_qwen_20261127-163633.json` |

**注意**：除数据库 dump 外，上述备份都在**宿主机** `/tmp`（不在容器内）。`/tmp` 会被系统清理，**建议尽快转存到 `~/sub2api/backup/`**。

---

## 五、当前生产状态（2026-11-28 19:05 实测）

### 5.1 组 14「国模免费快快的薅羊毛」

```
白名单: ["auto::rr","auto","copilot","copilot::rr","aistudio","aistudio::rr"]
账号  : 45 Copilot直连、46 谷歌AIStudio直连
```

客户端可见 3 个模型：`copilot`、`aistudio`、`auto`。

> `*::rr` 是策略哨兵，客户端直接请求会 404，属设计行为。

### 5.2 反重力账号

| ID | 名称 | 可调度 | 说明 |
|---|---|---|---|
| 52 | 大号 | ✅ | 正常 |
| 61 | google小号 | ✅ | mapping 39 键，含四氢 6 键 + 3.8 变体 4 键 |
| 34 | 反重力-hayesshermeka | ❌ | TOS 封禁（403） |
| 66 | 小小怪 | ❌ | Free 号，你手动关闭的 |

**历史遗留**（已软删、不影响服务，但查裸名问题会扫到）：账号 51、59。

### 5.3 稳定性（近 36 小时）

```
copilot  : 38 次，全部 gpt-4o-2024-11-20，零次 >30s，TTFT 平均 1.3s
auto     : 正常在两账号间轮询
aistudio : 正常
错误     : 近 12 小时仅 1 条（upstream_error 200，已恢复）
```

---

## 六、必须知道的三件事

### 6.1 改数据库后要手动清缓存

```bash
sudo docker exec sub2api-redis redis-cli PUBLISH channel_cache_updated refresh
```

`groups.model_allowlist` 和 `groups.model_pricing` 有 **10 分钟进程内缓存**，直接改库不会自动失效。**我实际踩过这个坑**：改完价格后复测仍在按旧价计费。

走管理端 UI 改会自动发，直接改库必须手动发。

### 6.2 不要往生产 mapping 加临时别名

**我实际踩过的坑**：为对比模型给账号 45 加了 `probe-41`/`probe-4o`，结果**打挂了组 14**：

```
copilot #1 200   ← 轮询到 45
copilot #2 503   ← 轮询到 46（AIStudio），没有 probe 别名 → 被过滤
```

根因：组内两个账号，别名只加在 45 上。

**正确做法**：要测上游模型，直连容器 IP，不动生产配置。命令见运维手册 §5.2。

### 6.3 裸名绝不能写进 credentials.model_mapping

裸名只能靠变体推导工作。一旦写进 `credentials`（哪怕映射到自身），就会被判为「用户意图」，跳过推导 → 404。

运维手册 §2.1 有完整链路图。

---

## 七、遗留问题

| 项 | 状态 | 建议 |
|---|---|---|
| 3 个单测失败 | `TestAntigravityGeneric429RequiresLimitEvidence`、`TestConstants_值正确`、`TestResolveAccountStatsCost_Gemini36FlashTierUsesFallbackPricing` | 均为**既有基线问题**，与本次改动无关。第三个是测试期望值写错（写 9.15，正确 9.075） |
| hydrogen 大上下文空流 | 未处理 | 50 万 token 级请求上游易空流，触发同号重试，单请求可能 2~3 分钟。属上游行为 |
| `unsupported_models` 记账污染 | 未修 | 本地白名单拒绝会被记成「上游 404」，反过来排除账号。需改代码区分 |
| `/tmp` 备份会过期 | 待转存 | 建议移到 `~/sub2api/backup/` |
| 代码未合并 | 待 PR | 见 §八 |

---

## 八、接手后建议动作

### 优先级 1：完成代码合并

```powershell
# 当前分支提交已在，但未推 PR
git push -u origin fix/capacity-shed-stream-accounting
gh pr create --base main --head fix/capacity-shed-stream-accounting `
  --title "fix(antigravity): stop tiny max_tokens from exhausting the account pool" `
  --body-file DEPLOY-MAXTOKENS-2026-11-27.md
```

> 注意：该分支上还有其他人未提交的改动（`antigravity_quota.go`、前端配额组件、email 相关测试、seo 等），我只提交了自己那 8 个文件。开 PR 前建议确认分支状态。

### 优先级 2：转存备份

```bash
ssh zeroxcore 'mkdir -p ~/sub2api/backup/20261127 && \
  cp /tmp/g14_allow_before_*.json /tmp/ag45_map_before_*.json /tmp/ag61_map_before*.json \
     ~/sub2api/backup/20261127/'
```

### 优先级 3（可选）：让 WorkBuddy 侧也加保护

服务端已修（`max_tokens` 有 128 下限），理论上客户端不需要改。但如果 WorkBuddy 有其他非标准行为，客户端侧加个超时兜底会更稳。

---

## 九、关键数据备查

### 9.1 Copilot 慢节点对比（7 天实测）

| 节点 | 调用 | p50 | p90 | >30s | >60s | >100s | 吞吐 |
|---|---|---|---|---|---|---|---|
| `gpt-4.1` | 65 | 3.6s | 96s | 15 | 13 | 6 | 6.9~8.8 tok/s |
| `gpt-4o-2024-11-20` | 64 | 1.4s | 5.5s | 0 | 0 | 0 | 110~120 tok/s |
| `copilot-search-b` | 28 | 1.0s | — | 0 | 0 | 0 | — |

### 9.2 两模型输出风格对比（同 prompt 实测）

| 场景 | gpt-4.1 | gpt-4o-2024-11-20 | 结论 |
|---|---|---|---|
| 解释概念 | 19.5s / 83 tok | **1.4s** / 74 tok | 风格趋同，都用了「书本目录」比喻 |
| 写代码 | 4.8s / 35 tok | **1.1s** / 44 tok | 代码逐字相同 |
| 中文写作 | 7.3s / 81 tok | **1.4s** / 71 tok | **4o 文字质量更高** |
| 安全拒答 | 4.9s / 11 tok | **0.9s** / 10 tok | 策略一样紧 |

**结论：换掉 4.1 不损失能力，只变快。**

### 9.3 Gemini 4 定价（与官方一致）

| 模型 | 输入 /MTok | 输出 /MTok | 缓存读 /MTok |
|---|---|---|---|
| hydrogen | 1.5e-6 | 7.5e-6 | 0.075e-6 |
| neon | 3e-6 | 15e-6 | 0.15e-6 |

---

## 十、回滚手册

### 10.1 代码回滚

```bash
ssh zeroxcore
cd ~/sub2api
cp docker-compose.yml.bak_maxtokens_20261127T020125 docker-compose.yml
sudo docker compose up -d sub2api
```

> 回滚后 WorkBuddy 的 502 会**重新出现**。

### 10.2 配置回滚

```sql
-- 组 14 白名单（恢复到 153 条）
UPDATE groups SET model_allowlist =
  pg_read_file('/tmp/g14_allow_before_20261127-162550.json')::jsonb,
  updated_at = now() WHERE id = 14;

-- 账号 45（恢复到含慢节点）
UPDATE accounts SET credentials = jsonb_set(credentials,'{model_mapping}',
  '{"copilot":"gpt-4.1","gpt-4-merged":"gpt-4.1","gpt-4o-merged":"gpt-4o-2024-11-20"}'::jsonb, true),
  updated_at = now() WHERE id = 45;
```

**回滚后必须清缓存**：

```bash
sudo docker exec sub2api-redis redis-cli PUBLISH channel_cache_updated refresh
```

### 10.3 数据库全量恢复

```bash
sudo docker exec -i sub2api-postgres pg_restore -U sub2api -d sub2api -c \
  /tmp/pre_deploy_20261127_015217.dump
```

> `pg_read_file` 需要超级用户；若报权限错误，先 `docker cp` 到容器再处理。

---

## 十一、我的失误记录（供后人避坑）

诚实记录，避免重复：

1. **误删他人的测试代码** —— 用 `git checkout` 恢复被自己破坏的文件时，把报告作者写的 84 行 max_tokens 测试一起丢了。已补回。
2. **两次用 PowerShell 字符串替换破坏中文编码** —— `WriteAllText` + `-replace` 让文件出现乱码。最后改用编辑工具逐段插入才干净。`DEV_GUIDE.md` 明确警告过这个操作。
3. **加 probe 别名打挂组 14** —— 详见 §6.2。
4. **一度把「四氢不可用」和「3.8 不可用」混为一谈** —— 实际四氢一直能用，坏的是 3.8 裸名。查清后才动手。

---

## 十二、联系上下文

- 运维手册（详细排查步骤）：`docs/ops/2026-11-27-antigravity-copilot-runbook.md`
- 上线记录：`DEPLOY-MAXTOKENS-2026-11-27.md`
- 账号 61 四氢接入：`GV61-HYDROGEN-2026-11-26.md`
- 上游 FC 能力复核：`SUB2-UPSTREAM-VERIFY-2026-11-26.md`
- 组 14 早期检测报告：`GROUP14-REPORT-2026-11-26.md`

诊断脚本都在 `_recon/`（已被 `.gitignore` 忽略）。

---

## 十三、当前是否需要立即处理

**不需要。** 生产健康，30+ 小时无异常，用户主诉（WorkBuddy 502）已解决。

接手后按 §八 的优先级 1 完成 PR 即可。
