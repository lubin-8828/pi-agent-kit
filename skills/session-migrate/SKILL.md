---
name: session-migrate
description: 将 pi 当前或指定历史会话迁移到另一个工作目录：改写 SessionHeader.cwd、移动/硬链接会话文件到目标目录编码的 sessions 子目录，并在会话仍活跃时更新 live-sessions 登记与安全清理旧链接。当用户说“把当前会话迁到 X”“迁移 pi 会话”“切换会话工作目录”“migrate session to directory”时使用。
---

# pi 会话迁移（session-migrate）

把一条 pi 会话记录迁移到新的工作目录，使下次在该目录执行 `pi --resume` / `pi --continue` 能直接打开此会话，并保证活跃进程继续正常追加消息。

## 前提与限制

- pi 会话是 JSONL 文件：首行是 `SessionHeader`（`{"type":"session","id":...,"cwd":...}`），其余行是消息/树条目。
- 会话默认存放在 `<agentDir>/sessions/--<编码后的 cwd>--/<timestamp>_<session-id>.jsonl`；`<agentDir>` 默认 `~/.pi/agent`，可用 `PI_CODING_AGENT_DIR` 覆盖。
- 目录编码规则：去掉开头 `/` 或 `\`，再把所有 `/`、`\`、`:` 替换为 `-`，前后包 `--`。
- 活跃会话（liveness registry 中 pid 存活）不能在原进程仍写入时直接移动文件：脚本先把新文件写到新路径，再把旧路径做成指向新 inode 的硬链接，等原 pi 进程退出后由后台 watcher 删除旧链接与空目录。**不要手动提前删除旧路径**。
- 本脚本只处理会话记录与 live 登记，不移动用户项目文件，也不修改系统其他配置。

## 使用方法

脚本位置：`scripts/migrate-session.mjs`（相对本技能目录）。先 dry-run 预览，再 `--apply`：

```bash
node "<skillDir>/scripts/migrate-session.mjs" --target "E:\projects\workspace\RShell"
# 预览无误后执行
node "<skillDir>/scripts/migrate-session.mjs" --target "E:\projects\workspace\RShell" --apply
```

常用参数：

| 参数 | 说明 |
|---|---|
| `--session <path-or-id>` | 会话文件路径或会话 id；省略时依次使用环境变量 `PI_SESSION_FILE`、`PI_SESSION_ID` 当前会话 |
| `--target <dir>` | 目标工作目录（必须已存在）；支持 Windows 路径与 Git Bash 风格 `/e/...`、`~/...` |
| `--agent-dir <dir>` | 覆盖 pi agent 目录（默认 `PI_CODING_AGENT_DIR` 或 `~/.pi/agent`） |
| `--apply` | 真正写入；不加时只预览计划（dry-run） |
| `--json` | 输出 JSON 报告，便于脚本读取 |

退出码：`0` 成功（含已相同无需迁移）、`1` 参数/环境错误、`2` 拒绝执行（冲突/目标不存在等）。

## 执行步骤（脚本自动完成）

1. 解析会话：读取首行 `SessionHeader`，校验 `type === "session"`，取得 `id` 与旧 `cwd`。
2. 规范化目标目录并比较：路径比较键相同则直接返回 `already_in_target`。
3. 计算新会话目录与新文件路径；若新路径已存在且不是同一文件则中止，避免覆盖。
4. 仅改写首行 `cwd`，其余字节原样保留，写入新文件（临时文件 + 原子 rename）。
5. 检查 `state/live-sessions/<id>.json` 中 pid 是否存活：
   - **活跃**：旧路径重命名为备份 → 新路径硬链接回旧路径 → 删除备份；更新 live 登记里的 `sessionFile` 与 `cwd`；启动 detached cleanup watcher 等待原 pid 退出后删除旧链接与空目录。
   - **不活跃**：删除旧路径，尝试移除旧空目录。
6. 输出结果：源路径、目标路径、旧/新 cwd、是否活跃、watcher pid 等。

## 验证

- 下一次打开目标目录：`cd /d "<目标目录>"` 后执行 `pi --resume`（选择该会话），或 `pi --session <会话 id>`；也可 `pi --continue` 打开该目录最近的会话。
- 若会话仍活跃：不要关闭/重启 pi，等其正常退出后确认旧目录下旧链接已消失（watcher 自动清理）；若 watcher 异常，退出 pi 后手动删除旧路径即可（新路径已是独立硬链接，不受影响）。
- 回滚：会话文件内容仅首行 cwd 被修改、路径迁移；需要回滚时按反向目录再执行一次本脚本即可。

## 安全注意事项

- 不要对同一个活跃会话同时运行多个迁移；脚本会以新路径已存在为由拒绝。
- 不要在会话文件仍被其他工具写入时手工复制/截断；始终通过脚本走硬链接流程。
- 不要输出或记录会话内容里的消息文本到日志；报告只包含路径、id、pid 与状态。
