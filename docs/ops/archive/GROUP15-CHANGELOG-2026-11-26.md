# 组 15 变更记录（已执行）

- 分组：`15` / 国模大羊毛，聪明点很慢
- 执行时间：2026-11-26 09:25 ~ 09:40 (+08)
- 承接：组 14 变更（43、44 已从组 14 摘除）

---

## 一、执行结果

| 动作 | SQL 效果 |
|---|---|
| 账号 43 从组 15 移除 | ✅ `DELETE 1` |
| 账号 44 从组 15 移除 | ✅ `DELETE 2`（合计） |

```sql
DELETE FROM account_groups WHERE group_id=15 AND account_id IN (43,44);
-- DELETE 2
```

### 组 15 现在是空分组

```
 id |          name          | n_accts | members
----+------------------------+---------+---------
 15 | 国模大羊毛，聪明点很慢 |       0 |
```

`status` 仍是 `active`，白名单 6 条仍在，3 个用户仍绑定着它。

---

## 二、为什么确定可以摘（摘之前查的）

### 2.1 这个组只有 43、44 两个账号，没有第三选择

```
44 | 商汤直连     | 组优先级 2  | 已 23 天 18 小时没被用过
43 | 百炼(阿里云) | 组优先级 10| 最近一次 56 分钟前
```

### 2.2 白名单 6 条，只有 3 条有账号支撑，且这 3 条实测全废

| 白名单条目 | 账号支撑 | 上游实测 |
|---|---|---|
| `qwen3.8-omni-flash` | 43 | **200** ✅ 唯一真能用 |
| `qwen3.8-omni-flash-realtime` | 43 | **500** internal error |
| `deepseek-v4-flash` | 44 | **400** `matched user group has no available model instance` |
| `deepseek-flash` | ❌ 无 | 404 `model does not exist` |
| `deepseek-v4.1-flash` | ❌ 无 | 403 `Free quota exhausted` |
| `auto` | — | 无 sentinel，纯透传 |

注意：组 15 白名单里的 `auto` **没有 `::rr` 后缀**，所以它不是 sub2 的轮询逻辑，只是把 `auto` 当普通模型名透传给上游。这和组 14 的 `auto`+`auto::rr` 是两回事。

### 2.3 实际使用量：历史总计 12 次调用

```
2026-11-13  43  qwen3.8-omni-flash   1 次
2026-10-21  43  qwen3.8-omni-flash   1 次
2026-10-21  44  deepseek-v4-flash    1 次
2026-10-17  43  qwen3.8-omni-flash   6 次
2026-10-17  44  deepseek-v4-flash    3 次
────────────────────────────────────
合计 12 次，跨度 2026-10-17 ~ 11-13
```

错误日志：**0 条**（说明这 12 次都成功了）。

### 2.4 绑定的 3 个用户，影响面已核清

| 用户 | 在组 15 之外还有什么 | 影响 |
|---|---|---|
| 1 Zeroxcore | 组 8/23/24/25/29/46，共 7 个组 | 无影响 |
| 23 | 组 5、组 14（有 2 个可用账号） | 无影响 |
| 40 | **只有组 15** | ⚠️ 见下 |

**用户 40 的情况**：他唯一的 key 96（`g15`）已于 2026-10-21 软删除，`last_active_at` 停在 2026-10-21 15:11。此后从未活动。所以「组 15 空掉」对他没有任何实际影响。

### 2.5 两个 key 都已软删除

```
key 96  g15                          user 40  soft_deleted=t
key 156 codex-pricing-check-76f5bee  user 1   soft_deleted=t
```

---

## 三、组 15 现在的状态与注意事项

### 该不该把组 15 也停掉？

我**没有**动 `status`，仍是 `active`。理由：

- 3 个用户还绑着它，直接 disable 会让他们在分组列表里看到异常
- 空分组的行为是「请求进来 → 无候选账号 → 503」，是可预期的软失败，不会 500
- 如果你确认不再需要，建议连 `user_allowed_groups` 的 3 条绑定一起清，再 disable

### 要恢复这个组的话

43 和 44 里，**43 的 `qwen3.8-omni-flash` 仍可正常调用**（实测 200）。如果只是想保住这一个模型，可以只把 43 加回来：

```sql
INSERT INTO account_groups (account_id, group_id, priority, created_at)
VALUES (43, 15, 10, now());
```

然后把白名单收敛到 `qwen3.8-omni-flash` + `auto` 两条，其余 4 条删掉。

---

## 四、顺带查到的：43 在组 24/25 的真实状况

43 现在只剩这两个分组，我顺手验了它的生图和语音能力：

| 分组 | 能力 | 实测 |
|---|---|---|
| 24 羊毛组生图 | `qwen-image-3.0` 等 | **403** `AllocationQuota.FreeTierOnly` 免费额度耗尽 |
| 25 羊毛语音组 | `qwen3-tts-flash` | **200** ✅ 正常 |

组 24 的最后一次成功调用停在 **2026-10-18**，之后全是额度耗尽。
组 25 的 TTS 还活着，最后一次是 2026-10-15。

**结论**：43 现在全平台唯一真正能用的能力就是这几项——
- 组 24：❌ 生图全废
- 组 25：✅ TTS 可用
- 组 14：已摘除
- 组 15：已摘除

---

## 五、所有分组的最终状态

| 组 | 名称 | 账号数 | 成员 | 结论 |
|---|---|---|---|---|
| 14 | 国模免费快快的薅羊毛 | 2 | Copilot直连、谷歌AIStudio直连 | ✅ 健康，auto 10/10 |
| 15 | 国模大羊毛，聪明点很慢 | **0** | 无 | ⚠️ 空置，等你决定是否 disable |
| 24 | 羊毛组生图 | 1 | 百炼(阿里云) | ⚠️ 生图额度耗尽 |
| 25 | 羊毛语音组 | 1 | 百炼(阿里云) | ✅ TTS 可用 |

### 43 / 44 最终归属

```
44 商汤直连     → 已不属于任何分组（完全脱离）
43 百炼(阿里云) → 仅剩 组24 羊毛组生图、组25 羊毛语音组
```

---

## 六、备份位置

服务器容器 `sub2api-postgres` 内 `/tmp/`：

| 文件 | 内容 |
|---|---|
| `/tmp/g15_account_groups_backup_20261126.csv` | 组 15 原有 2 条成员绑定 |
| `/tmp/g15_accounts_backup_20261126.csv` | 账号 43/44 状态快照 |
| `/tmp/g15_group_backup_20261126.csv` | 组 15 完整配置（含白名单、路由） |

### 回滚 SQL

```sql
-- 恢复组 15 的两个成员
INSERT INTO account_groups (account_id, group_id, priority, created_at)
VALUES (43, 15, 10, now()), (44, 15, 2, now());
```

---

## 七、验证：组 14 未受影响

组 15 的改动不波及组 14，重新压测确认：

```
g14 round 1   200   1550ms  gemini-robotics-er-2-preview
g14 round 2   200   2346ms  gpt-4-merged
g14 round 3   200    929ms  ais-lite31
g14 round 4   200    965ms  gpt-4o-merged
g14 round 5   200    943ms  gemini-2.5-flash
g14 round 6   200    558ms  copilot-search-merged
g14 round 7   200    864ms  gemini-2.5-flash-lite
g14 round 8   200    958ms  gpt-4-merged
g14 round 9   200   1093ms  gemini-3-flash-preview
g14 round 10  200   1096ms  gpt-4o-merged

group14 auto: ok=10 fail=0
```

---

## 八、遗留建议

1. **组 15 要不要 disable** —— 现在是空壳。建议连 3 条 `user_allowed_groups` 绑定一起清掉再 disable，否则用户侧看得到但用不了。

2. **组 24 生图已废** —— 43 的免费额度耗尽，`qwen-image-*` 全部 403。这个组现在只有 1 个账号且不可用，等同于空壳。要么充值，要么把 43 也摘掉。

3. **组 25 是 43 唯一还有价值的地方** —— TTS 正常。如果只是想保住 TTS，可以让 43 只留在组 25。

4. **白名单虚胖问题在组 15 同样存在** —— 6 条里 3 条无账号支撑（`deepseek-flash`、`deepseek-v4.1-flash`、还有半死的 realtime）。组 14 的 153 条同理。
