# CLAUDE.md — pi-agent-kit 项目说明

## 项目是什么

pi-agent-kit 是 lubin 的个人工作用 pi coding agent 资源合集：**3 个 skill + 4 个 extension** 打成一个 pi package，以 git 源安装（`pi install git:git@github.com:lubin-8828/pi-agent-kit`）。技术栈为 TypeScript（extension，由 pi 加载器直接执行，无构建步骤）、Node.js ESM（skill 脚本 `.mjs`）与 Markdown（skill/文档）。

资源一览：

| 类型 | 资源 | 说明 |
|---|---|---|
| skill | `skills/pi-init-project` | 初始化/补齐项目 `DESIGN.md` 与 `CLAUDE.md` |
| skill | `skills/session-cleanup` | 批量清理 pi 历史会话（默认只删未命名且未在使用） |
| skill | `skills/session-migrate` | 迁移 pi 会话到另一工作目录（活跃会话走硬链接） |
| extension | `extensions/session-liveness-guard.ts` | 登记活跃会话，供 `session-cleanup` 判断（**配套使用**） |
| extension | `extensions/flash-notify.ts` | 回答完毕/提问时闪屏提醒；依赖 `dependences/notifyOne/` 工程构建的 `flash_notify.exe`（见 DESIGN.md §18.6） |
| extension | `extensions/tab-color-status.ts` | Windows Terminal 选项卡背景色反映 Agent 状态 |
| extension | `extensions/pi-tui-incremental.ts` | fullscreen TUI 长会话虚拟化 transcript 渲染（实验性） |

## 设计文档位置

本项目的权威设计文档为：**`E:/projects/workspace/pi-agent-kit/DESIGN.md`**。

- 文档结构：第一部分（§1–§12）为项目级设计（概述、文件结构、命名约定、共享数据结构、总览、流程、项目级决策、依赖、开发调试、验收、限制、一致性约束）；第二部分（§13–§20）**按 skill 与 extension 分章**给出每个资源的完整设计。
- **重点章节 §16「协同机制：session-cleanup × session-liveness-guard」**：这两个资源必须配套工作，修改其中任一方（登记格式、PID 判定、路径规范化、删除保留逻辑）都必须同步另一方与 §16。
- pi-tui-incremental 的设计已并入 §20（原 `docs/pi-tui-incremental/` 不再保留），开发规范以本文件与 §20 为准。
- 当前采用根目录单文件分章组织，未按规则 4 树状拆分；以后若拆分到 `docs/design/`，本说明与 DESIGN.md 导航索引必须同步更新。

> 按规则 4 若未来拆分：根文档仍为 `E:/projects/workspace/pi-agent-kit/DESIGN.md`（概述 + 全局约定 + 导航索引），模块级细节在 `docs/design/` 下的子文档中；先读根文档，再按任务定位子文档，按需加载。

## 强制规则（任何 Agent 会话必须遵守）

### 规则 1：动手前必读设计文档

在任何任务动手之前，必须先完整阅读设计文档（见上方位置说明）。
不允许在未阅读设计文档的情况下修改任何文件。

### 规则 2：先改设计，再改代码

修改项目或新开发内容时，必须先修改设计文档，并保证设计文档逻辑自洽
（命名约定、数据结构、流程、接口约定前后一致、无矛盾），然后再修改代码。
不允许先写代码后补文档。

### 规则 3：代码必须与设计文档一致

代码开发或修改完成后，必须核对代码与设计文档的一致性；
如果不一致，必须以设计文档为标准修改代码。
若发现设计文档本身有误，应先在设计文档中修正设计并说明原因，再同步代码。

### 规则 4：树状拆分设计文档

项目内容逐渐庞大后，必须按照树状结构拆分设计文档，详细程度由粗到细，
以便 Agent 按需加载知识库：

- 根文档（`DESIGN.md`）保持精简：项目概述、全局约定、模块导航索引；
- 模块细节下沉到子文档（`docs/design/<module>.md`，可按需继续细分）；
- 每级文档双向导航：子文档注明父文档位置，父文档索引全部子文档；
- 拆分后更新本文件中的设计文档位置说明，拆分过程同样遵循规则 2（先改文档再改代码）。

## 开发速览

- **安装/更新**：正式安装 `pi install git:git@github.com:lubin-8828/pi-agent-kit`，pi 克隆到受管目录 `~/.pi/agent/git/github.com/lubin-8828/pi-agent-kit`；本机开发仓库 `E:/projects/workspace/pi-agent-kit` 改动后 `git push origin main` → `pi update --extensions`（默认 `pi update` 只更新 pi 自身）→ `/reload` 或重启 pi。pi 更新 git 源时会 `git clean -fdx` 清理受管克隆的未跟踪文件，因此交付内容必须全部进 git、受管克隆勿放未跟踪文件。单次尝试本地改动：`pi -e E:/projects/workspace/pi-agent-kit`。
- **package 清单**：仓库根 `package.json`（`pi.extensions: ["./extensions"]`、`pi.skills: ["./skills"]`、`name: "pi-agent-kit"`、`peerDependencies` 声明宿主 `@earendil-works/pi-tui` 与 `@earendil-works/pi-coding-agent`）。**禁止**把宿主包放进 `dependencies` 或打包副本；无构建步骤。
- **语法检查**：`node --check extensions/pi-tui-incremental.ts`；修改脚本后 `node --check skills/session-cleanup/scripts/clean-sessions.mjs`、`node --check skills/session-migrate/scripts/migrate-session.mjs`。
- **资源加载验证**：用 `@earendil-works/pi-coding-agent/dist/core/resource-loader.js` 的 `DefaultResourceLoader`（cwd 为仓库根、agentDir 为 `C:/Users/Administrator/.pi/agent`）`reload()` 后检查 `getSkills()`（`skills` + `diagnostics`）与 `getExtensions()`（`extensions` + `errors`），预期加载 3 个包内 skill + 4 个包内 extension 且 `diagnostics`/`errors` 为空（完整脚本见 `DESIGN.md` §9.3）。
- **session-cleanup 调试**：先 dry-run（`node skills/session-cleanup/scripts/clean-sessions.mjs`），可加 `--json` / `--verbose`；`--apply` 永久删除且不进回收站。活跃会话保护依赖 `session-liveness-guard` 登记（`<agentDir>/state/live-sessions/<sessionId>.json`）；首次安装/更新 guard 后每个已打开的 pi 窗口需 `/reload` 或重启；`--all` / `--name` 前确认所有窗口已登记或先关闭。
- **session-migrate 调试**：先 dry-run 再 `--apply`；只改会话首行 `cwd` 并迁移文件/更新 live 登记；活跃会话用硬链接 + detached watcher。
- **pi-tui-incremental 调试**：运行中 `/tui-incremental` 查看状态（窗口、帧耗时、终端写入拆解、滚动输出优化与拒绝原因统计），`/tui-incremental reset` 清缓存重绘；代码中可访问 `globalThis.__piTuiIncremental.snapshot()`；修改 `extensions/pi-tui-incremental.ts` 后重启 pi 或 `/reload`（会先恢复上一代 hook/controller 再安装新代码）。
- **测试安全**：pi-tui-incremental 的性能/回归验证必须使用真实会话的**副本**（禁止直接拿活跃真实会话做实验）；历史验证脚本与会话副本位于临时目录 `C:/Users/Administrator/AppData/Local/Temp/pi-tui-bench-917/`。
- **flash-notify 依赖工程**：`dependences/notifyOne/` 是 `flash_notify.exe` 的源码与构建工程；`extensions/flash-notify.ts` 运行时按 PATH/注册表解析本机已安装的 exe，不会直接运行该目录里的 exe。改 exe 需改源码 → `build.bat` → 运行 `setup.exe` 安装才生效；`dependences/notifyOne/pi-extension/flash-notify.ts` 只是原始副本，不改它。
- **修改流程**：先按规则 2 更新 `DESIGN.md` 对应章节（项目级或资源章节）→ 改代码 → 验证 → 检查相关文档是否需要同步（安装方式、资源列表、目录结构）。
- **非工作用/非本人创建的 skill**（如 anysearch、rshell）不放进本仓库，留在 `~/.pi/agent/skills/` 独立管理；音乐类三个 skill（`suno-songwriter`、`song-to-lrc`、`lrc-to-mv`）由独立 pi package `music-kit`（`git@github.com:lubin-8828/music-kit`）管理，受管克隆位于 `~/.pi/agent/git/github.com/lubin-8828/music-kit`，也不在本仓库。
