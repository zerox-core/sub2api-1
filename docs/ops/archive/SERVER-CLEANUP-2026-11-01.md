# 服务器资源与安全清理记录

主机：zeroxcore。清理前快照：2026/11/1 18:49:59；清理后核验：2026/11/1 18:52:52（Asia/Shanghai）。

## 磁盘与内存

| 项目 | 清理前 | 清理后 |
| --- | --- | --- |
| 系统盘总量 | 58.94 GiB | 58.94 GiB |
| 系统盘已用 | 44.86 GiB | 34.47 GiB |
| 系统盘可用 | 11.57 GiB | 21.96 GiB |
| 使用率（df） | 80% | 62% |
| 内存总量 | 3.57 GiB | 3.57 GiB |
| 内存已用 | 1.15 GiB | 1.33 GiB |
| 可用内存 | 2.09 GiB | 1.91 GiB |
| Swap 已用 / 总量 | 1.79 / 8.00 GiB | 1.77 / 8.00 GiB |

实际释放磁盘 **10.39 GiB**。内存数据随在线业务和文件缓存正常波动；本次是磁盘垃圾清理，没有强行清空内存、swapoff、重启进程或修改虚拟内存配置。后续 vmstat 即时采样中，换出均为 0；有一个采样间隔出现约 13.5 MiB/s 的短时换入。Swap 仍有占用，本次没有人为强制清空它。

## 已清理

- Docker 闲置构建缓存：工具报告 Total: 8.939GB，清理后 Build Cache 为 0。它们是可重建缓存，未来构建可能需要重新下载依赖和编译。
- 20 个未使用的旧 Sub2API 镜像，包含已失去标签的同项目构建镜像。仅按已核实的具体镜像/标签删除，未执行全局 image prune 或 system prune。
- 本次已完成验证的 Linux 测试程序：174.6 MiB。源码快照、验证日志、发布记录与本地测试副本保留。

## 保留与核验

- 当前版：`sub2api-ag-quota:gpt61-compat-20261101`，镜像 ID `sha256:0a8c908a9cac0afee0dba20aea7ca4ff456d8991303180ab76dd523b4d8b57ef`。
- 上一个安全回退版：`sub2api-ag-quota:rollback-pre-gpt61-20261101`，镜像 ID `sha256:c93aece9c586272c6d9cce6ae65cb2ec1d0f339704ed6cbce838a5e717492070`；vision-20261028_210302 是同一镜像的另一个标签，不重复占用一份空间。
- 回退 Compose：`/home/ubuntu/sub2api/docker-compose.yml.bak_gpt61_20261101T104031Z`，文件哈希保持一致。上一版镜像还在无网络、无数据挂载的临时容器中成功执行 -version，确认可读取并运行。
- 清理前后的全部 12 个常驻容器 ID、启动时间、镜像 ID、重启计数与实际挂载一致，未重启任何常驻服务。Sub2API 保持 healthy。
- 全部 7 个 Docker 数据卷保留，包括被 Docker 标记为可回收但用途未确认的卷。未执行 volume prune。
- PostgreSQL、Redis、应用数据、用户业务文件、数据库备份、上传文件、账号与密钥没有被删除、覆盖或还原。当前 Compose 配置哈希未变。
- 其他应用目录、旧工作区里的未提交源码、业务备份和当前测试日志未作为垃圾删除。

初始核验遇到 Docker 返回挂载列表顺序变化；按挂载目标排序后逐项比对完全一致。没有实际挂载变更，也没有因此重复执行清理。

## 测试观察

2026-11-01 18:46:03 至 18:53:47 的只读观察窗口中，自用混合组记录到 32 条 deepseek-v4.1-flash 用量记录（账号 40），未出现新增错误日志。该窗口尚未出现账号 62 的新用量记录；不能将 DeepSeek 的记录当作新 GPT 账号的测试结果。本次清理没有主动发送收费模型测试请求。

18:54 左右容器内存采样：Sub2API 142.3 MiB / 768 MiB 上限，PostgreSQL 91.36 MiB，Redis 22.71 MiB。

完整审计数据：`F:/sub2api/_build/gpt61-final-fix/cleanup-result.json`；构建缓存清理输出：`F:/sub2api/_build/gpt61-final-fix/cleanup-builder-prune.log`。服务器副本保存在当前发布目录。
