# 停用账号 44 + 软删 key 57（已执行）

- 执行时间：2026-11-26 09:53 ~ 10:02 (+08)
- 承接：组 15 / 组 24 删除后的遗留项

---

## 一、执行结果

| 对象 | 动作 | 结果 |
|---|---|---|
| 账号 44 商汤直连 | `status=inactive` + `schedulable=false` | ✅ |
| key 57 羊毛组生图 | tombstone 软删除 + 清认证缓存 | ✅ |

---

## 二、账号 44 停用

### 过程

先用 `PUT /api/v1/admin/accounts/44` 传 `{"status":"inactive","schedulable":false}`：

```
返回 status: "inactive"   ✅
返回 schedulable: true    ❌ 没生效
```

`schedulable` 字段在这个接口里被忽略了（该接口的 `Schedulable` 是 `*bool`，但显然只处理了 status）。改用专用接口：

```
POST /api/v1/admin/accounts/44/schedulable  {"schedulable":false}
```

### 最终状态

```
44 | status=inactive | schedulable=false
```

两道闸都关上。调度查询的条件是 `status = 'active' AND schedulable = true`，任何一个不满足就排除，现在是双保险。

### 44 的分组归属

```
account_groups WHERE account_id=44  →  0 行
```

已经不属于任何分组。

---

## 三、key 57 软删除

### 为什么没有走 API

查了路由注册，管理端只有 `PUT /api/v1/admin/api-keys/:id`（改分组），**没有删除接口**。用户端有 `DELETE /api/v1/keys/:id`，但那个要求以 key 属主身份鉴权（`subject.UserID` 必须匹配），管理员 key 调不了。

所以按仓库层的实现精确复刻。源码 `apiKeyRepository.deleteWithTombstone()`：

```go
UPDATE api_keys
SET key = $1, deleted_at = NOW(), updated_at = NOW()
WHERE id = $2 AND deleted_at IS NULL
```

其中 `$1` 是 tombstone：`__deleted__{id}__{纳秒时间戳}`。这样做的目的是释放原 key 的唯一索引值。

### 实际执行

```sql
UPDATE api_keys
SET key = '__deleted__57__1795658385646067',
    deleted_at = NOW(),
    updated_at = NOW()
WHERE id = 57 AND deleted_at IS NULL;
-- UPDATE 1
```

### 认证缓存清理

键格式是 `apikey:auth:` + `sha256(明文key)`：

```
sha256 -> 372cef2108875a9dc2e25fc98b704dc599bc48e478391488e3217820926158f7
redis key -> apikey:auth:372cef21...
```

实测 `EXISTS` 返回 `0`，说明这个 key 的认证缓存本来就不在（10-29 之后没再用过，缓存早已过期），无需清理。

### 验证

用原明文 key 请求：

```
curl -H "Authorization: Bearer sk-680d97b0..." /v1/chat/completions
→ http=401
{"code":"INVALID_API_KEY","message":"Invalid API key"}
```

✅ 从之前的 `403 GROUP_DELETED` 变成了 `401 INVALID_API_KEY`——key 本身已不存在，符合预期。

---

## 四、当前全平台状态

### 分组

| 组 | 名称 | 账号数 | 状态 |
|---|---|---|---|
| 14 | 国模免费快快的薅羊毛 | 2（Copilot、AIStudio） | ✅ auto 6/6 |
| 25 | 羊毛语音组 | 1（百炼） | ✅ TTS 可用 |
| ~~15~~ | ~~国模大羊毛~~ | — | ❌ 已删除 |
| ~~24~~ | ~~羊毛组生图~~ | — | ❌ 已删除 |

### 账号

| ID | 名称 | 状态 | 归属分组 |
|---|---|---|---|
| 43 | 百炼(阿里云) | active | 仅组 25 |
| 44 | 商汤直连 | **inactive / 不可调度** | **无** |
| 45 | Copilot直连 | active | 组 14 |
| 46 | 谷歌AIStudio直连 | active | 组 14 |

### 失效资源

- **key 57** 已软删，401
- **key 96 / 156** 早已软删
- **组 24 的 active key 问题**已解决

---

## 五、回归验证

组 14 未受影响：

```
 1  200  1695ms  gemini-3-flash-preview
 2  200  1754ms  gpt-4o-merged
 3  200   981ms  gemini-robotics-er-2-preview
 4  200   596ms  copilot-search-merged
 5  200   907ms  ais-lite31
 6  200  6753ms  gpt-4-merged
 group14: ok=6 fail=0
```

第 6 轮 6.7 秒是 `gpt-4-merged` 的偶发抖动，仍在可接受范围，之前也出现过 3.1 秒和 2.8 秒的同模型记录。

---

## 六、备份与回滚

服务器容器 `sub2api-postgres` 内 `/tmp/`：

| 文件 | 内容 |
|---|---|
| `/tmp/DEL_key57_backup_20261126.csv` | key 57 完整记录（含原明文 key） |

### 回滚

```sql
-- 恢复 key 57（需要原 key 明文，从备份文件取）
UPDATE api_keys
SET key = 'sk-680d97b0238788a3bb30de4ecbadde9ca7f08ddfe7c3705a851ea904edc03481',
    deleted_at = NULL,
    updated_at = NOW()
WHERE id = 57;

-- 恢复账号 44
UPDATE accounts
SET status = 'active', schedulable = true, updated_at = NOW()
WHERE id = 44;
```

注意：key 57 恢复后仍然指向已删除的组 24，会返回 `403 GROUP_DELETED`，除非组 24 也一并恢复。

---

## 七、后续可选动作

1. **账号 44 是彻底闲置状态**（inactive + 无分组）。它的 key 里实际有 `glm-5.3`、`kimi-k3`，但 mapping 写的是不存在的 `glm-5.2`。如果哪天要用，得先修 mapping。否则可以考虑直接软删除账号。

2. **账号 43 只剩 TTS**。组 25 的 `qwen3-tts-flash` 是它唯一 200 的能力，生图/文本全部 403 免费额度耗尽。如果想恢复，需要在百炼控制台充值或关闭 "use free tier only"。

3. **组 14 白名单 153 条**仍未收敛，其中 144 条无账号支撑。目前不影响 auto 轮询（45/46 都有 mapping，不触发补白名单逻辑），但属于潜在隐患。
