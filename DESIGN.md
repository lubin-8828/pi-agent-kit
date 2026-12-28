# pi-agent-kit 设计文档

> 本文档是 pi-agent-kit 的**唯一权威设计依据**。
> 任何 Agent 会话在任何任务动手前必须先完整阅读本文档；
> 修改功能必须先改本文档并保证逻辑自洽，再改代码；
> 代码完成后必须与本文档保持一致，不一致时以本文档为准修改代码。

---

## 阅读指引

本文档分两部分：

- **第一部分 项目级设计（§1–§12）**：项目整体定位、文件结构、全项目约定、共享数据结构、资源总览与协作、核心流程、项目级决策、依赖、开发调试与验收。
- **第二部分 按资源分章（§13–§20）**：每个 skill / extension 独立一章，给出该资源的完整设计细节。其中：
  - **§16 是重点章节**：说明 `session-cleanup` skill 与 `session-liveness-guard` extension 的配套协同机制。
  - §20 由原 `docs/pi-tui-incremental/DESIGN.md` 并入，保留其全部设计与踩坑记录。

---

# 第一部分 项目级设计

## 1. 项目概述

pi-agent-kit 是 lubin 的个人工作用 [pi](https://github.com/earendil-works/pi) coding agent 资源合集：把日常工作中自己维护的 skill 与 extension 打成一个 pi package，集中版本管理、一次安装。

当前包含 **3 个 skill + 4 个 extension**：

| 资源 | 类型 | 一句话职责 |
|---|---|---|
| `pi-init-project` | skill | 初始化/补齐项目的 `DESIGN.md` 与 `CLAUDE.md`，建立“设计文档为唯一权威依据”的规范 |
| `session-cleanup` | skill | 批量清理 pi 历史会话（默认只删未命名且未在使用；支持 `--all`、`--name`） |
| `session-migrate` | skill | 把 pi 当前或指定历史会话迁移到另一个工作目录 |
| `session-liveness-guard` | extension | 登记当前 pi 进程正在使用的会话文件，**与 `session-cleanup` 配套使用** |
| `flash-notify` | extension | 回答完毕 / 等待提问时调用 `flash_notify.exe` 闪屏提醒 |
| `tab-color-status` | extension | 用 Windows Terminal 选项卡背景色反映 Agent 运行状态 |
| `pi-tui-incremental` | extension | fullscreen TUI 长会话的“绿色窗口”虚拟化 transcript 渲染（实验性） |

范围原则：**非工作用、或非本人创建的 skill 不放进本仓库**，仍放在 `~/.pi/agent/skills/` 独立管理（当前如 `anysearch`、`rshell`）；音乐类三个 skill（`suno-songwriter`、`song-to-lrc`、`lrc-to-mv`）另由独立 pi package [`music-kit`](https://github.com/lubin-8828/music-kit) 管理（受管克隆 `~/.pi/agent/git/github.com/lubin-8828/music-kit/skills/`），同样不在本仓库。

### 1.1 运行环境

| 项 | 说明 |
| --- | --- |
| 宿主/平台 | [pi coding agent](https://github.com/earendil-works/pi)（`pi` CLI，支持扩展与本地 package） |
| 操作系统 | 以 Windows 为主（`flash-notify`、`tab-color-status` 面向 Windows；其余脚本跨平台通过，当前验证于 Windows + Git Bash） |
| 技术栈 | TypeScript（extension，由 pi 加载器直接执行，无构建步骤）、Node.js ESM（`.mjs` 脚本）、Markdown（skill 与文档） |
| 仓库位置 | `E:/projects/workspace/pi-agent-kit`（GitHub：`https://github.com/lubin-8828/pi-agent-kit`，分支 `main`） |
| 当前验证宿主版本 | `@earendil-works/pi-coding-agent` 1.12.0 |
| 外部文档 | Pi 扩展文档：`<pi-coding-agent>/docs/extensions.md`；Pi 包文档：`<pi-coding-agent>/docs/packages.md` |

---

## 2. 文件结构

```
pi-agent-kit/
├── package.json                                  # pi package 清单（pi.extensions + pi.skills + peerDependencies）
├── DESIGN.md                                     # 本文档（唯一权威设计依据）
├── CLAUDE.md                                     # 面向 Agent 的项目说明与强制规则
├── .gitignore                                    # 排除 node_modules / __pycache__ / *.pyc / .DS_Store
├── dependences/
│   └── notifyOne/                                # flash-notify 依赖的 flash_notify.exe 源码与构建工程（见 §18.6）
│       ├── main.go                               # flash_notify.exe 主程序源码（Go + Win32）
│       ├── setup/                                # setup.exe 安装器源码（内嵌 flash_notify.exe）
│       ├── build.bat                             # 一键编译脚本
│       ├── flash_notify.exe / setup.exe          # 编译产物
│       ├── scripts/                              # 手动 install/uninstall 脚本
│       ├── assets/                               # 图标与效果预览
│       ├── docs/design.md                        # Flash Notify 原详细设计文档
│       └── pi-extension/flash-notify.ts          # 扩展原始副本（非生效版本）
├── extensions/
│   ├── flash-notify.ts                           # 闪屏提醒扩展
│   ├── pi-tui-incremental.ts                     # fullscreen TUI 虚拟化渲染扩展（全部实现，2861 行）
│   ├── session-liveness-guard.ts                 # 活跃会话登记扩展（session-cleanup 配套）
│   └── tab-color-status.ts                       # Windows Terminal 选项卡状态色扩展
└── skills/
    ├── pi-init-project/
    │   ├── SKILL.md                              # skill 说明与工作流程
    │   └── templates/
    │       ├── DESIGN.template.md                # 设计文档模板
    │       └── CLAUDE.template.md                # CLAUDE.md 模板
    ├── session-cleanup/
    │   ├── SKILL.md                              # 会话清理 skill 说明
    │   └── scripts/
    │       └── clean-sessions.mjs                # 清理脚本（dry-run 默认，--apply 才删除）
    └── session-migrate/
        ├── SKILL.md                              # 会话迁移 skill 说明
        └── scripts/
            ├── migrate-session.mjs               # 迁移脚本（内含 --cleanup watcher 模式）
            └── wait-cleanup.mjs                  # 独立遗留清理脚本（未被 migrate-session.mjs 或 SKILL.md 引用）
```

说明：

- 验证脚本与历史会话副本不属于本仓库（位于临时目录，见 §20 开发与调试）。
- 原 `docs/pi-tui-incremental/DESIGN.md` 与 `docs/pi-tui-incremental/CLAUDE.md` 已并入本文件与根 `CLAUDE.md`，不再保留重复子文档。

---

## 3. 命名与约定（全项目统一，禁止擅自变更）

| 约定 | 值 | 用途 |
| --- | --- | --- |
| 包名 | `pi-agent-kit`（`package.json.name`，`private: true`，`keywords: ["pi-package"]`） | pi package 身份 |
| 包清单入口 | `package.json` 的 `pi.extensions: ["./extensions"]`、`pi.skills: ["./skills"]` | pi 加载扩展与 skill 的路径 |
| extension 文件名 | `extensions/<name>.ts`，扩展名即逻辑身份 | 目录下所有 `.ts` 自动加载 |
| skill 目录名 | `skills/<name>/SKILL.md`，`SKILL.md` frontmatter `name` 必须与目录名一致 | pi 通过 frontmatter 发现 skill |
| skill 内脚本引用 | 始终写相对 SKILL.md 目录的路径（如 `scripts/clean-sessions.mjs`），不写死绝对路径 | 保证可迁移、可打包 |
| agent 目录 | `PI_CODING_AGENT_DIR` 环境变量覆盖，默认 `~/.pi/agent`（`session-cleanup` 与 `session-liveness-guard` 均如此解析） | 会话、状态、登记的根目录 |
| 会话目录 | `--dir` 参数 > `PI_CODING_AGENT_SESSION_DIR` > `<agentDir>/sessions` | `session-cleanup` 扫描目录 |
| 会话目录编码 | 取 `path.resolve(cwd)`，去掉开头 `/` 或 `\`，把 `/`、`\`、`:` 替换为 `-`，前后包 `--`（如 `--E--projects--workspace--foo--`） | pi 默认会话目录命名规则 |
| 会话文件 | `<agentDir>/sessions/--<编码 cwd>--/<timestamp>_<session-id>.jsonl` | pi 会话 JSONL 存储 |
| 活跃会话登记目录 | `<agentDir>/state/live-sessions/<sessionId>.json` | `session-liveness-guard` 写、`session-cleanup` / `session-migrate` 读 |
| 当前会话环境变量 | `PI_SESSION_FILE`（文件路径）、`PI_SESSION_ID`（会话 id） | 清理/迁移默认目标与保留依据 |
| 宿主依赖声明 | 根 `package.json` `peerDependencies`：`@earendil-works/pi-tui: "*"`、`@earendil-works/pi-coding-agent: "*"` | 禁止放入 `dependencies` 或打包物理副本（类身份一致性） |
| 命令名（扩展） | `tui-incremental`、`flash-notify` | 通过 `/tui-incremental`、`/flash-notify` 触发 |
| 全局调试对象 | `globalThis.__piTuiIncremental`、`globalThis.__piTuiIncrementalRuntime` | pi-tui-incremental 运行状态与调试 |
| 语言约定 | 面向用户的说明、报告、通知与文档均使用简体中文 | 一致性 |

---

## 4. 数据结构（共享模型）

各资源内部的数据结构见第二部分对应章节；这里列全项目共享的存储与数据格式。

### 4.1 pi package 清单（`package.json`）

```json
{
  "name": "pi-agent-kit",
  "version": "0.1.0",
  "private": true,
  "description": "lubin 的 pi coding agent skills 与 extensions 合集",
  "keywords": ["pi-package"],
  "pi": {
    "extensions": ["./extensions"],
    "skills": ["./skills"]
  },
  "peerDependencies": {
    "@earendil-works/pi-tui": "*",
    "@earendil-works/pi-coding-agent": "*"
  }
}
```

### 4.2 pi 会话文件（JSONL）

- 存储位置：`<agentDir>/sessions/--<编码 cwd>--/<timestamp>_<session-id>.jsonl`。
- 首行 `SessionHeader`：`{"type":"session","id":"<session-id>","cwd":"<工作目录>"}`，`type`、`id`、`cwd` 必填且均为字符串。
- 其余行：消息条目与树条目；命名记录为 `{"type":"session_info","name":"<名字>"}`（名字去掉首尾空白；pi 子代理自动名以 `subagent-` 开头）。
- 子代理会话：嵌套在会话目录子目录中（相对 `sessions` 目录深度 > 2），清理时按自动名对待。

### 4.3 活跃会话登记（live-sessions）

`<agentDir>/state/live-sessions/<sessionId>.json`，由 `session-liveness-guard` 在 `session_start` 时写入、`session_shutdown` 时删除：

```ts
interface LiveSessionRegistration {
  version: 1;                 // 当前固定为 1
  pid: number;                // 写登记的 pi 进程 PID，用于判断是否仍存活
  sessionId: string;          // 会话 id（与文件名一致）
  sessionFile: string;        // path.resolve(sessionFile) 后的绝对路径
  cwd: string;                // ctx.sessionManager.getCwd()
  registeredAt: string;       // ISO 时间戳
}
```

读取方（`session-cleanup`、`session-migrate`）判定规则：JSON 可解析、`pid` 为存活的正整数进程（`process.kill(pid, 0)` 成功，或抛 `EPERM`）、`sessionFile` 为字符串；否则视为过期登记。

### 4.4 环境变量与持久化状态

| 项 | 位置/格式 | 写入方 | 读取方 |
| --- | --- | --- | --- |
| `PI_CODING_AGENT_DIR` | 环境变量，覆盖 agent 目录 | 用户/环境 | guard、cleanup、migrate |
| `PI_SESSION_FILE` / `PI_SESSION_ID` | 环境变量，标识当前会话 | pi | cleanup（保护当前会话）、migrate（默认迁移目标） |
| `PI_CODING_AGENT_SESSION_DIR` | 环境变量，覆盖 sessions 目录 | 用户/环境 | cleanup |
| `flash-notify-state` | 会话自定义条目（`customType: "flash-notify-state"`，`data: { enabled: boolean }`） | flash-notify `/flash-notify on|off` | flash-notify `session_start` |
| 活跃会话登记 | §4.3 JSON 文件 | session-liveness-guard、session-migrate（迁移时更新） | cleanup、migrate |
| pi 已安装包清单 | pi settings 的 `packages` 数组（如 `git:git@github.com:lubin-8828/pi-agent-kit`） | `pi install` / `pi remove` | pi 加载器 |

---

## 5. 架构与模块职责（总览）

pi-agent-kit 没有自己的运行时入口；pi 按根 `package.json` 清单加载 `extensions/` 下全部扩展、发现 `skills/` 下全部 skill。各资源相互独立，唯一的强依赖关系是 **`session-cleanup` 依赖 `session-liveness-guard` 的活跃会话登记**（`session-migrate` 也复用同一登记判断会话是否活跃）。

### 5.1 资源依赖与协作关系

```text
pi 进程启动 / session_start
  ├─ session-liveness-guard ──写──> <agentDir>/state/live-sessions/<id>.json
  │                                      ▲ 读 / 更新
  │                                      │
  ├─ session-migrate（skill 脚本）────────┤  判断是否活跃：活跃走硬链接迁移并更新登记
  │                                      │
  └─ session-cleanup（skill 脚本）────────┘  作为“活跃登记”保留依据，绝不误删

flash-notify（独立）        监听 agent_end / agent_settled，调用 flash_notify.exe
tab-color-status（独立）    监听 session_start / agent_start / agent_settled / session_shutdown，写 OSC 4 序列
pi-tui-incremental（独立）  monkey-patch fullscreen TUI 的 transcript 渲染与 ScrollView
pi-init-project（独立）     纯指引型 skill，指导 Agent 生成/补齐任意项目的 DESIGN.md 与 CLAUDE.md
```

### 5.2 各资源入口与职责

| 资源 | 入口 | 核心职责 |
| --- | --- | --- |
| `pi-init-project` | `skills/pi-init-project/SKILL.md` + `templates/` | 探查项目 → 创建/补齐 `DESIGN.md` → 创建/补齐 `CLAUDE.md` → 一致性自检 |
| `session-cleanup` | `skills/session-cleanup/SKILL.md` + `scripts/clean-sessions.mjs` | 扫描会话 JSONL，按模式筛选候选，`--apply` 永久删除并清理空目录/过期登记 |
| `session-migrate` | `skills/session-migrate/SKILL.md` + `scripts/migrate-session.mjs` | 改写会话首行 `cwd`，移动/硬链接会话文件到目标目录编码目录，活跃时更新登记并派生 watcher 清理旧链接 |
| `session-liveness-guard` | `extensions/session-liveness-guard.ts` | 进程存活期间登记其会话文件；启动时清理死进程登记；退出时删除自己的登记 |
| `flash-notify` | `extensions/flash-notify.ts` | `agent_settled` 时按最后一条 assistant 文本判断“提问/完毕”，以对应颜色闪屏；`/flash-notify` 开关 |
| `tab-color-status` | `extensions/tab-color-status.ts` | 用 OSC 4;264 改写 Windows Terminal 当前选项卡背景色反映运行/空闲 |
| `pi-tui-incremental` | `extensions/pi-tui-incremental.ts` | 绿色窗口虚拟化 transcript 渲染、逻辑滚动、搜索/滚动条/鼠标/复制适配、流式与终端输出优化 |

---

## 6. 核心流程（项目级）

### 6.1 安装与更新

```text
新机器安装：
  pi install git:git@github.com:lubin-8828/pi-agent-kit
    -> pi 克隆到 C:/Users/Administrator/.pi/agent/git/github.com/lubin-8828/pi-agent-kit
    -> settings 的 packages 记录 git 源
    -> /reload 或重启 pi 后加载 3 个 skill + 4 个 extension
本机开发（开发仓库 E:/projects/workspace/pi-agent-kit）：
  -> 在开发仓库修改 -> git commit -> git push origin main
  -> pi update --extensions（拉取最新提交并重新安装依赖；会先对受管克隆执行 git clean -fdx；仅更新本包可用 pi update git:git@github.com:lubin-8828/pi-agent-kit）
  -> pi 内执行 /reload（或重启 pi）
卸载：
  -> pi remove git:git@github.com:lubin-8828/pi-agent-kit
```

注意：实际被 pi 加载的是受管克隆 `~/.pi/agent/git/github.com/lubin-8828/pi-agent-kit`，不是开发仓库；受管克隆里不要放未跟踪文件（更新时会被 `git clean -fdx` 清除），所有交付内容必须提交进 git。

### 6.2 会话全生命周期的资源协作

```text
pi 启动会话（session_start）
  -> session-liveness-guard 写入 live-sessions/<id>.json
  -> tab-color-status 设置空闲色（仅 TUI）
  -> flash-notify 解析 flash_notify.exe 路径、恢复开关状态

Agent 运行（agent_start ...）
  -> tab-color-status 设置运行色
  -> pi-tui-incremental 增量渲染当前窗口与活跃流式块

一轮结束（agent_end -> agent_settled）
  -> flash-notify 根据最后 assistant 文本判断提问/完毕并闪屏
  -> tab-color-status 恢复空闲色
  -> pi-tui-incremental 完成流式块最终渲染

会话期间可能的清理/迁移（skill 脚本）
  -> session-cleanup 读取 live-sessions 登记，保留活跃会话
  -> session-migrate 读取 live-sessions 登记，活跃时走硬链接 + 登记更新 + watcher

pi 退出（session_shutdown）
  -> session-liveness-guard 删除自己的登记
  -> tab-color-status 还原本地选项卡默认色（OSC 104;264）
```

### 6.3 会话迁移/清理的共享判定

`session-cleanup` 与 `session-migrate` 对“会话是否正在使用”的判定都来自同一份 `state/live-sessions` 登记（细节见 §14、§15、§16）：

- 登记存在且 PID 存活 ⇒ 活跃：cleanup 保留；migrate 走硬链接迁移并更新登记。
- 登记不存在或 PID 已退出 ⇒ 不活跃：cleanup 可删；migrate 直接移动文件。

---

## 7. 关键设计决策与原因（项目级）

1. **单仓库打成 pi package，用 git 源安装（`git:git@github.com:lubin-8828/pi-agent-kit`）**
   - 原因：用户后续可能在别处修改这些 skill/extension，需要以 GitHub 仓库作为唯一分发与同步来源；pi 把包克隆到受管目录 `~/.pi/agent/git/github.com/lubin-8828/pi-agent-kit`，推送后 `pi update --extensions` 即可在任意机器同步。
   - 代价与约束：pi 更新 git 源包时会执行 `git clean -fdx`，清除受管克隆里所有未跟踪文件（包括运行 pi 时可能生成的 `package-lock.json` 等）；因此所有需交付内容（含 `dependences/notifyOne` 的二进制）必须提交进 git，受管克隆不存放任何未跟踪文件；本机开发仓库 `E:/projects/workspace/pi-agent-kit` 不直接参与加载，须 push 后 `pi update --extensions` 才生效。
2. **只收工作用、本人创建的 skill；第三方/非工作 skill 留在 `~/.pi/agent/skills/`，其余自建资源按主题另建包**
   - 原因：避免把个人娱乐用途或外部维护的 skill 混进工作包维护面；保持包内资源都可控。音乐类三个 skill 已迁到独立 pi package `music-kit`（`git@github.com:lubin-8828/music-kit`），装好后同样从 `~/.pi/agent/git/github.com/lubin-8828/music-kit/skills/` 加载。
3. **skill 通过相对路径调用自身脚本，用环境变量解析 agent 目录**
   - 原因：仓库可放在任意路径、可被 pi 以任意方式加载；脚本不依赖仓库绝对位置，默认值与 pi 自身目录约定一致。
4. **session-liveness-guard 独立成小扩展，而不是把登记逻辑塞进清理脚本**
   - 原因：只有常驻 pi 进程内的扩展才知道“某会话正在被哪个 PID 使用”；清理脚本是离线一次性进程，无法从文件本身可靠判断是否有窗口打开。独立扩展只写一个小 JSON、不改变 pi 行为、失败不影响 pi。
5. **`session-cleanup` 与 `session-liveness-guard` 必须配套发布/说明（详见 §16）**
   - 原因：`--all` / `--name` 模式跳过时间与命名保护，唯一可靠保护就是活跃登记；缺少 guard 登记（未 reload、被卸载）会把正在使用的会话当作未使用而永久删除。因此两者放在同一个包中同装同卸，并在 SKILL.md 与文档中显著说明。
6. **pi-tui-incremental 迁入本包并复用宿主共享模块（peerDependencies）**
   - 原因：集中管理；若把 `@earendil-works/pi-tui` / `pi-coding-agent` 放入 `dependencies` 会加载物理副本导致类身份不一致、patch 失效。只声明 peerDependencies。
7. **pi-tui-incremental 文档并入根 `DESIGN.md` / `CLAUDE.md`，不再保留 `docs/pi-tui-incremental/`**
   - 原因：全仓库只保留一份权威设计文档与一份 Agent 规范，避免多处文档不同步；按用户要求，`DESIGN.md` 按 skill / extension 分章组织，pi-tui-incremental 的设计原样并入 §20。
8. **当前采用单文件分章而不是立刻按规则 4 树状拆分**
   - 原因：用户明确要求 `DESIGN.md` 按 skill 与拓展分成章节编写；当前资源数量与体量仍可由单文件承载。若继续增长，按 CLAUDE.md 规则 4 拆分到 `docs/design/` 并同步更新导航。

---

## 8. 外部依赖与 API 清单

| 依赖/API | 用途 | 文档/来源 |
| --- | --- | --- |
| pi coding agent CLI（`@earendil-works/pi-coding-agent`，当前验证 1.12.0） | 宿主；扩展 API（`pi.on`、`pi.registerCommand`、`pi.appendEntry`）、skill 与 package 加载 | `<pi-coding-agent>/docs/extensions.md`、`docs/packages.md` |
| `@earendil-works/pi-tui`（宿主共享） | pi-tui-incremental 使用的 TUI 组件/布局/渲染 API | 同上 |
| Node.js（ESM `.mjs`、原生 TypeScript 擦除加载） | 运行 skill 脚本与扩展 | https://nodejs.org/ |
| Git / GitHub | 仓库版本管理与分发（`git@github.com:lubin-8828/pi-agent-kit.git`） | — |
| `flash_notify.exe` | `flash-notify` 闪屏提醒；解析顺序：`FLASH_NOTIFY_PATH` → `PATH`（`where`）→ 注册表 `HKCU\Software\Microsoft\Windows\CurrentVersion\Uninstall\flash_notify` 的 `InstallLocation` | 本机安装；源码与构建工程位于 `dependences/notifyOne/`（关系见 §18.6） |
| Windows Terminal | `tab-color-status` 的 OSC 4;264 选项卡背景色生效终端 | Windows Terminal 文档（其他终端会忽略） |
| `pi` 私有 Symbols / 内部方法 | pi-tui-incremental 依赖 `Container[renderChildLines]` 等，按版本适配 | pi-tui 内部实现，无公开文档 |

---

## 9. 开发与调试指南

### 9.1 环境准备与安装

- 本包无构建步骤、无本地 `node_modules` 依赖；扩展由 pi 加载器直接执行 `.ts`。
- 安装（git 源，正式方式）：`pi install git:git@github.com:lubin-8828/pi-agent-kit`；开发时也可单次 `pi -e E:/projects/workspace/pi-agent-kit` 验证本地改动。
- 更新：开发仓库 `git push origin main` 后执行 `pi update --extensions`（默认的 `pi update` 只更新 pi 自身），再 `/reload` 或重启 pi。
- 生效：安装/更新/修改后执行 `/reload` 或重启 pi。

### 9.2 语法与静态检查

```bash
cd E:/projects/workspace/pi-agent-kit
node --check extensions/pi-tui-incremental.ts
# 其余扩展为 .ts，由 pi 加载器校验；.mjs 脚本可在改动后 node --check
node --check skills/session-cleanup/scripts/clean-sessions.mjs
node --check skills/session-migrate/scripts/migrate-session.mjs
```

### 9.3 验证 pi 是否正确加载全部资源

用 pi 自带的 `DefaultResourceLoader` 检查（临时脚本，不提交仓库）：

```js
// /tmp/check-kit-resources.mjs
import { DefaultResourceLoader } from "file:///D:/npmGlobal/node_modules/@earendil-works/pi-coding-agent/dist/core/resource-loader.js";
const loader = new DefaultResourceLoader({
  cwd: "E:/projects/workspace/pi-agent-kit",
  agentDir: "C:/Users/Administrator/.pi/agent",
});
await loader.reload();
const s = loader.getSkills();
const e = loader.getExtensions();
console.log(s.skills.map(x => [x.name, x.filePath]));
console.log("diagnostics", s.diagnostics);
console.log(e.extensions.map(x => x.path ?? x.source));
console.log("errors", e.errors);
```

预期：skill 列表包含本包 3 个 skill（位于受管克隆 `~/.pi/agent/git/github.com/lubin-8828/pi-agent-kit/skills/`）、`music-kit` 包的 3 个音乐 skill（位于 `~/.pi/agent/git/github.com/lubin-8828/music-kit/skills/`）、`~/.pi/agent/skills` 下的个人 skill（`anysearch`、`rshell`）与 `council-mode`（来自 pi-subagents）；extension 列表包含本包 4 个扩展（位于同一受管克隆的 `extensions/`）；`diagnostics` 与 `errors` 均为空。验证时 `cwd` 用任意目录（如 `C:/Users/Administrator`），确保验证的是 pi 实际安装的受管克隆而非开发仓库。

### 9.4 各资源的调试方法

- **session-cleanup**：先直接运行 `node skills/session-cleanup/scripts/clean-sessions.mjs`（默认 dry-run），可加 `--json` / `--verbose` 检查分类；确认无误再加 `--apply`。不要用真实会话目录随意测试 `--apply`。
- **session-migrate**：先 dry-run 看报告，再加 `--apply`；细节与验证方法见 §15。
- **flash-notify**：`/flash-notify status` 查看开关与解析到的 exe 路径。
- **tab-color-status**：在 Windows Terminal 中观察选项卡背景色随运行/空闲切换，退出后恢复默认。
- **pi-tui-incremental**：`node --check extensions/pi-tui-incremental.ts`；运行中 `/tui-incremental` 查看状态、`/tui-incremental reset` 清缓存重绘；性能回归必须用真实会话副本，详见 §20。

### 9.5 开发/修改流程约束

1. 动手前先读本文件与 `CLAUDE.md`。
2. 改行为前先改本文件对应章节（§13–§20 对应资源，项目级约定改 §3–§7），保证自洽，再改代码。
3. 完成后按 §10 与对应资源章节的验收项验证。
4. 提交前确认 `git status` 不含临时文件/会话内容；推送用 `git push origin main`（SSH 即可，HTTPS 需要本机代理）。

---

## 10. 验收清单

| # | 场景 | 预期 |
|---|---|---|
| 1 | `pi install git:git@github.com:lubin-8828/pi-agent-kit`（或本地开发仓库 push 后 `pi update --extensions`）再 `/reload` | 3 个 skill + 4 个 extension 全部从受管克隆加载，无 errors/diagnostics |
| 2 | 本仓库、`music-kit` 包与 `~/.pi/agent/skills` 的个人 skill 共存 | 全部加载，不互相覆盖 |
| 3 | `session-cleanup` 默认 dry-run | 不修改任何文件，输出统计、已命名保留列表、最大 10 个可删项 |
| 4 | `session-cleanup --apply` 时某会话有存活 guard 登记 | 该会话被保留；`--all` / `--name` 模式同样跳过并报告 |
| 5 | `session-migrate` dry-run / `--apply` | 生成/执行正确计划；不覆盖已有目标；活跃会话硬链接迁移后登记更新、watcher 待原进程退出后清理 |
| 6 | `flash-notify` 完毕/提问 | 分别闪绿/黄；`/flash-notify off` 后不再闪且状态持久化 |
| 7 | `tab-color-status` | 运行绿、空闲琥珀，退出恢复默认（仅 Windows Terminal TUI） |
| 8 | `pi-tui-incremental` | 见 §20 验收清单 13 项 |
| 9 | `pi-init-project` | 对任意项目能创建/补齐 `DESIGN.md` 与 `CLAUDE.md`，不覆盖已有内容 |
| 10 | 检查资源加载脚本 | `diagnostics` 与 `errors` 为空，资源路径正确 |

---

## 11. 已知限制

- `flash-notify` 仅 Windows（依赖 `flash_notify.exe`、`where.exe`、`reg.exe`）。
- `tab-color-status` 仅在 Windows Terminal 的 TUI 模式生效，其他终端忽略 OSC 4；非 win32 或不满足 TTY 时直接跳过。
- `session-cleanup` 的活跃判断依赖 PID 存活；PID 复用、guard 未加载/未 `/reload` 时存在误判风险（详见 §16）。
- `session-migrate` 只处理会话文件与 live 登记，不移动项目文件、不改其他配置；`wait-cleanup.mjs` 为未被引用的遗留脚本（见 §15）。
- `pi-tui-incremental` 仅接管 fullscreen TUI，依赖 pi 内部实现（验证版本 1.12.0），宿主升级可能降级/需适配（详见 §20）。
- `pi-init-project` 为纯指引 skill，无程序化强制；是否遵守依赖 Agent 执行。
- 仓库不含自动测试套件；验收靠手工/临时脚本与 §9.3 资源加载检查。

---

## 12. 文档-代码一致性约束

本文档描述的设计与代码必须保持双向一致：

- 任何功能修改：**先改本文档**（保证逻辑自洽），**再改代码**；
- 代码完成后：核对与本文档一致，不一致时**以本文档为准修改代码**；
- 若实践中发现本文档的设计有误，应先在本文档中修正设计并说明原因，再同步代码；
- 项目庞大后按 `CLAUDE.md` 规则 4 树状拆分本文档，拆分后本文档保留为根文档（概述 + 全局约定 + 导航索引），并同步更新 `CLAUDE.md` 的设计文档位置说明。

---

# 第二部分 按资源分章

## 13. Skill：pi-init-project

### 13.1 定位与触发

一个**纯指引型** skill：为任意项目建立并维护 `DESIGN.md`（唯一权威设计依据）与 `CLAUDE.md`（Agent 说明 + 强制工作规则）。触发语：初始化项目文档、创建设计文档/CLAUDE.md、检查文档完整性、补齐设计文档；也适用于新项目立项文档化、老项目补规范、接手陌生项目。

### 13.2 文件与职责

| 文件 | 职责 |
|---|---|
| `skills/pi-init-project/SKILL.md` | 工作流程、必备章节清单、强制规则清单、树状拆分规则 |
| `skills/pi-init-project/templates/DESIGN.template.md` | 设计文档模板（12 个章节） |
| `skills/pi-init-project/templates/CLAUDE.template.md` | CLAUDE.md 模板（项目说明 + 4 条强制规则 + 开发速览） |

### 13.3 工作流程

1. **探查项目**：读目录结构（跳过 `node_modules`、`.git`、`dist`）、已有文档、关键配置与入口（`package.json` 等），总结项目用途、技术栈、核心模块、数据流、外部依赖。
2. **检查/创建设计文档**：默认位置为项目根 `DESIGN.md`。不存在则按模板创建并用探查结果填充（不允许空泛占位符）；已存在则对照必备章节清单，**缺失才补齐，已有内容不覆盖、不改写**；若发现文档与代码明显矛盾，停下来与用户确认以哪边为准。
3. **检查/创建 CLAUDE.md**：位置为项目根 `CLAUDE.md`。不存在则按模板创建；已存在则对照强制规则清单，缺失规则原文补入、已有规则保留原文；必须明确写清设计文档位置。
4. **一致性自检**：核对 CLAUDE.md 规则、设计文档位置指向真实文件；设计文档关键约定（命名、路径、数据结构、命令）与代码一致；输出报告（创建/补齐了什么、遗留待确认项）。

### 13.4 设计文档必备章节（12 项）

1. 项目概述（干什么、解决什么问题、运行环境）
2. 文件结构（目录布局与关键文件职责）
3. 命名与约定（全局统一标识符/键名/路径/前缀，禁止擅自变更）
4. 数据结构（核心数据模型、存储位置与格式）
5. 架构与模块职责（分层/分模块、核心函数/接口）
6. 核心流程（主要业务链路与程序流程，图文化）
7. 关键设计决策与原因（含踩坑记录）
8. 外部依赖与 API 清单（依赖服务、库、平台 API 及文档地址）
9. 开发与调试指南（环境准备、调试方法、热更新/构建注意）
10. 验收清单（可测试场景与预期行为）
11. 已知限制（平台限制、历史遗留、不支持边界）
12. 文档-代码一致性约束（声明本文档权威及修改规则）

说明：模板允许删减不适用章节，但「项目概述、核心流程、关键设计决策、一致性约束」四类不可缺省。

### 13.5 CLAUDE.md 强制规则（4 条）

1. **动手前必读设计文档**：任何任务动手前必须先完整阅读设计文档，不允许未阅读就修改任何文件。
2. **先改设计，再改代码**：修改项目或新开发内容时，必须先修改设计文档并保证逻辑自洽，再改代码；不允许先写代码后补文档。
3. **代码必须与设计文档一致**：完成后核对与设计文档的一致性；不一致时以设计文档为准修改代码；若发现设计文档有误，先在文档中修正设计并说明原因，再同步代码。
4. **树状拆分设计文档**：项目庞大后（经验值：超过约 300 行或模块数超过 3 个）必须按树状拆分：根 `DESIGN.md` 保持精简（概述 + 全局约定 + 模块导航索引），模块细节下沉到 `docs/design/<module>.md`（可继续细分）；每级文档双向导航（子文档注明父文档，父文档索引全部子文档）；CLAUDE.md 引导“先读根文档，再按任务定位子文档，按需加载”；拆分后同步更新 CLAUDE.md 的位置说明，拆分本身也遵循“先改文档再改代码”。

### 13.6 关键决策与约束

- **不覆盖已有内容**：已存在的 `DESIGN.md`/`CLAUDE.md` 只补缺失章节/规则，避免破坏用户已有设计表述；发现矛盾时停下来确认，而不是擅自改。
- **禁止空泛占位符**：模板中的 `<...>` 必须替换为项目实际内容。
- **规则原文优先**：CLAUDE.md 的 4 条强制规则逐字或等价语义存在，已有规则保留原文。
- **纯指引无脚本**：不附带校验程序；正确性由使用它的 Agent 按流程自检。

### 13.7 验证与限制

- 验证：对任意项目触发后，检查产出文档是否含 12 类章节与 4 条规则、位置指向正确、内容与项目实际一致。
- 限制：依赖 Agent 严格遵守；无自动检查/强制机制。

---

## 14. Skill：session-cleanup

### 14.1 定位与触发

批量清理 pi 历史会话的 skill。三种删除范围：

| 用户说法 | 删除范围 | 参数 |
|---|---|---|
| “清理会话”“删一下没命名的”或无额外说明 | 只删未命名、且未在使用的会话（含 subagent 子会话） | 无 |
| “删除全部”“所有会话都删” | 删所有未在使用的会话，**包括已命名** | `--all` |
| “把 XXX 会话删了” | 只删名字为 XXX 的会话（精确匹配、区分大小写） | `--name XXX`（可重复） |

- `--all` 与 `--name` 不能同时使用（脚本报错退出码 2）。
- 默认模式必须先 dry-run 汇报并明确询问确认后才 `--apply`；用户明确说“删除全部”或点名会话视为已确认，可直接 `--apply`（脚本仍先打印范围）。
- `--name` 没命中或存在多个近似名字时停下让用户确认，**不要退化成默认模式**；名字未匹配上不猜，列出已命名会话让用户选。

### 14.2 文件与入口

- `skills/session-cleanup/SKILL.md`：使用规则与参数说明。
- `skills/session-cleanup/scripts/clean-sessions.mjs`：唯一实现，默认 dry-run，`--apply` 才永久删除（不进回收站）。

脚本参数：

| 参数 | 说明 |
|---|---|
| `--apply` | 真正删除；不加仅预览 |
| `--all` | 删除全部未在使用的会话（含已命名） |
| `--name <名字>` | 只删除该名字会话，可重复；精确、区分大小写、只匹配顶层会话 |
| `--verbose` | 列出全部保留项与全部可删除项 |
| `--json` | 输出机器可读的 summary JSON |
| `--keep-recent <分钟>` | 默认模式最近写入保护窗口，默认 30 |
| `--keep-child-hours <小时>` | 默认模式子代理运行保护窗口，默认 24 |
| `--dir <目录>` | 覆盖会话目录（默认 `PI_CODING_AGENT_SESSION_DIR` 或 `<agentDir>/sessions`） |
| `--keep <文件>` | 额外保留某会话文件，可重复 |

固定常量：`TRIVIAL_GRACE_MIN = 2`（空会话宽限 2 分钟）；顶层扫描并发 `mapLimit(topLevelFiles, 8, scanSession)`。

### 14.3 数据结构（summary JSON）

`--json` 输出字段：`sessionsDir`、`mode`（apply/dry-run）、`selection`（default/all/name）、`targetNames`、`totalFiles`、`totalBytes`、`keptFiles`、`keptBytes`、`keptNamedFiles`、`keptProtectedFiles`、`untouchedFiles`、`untouchedBytes`、`staleRegistrations`、`candidateFiles`、`candidateBytes`、`topLevelCandidateFiles`、`topLevelCandidateBytes`、`nestedCandidateFiles`、`nestedCandidateBytes`、`namedCandidateFiles`、`namedCandidateBytes`、`skippedTargets`、`missingTargets`、`kept`（`{file, reason, name, size}`）、`candidates`（`{file, size, nested, name}`）。

### 14.4 保留规则与分类逻辑

所有模式都保留（优先级从高到低）：

1. 当前会话（`PI_SESSION_FILE` 规范化后匹配）；
2. guard 扩展登记的活跃会话（`<agentDir>/state/live-sessions/*.json` 且 PID 存活）；
3. `--keep <文件>` 额外指定保留。

默认模式（`default`）额外保留：

4. 用 `/name` 手动命名的顶层会话（`session_info.name` 非空且不以 `subagent-` 开头）；
5. 有过用户消息（扫描到 `"role":"user"`）、且最近 `--keep-recent` 分钟有写入的文件；
6. 创建不足 2 分钟、还没有任何用户消息的空会话（顶层）；
7. 子代理运行目录中最近 `--keep-child-hours` 小时有写入的 `session.jsonl`。

`--all` 与 `--name` **不使用第 4～7 条**的保护（这正是它们与默认模式的区别）；点名删除正在使用的会话时跳过并在输出报告（`skippedTargets`）。只删除 `.jsonl` 会话记录，不碰 `subagent-artifacts` 等工作产物。

路径规范化：`path.resolve(filePath).replace(/\\/g,"/").toLowerCase()`，用于与会话登记、`PI_SESSION_FILE`、`--keep` 比对。

### 14.5 核心流程

```text
解析参数（--all 与 --name 冲突/--name 缺值 -> exit 2）
  -> 定位 agentDir（PI_CODING_AGENT_DIR 或 ~/.pi/agent）
  -> 定位 sessionsDir（--dir 优先，其次 PI_CODING_AGENT_SESSION_DIR，默认 agentDir/sessions）
  -> loadRegistry(): 扫描 live-sessions/*.json
       可解析 + pidAlive(pid) + sessionFile 字符串 -> live 集合
       否则 -> stale 列表（无法解析 / PID 已退出 / 缺少 sessionFile）
  -> listJsonl(sessionsDir): 递归收集全部 .jsonl
  -> 按相对 sessions 深度分顶层/嵌套；仅顶层解析名字与是否出现用户消息
  -> 逐个文件分类：
       protectedReason（当前会话 / 活跃登记 / --keep）-> kept
       all 模式 -> candidates（跳过保护）
       name 模式 -> 顶层且 name 精确匹配 -> candidates，其余 untouched
       default 模式 -> 按命名/空会话宽限/最近写入/子代理保护决定 kept 或 candidates
  -> 输出终端报告或 JSON
  -> 非 --apply：结束（不修改任何文件）
  -> --apply:
       重新 loadRegistry()（防止扫描期间新启动会话被误删）
       对每个 candidate 再次检查 currentSession/live/extraKeep 与 default 模式 mtime 宽限
       unlinkSync(file)，记录 deletedFiles/deletedBytes/failures
       removeEmptyDirs(sessionsDir, sessionsDir)（递归删空目录，不删 sessions 根）
       删除 finalRegistry.stale 中登记的过期文件（prunedRegistrations）
       输出删除数量、释放空间、清理登记数、失败项（有失败时 exitCode=1）
```

### 14.6 关键决策与原因

- **默认 dry-run，`--apply` 才删除且永久不进回收站**：清理不可逆，用默认预览 + 明确确认兜底。
- **默认模式保守，`--all`/`--name` 显式放飞**：`--all`/`--name` 是用户明确指令，不再用时间/命名保护，否则“删除全部”会删不干净。
- **按 PID 存活判断活跃登记**：不依赖 pi 进程主动注销（异常退出会留陈旧文件）；启动时 guard 与 `--apply` 都会清理死进程登记。
- **活跃登记在删除前重新读取**：扫描可能耗时，期间新开的 pi 窗口会写新登记，二次读取避免误删。
- **只解析顶层会话 JSONL 的名字与用户消息**：降 IO 成本；嵌套子会话按自动名对待，靠子代理时间保护/活跃登记保护。
- **`--name` 只匹配顶层已命名会话且精确区分大小写**：避免歧义误删；未命中宁可不动。

### 14.7 依赖、验证与限制

- 依赖：`session-liveness-guard`（活跃登记，详见 §16）、`PI_SESSION_FILE`、`PI_CODING_AGENT_DIR`、`PI_CODING_AGENT_SESSION_DIR`。
- 验证：dry-run 不修改文件；`--all`/`--name` 与 `--apply` 组合；活跃登记存在时保留；`--name` 未命中 `missingTargets` 与退出行为；空目录清理。
- 限制：PID 存活检查无法识别极罕见的 PID 复用；若 guard 未加载或旧窗口未 `/reload`，`--all`/`--name` 会把该窗口会话当作未使用（见 §16 运维约束）；不处理非 `.jsonl` 工作产物。

---

## 15. Skill：session-migrate

### 15.1 定位与触发

把一条 pi 会话记录迁移到新的工作目录，使下次在该目录执行 `pi --resume` / `pi --continue` 能打开此会话，并保证活跃进程继续正常追加消息。触发说法：把当前会话迁到 X、迁移 pi 会话、切换会话工作目录、migrate session to directory。只处理会话记录与 live 登记，不移动用户项目文件，不修改系统其他配置。

### 15.2 文件与职责

| 文件 | 职责 |
|---|---|
| `skills/session-migrate/SKILL.md` | 使用说明、步骤、验证、安全注意 |
| `skills/session-migrate/scripts/migrate-session.mjs` | 迁移实现：含常规迁移与内部 `--cleanup` watcher 模式 |
| `skills/session-migrate/scripts/wait-cleanup.mjs` | 独立遗留清理脚本（带 inode `sameFile` 校验、`sleepSync`），**当前未被 `migrate-session.mjs` 或 SKILL.md 引用**；`migrate-session.mjs` 派生自身进程 `--cleanup` 完成清理 |

### 15.3 参数与输入解析

| 参数 | 说明 |
|---|---|
| `--session <path-or-id>` | 会话文件路径或会话 id；省略时依次使用 `PI_SESSION_FILE`、`PI_SESSION_ID` |
| `--target <dir>` | 目标工作目录（必须已存在且是目录）；支持 `~`、`~/...`、Git Bash/WSL 路径 `/e/...`、`/mnt/e/...`、`/cygdrive/e/...` |
| `--agent-dir <dir>` | 覆盖 pi agent 目录（默认 `PI_CODING_AGENT_DIR` 或 `~/.pi/agent`） |
| `--apply` | 真正写入；不加仅预览（dry-run） |
| `--json` | 输出 JSON 报告（`{ok, action, sessionId, source, targetFile, oldCwd, newCwd, live, pid?, watcherPid?}`） |
| `--help` / `-h` | 显示帮助 |
| 内部参数 | `--cleanup`、`--pid`、`--old-path`、`--old-dir`、`--agent-root`（watcher 自调用） |

解析细节：

- `--session`：若解析为已存在文件则直接用；否则在 `<agentDir>/sessions` 下递归找文件名以 `_<id>.jsonl` 结尾的文件，多个匹配报错要求指完整路径，无匹配报未找到。
- 路径比较键 `comparisonKey`：`path.resolve` + 存在则 `realpathSync.native`，Windows 下转小写（用于判断是否同目录/同文件）。
- `encodeSessionDirName(cwd)`：`path.resolve(cwd)` → 去首 `/` 或 `\` → `/`、`\`、`:` 替换 `-` → 前后包 `--`。
- 目标不存在/不是目录 → `CliError(..., 2)`。
- 退出码约定：`0` 成功（含 `already_in_target`）、`1` 参数/环境错误、`2` 拒绝执行（目标不存在、冲突、覆盖风险等）。

### 15.4 核心流程

```text
main -> parseArgs -> 无 --target 报错
migrate():
  1. 解析 agentDir、规范化 target 并校验目录存在
  2. 解析 source 会话文件，readSession() 读首行 JSON 校验 SessionHeader
     （type === "session"、id、cwd 均为 string），rest 保留首行换行后的原始字节
  3. comparisonKey(oldCwd) === comparisonKey(target) -> already_in_target（不写任何文件）
  4. 计算 newDir = <agentDir>/sessions/--<编码 target>--/，newFile = newDir/<source 文件名>
     若 newFile 已存在：
       与 source 为同一文件 -> already_in_target
       否则报错拒绝覆盖（exit 2）
  5. readLiveRegistry(agentDir, sessionId)：读 state/live-sessions/<id>.json，
     pid 存活（process.kill(pid,0) 或 EPERM）则 live=true
  6. 未 --apply -> 返回 dry_run 报告（含 live/pid），不写文件
  7. --apply:
     newContent = JSON.stringify({ ...header, cwd: target }) + rest
     （只改首行 cwd，其余字节原样保留）
     a) 不活跃：
        writeAtomic(newFile, newContent)（临时文件 <file>.tmp-<pid>-<ts> + rename）
        unlinkSync(source)
        失败则报错提示手动删除新文件
        tryRemoveOldDir(agentDir, dirname(source))（仅默认 --cwd-- 目录且为空才删）
        若存在陈旧 live 登记文件则 unlink
        -> action = migrated
     b) 活跃：
        writeAtomic(newFile, newContent)
        rename source -> <source>.migrate-bak-<timestamp>
        linkSync(newFile, source)（旧路径成为指向新 inode 的硬链接）
        失败则 rollback（恢复 backup、删除 newFile）并报错
        删除 backup（旧文件内容）
        更新 live 登记 JSON：{...entry, sessionFile: newFile, cwd: target}，原子写回
        失败报错提示手动更新 live 登记文件
        spawn 自身（process.execPath + SELF + --cleanup --pid <pid> --old-path <source>
              --old-dir <dirname(source)> --agent-root <agentDir>）
              detached、stdio ignore、windowsHide、unref
        -> action = migrated，含 watcherPid
runCleanup(--cleanup):
  循环 sleep 1s 直到 pid 不存活
  lstat oldPath 是文件或符号链接则 unlink
  尝试删除空的旧 cwd 默认目录
```

### 15.5 关键决策与原因

- **只改写首行 `cwd`，`rest` 按原字符串拼回**：最大限度保留会话内容字节不变，避免解析/重序列化消息丢信息。
- **活跃会话用硬链接而非直接移动**：原 pi 进程仍持有旧路径句柄持续追加写入；把旧路径变成指向新 inode 的硬链接后，两边看到同一文件，进程继续写旧路径即写入新文件；退出后由 detached watcher 删除旧链接，避免旧目录残留。
- **活跃判断复用 `live-sessions` 登记**：与 cleanup 共用同一事实来源（guard 登记的 PID）；没有登记就按不活跃直接移动，简单可靠。
- **原子写 + 目标冲突中止**：先写临时文件 rename；目标已存在且非同一文件直接拒绝，避免覆盖其他会话。
- **watcher 用自身脚本的 `--cleanup` 模式**：不需要额外依赖/独立文件即可在 Windows 上后台等待原 PID 退出；使用 detached + windowsHide + unref 不阻塞调用方。`wait-cleanup.mjs` 是更早的独立版本（带 inode 级 `sameFile` 校验），当前未接入（见 §15.2）。
- **迁移活跃会话时同步更新 live 登记的 `sessionFile` 与 `cwd`**：保证后续 cleanup/migrate 能正确识别它在新路径下仍然活跃；普通登记文件按 `sessionId.json` 命名不变，guard 进程退出时按 id 删除也不受影响。

### 15.6 验证、回滚与限制

- 验证：先 dry-run 看 source/target/oldCwd/newCwd/live；`--apply` 后检查新文件在上项目录、旧文件（或硬链接）状态；活跃会话退出 pi 后确认旧链接与空旧目录被 watcher 删除；`cd /d "<目标>" && pi --resume` 或 `pi --session <id>` 可打开；`--json` 输出结构正确。
- 回滚：会话内容仅首行 cwd 被改且文件被迁移；按反向目录再执行一次本脚本即可（活跃时同样走硬链接流程）。
- 安全：不要对同一活跃会话同时运行多个迁移（目标已存在会拒绝）；不要在会话文件仍被写入时手工复制/截断；不要输出或记录会话内容里的消息文本到日志（报告只含路径、id、pid、状态）。
- 限制：只处理 `.jsonl` 会话文件与 live 登记，不搬工作产物/项目文件；目标目录必须预先存在；`wait-cleanup.mjs` 孤立遗留未调用。

---

## 16. 协同机制（重点）：session-cleanup × session-liveness-guard

> **这两个资源是配套设计、必须成对工作的。**
> `session-liveness-guard` 负责在 pi 进程存活期间持续登记“哪个 PID 正在使用哪个会话文件”；
> `session-cleanup` 把这份登记当作“绝不删除”的最高优先级依据之一。
> 没有 guard 的登记，cleanup 无法知道某个会话正被另一个 pi 窗口打开；尤其是 `--all` / `--name` 模式跳过了所有时间/命名保护，唯一可靠护栏就是这份活跃登记。

### 16.1 为什么必须配套

- pi 的会话只是磁盘上的 JSONL 文件，没有锁文件；离线清理脚本无法仅凭文件判断是否有 pi 窗口正打开它。
- 默认清理模式虽然有时间窗口（30 分钟）/命名/子代理保护，但一个**长时间开着且未命名**的 pi 窗口如果超过 30 分钟没有写入，也会被默认模式当作可删除；`--all`/`--name` 更是只保留当前会话 + 活跃登记 + `--keep`。
- 删除是不可逆的（`unlinkSync`，不进回收站）。因此必须有进程级事实来源：guard 在 pi 进程内运行，进程活着一律有登记，进程死了登记自动失效（按 PID 判活），既不误删也不永久占位。

### 16.2 完整数据流

```text
┌──────────────────────────── pi 进程（每个打开的 pi 窗口各一个）────────────────────────────┐
│ session-liveness-guard:                                                                  │
│   session_start:                                                                         │
│     1) 首次运行先 pruneDeadRegistrations()：扫描 live-sessions/*.json，PID 已死的删掉     │
│     2) 若 ctx.sessionManager.getSessionFile() 存在：                                      │
│        写 <agentDir>/state/live-sessions/<sessionId>.json                                │
│        {version:1, pid:process.pid, sessionId, sessionFile:resolve(...), cwd,            │
│         registeredAt:ISO}                                                                │
│        写入方式：先写 <file>.<pid>.tmp，再 renameSync 原子替换                              │
│     3) 任何异常吞掉，不影响 pi 正常运行                                                    │
│   session_shutdown:                                                                      │
│     若本进程登记过且文件里 pid === process.pid，则 unlink 该登记                           │
└──────────────────────────────────────────────────────────────────────────────────────────┘
                          │ 写 / 删
                          ▼
        <agentDir>/state/live-sessions/<sessionId>.json
                          │ 读取（只认可解析 + pidAlive + sessionFile 字符串）
      ┌───────────────────┼─────────────────────────────────────────────┐
      ▼                   ▼                                             ▼
session-cleanup      session-migrate                            （guard 自己的下次启动
  loadRegistry():     readLiveRegistry(agentDir, id):             或 cleanup --apply 时清理
   live Set            登记存在且 PID 存活 -> live=true            PID 已死的陈旧登记）
  norm(sessionFile)    活跃 -> 硬链接迁移 + 更新登记 sessionFile/cwd
  文件分类时优先       不活跃 -> 普通移动
  保护活跃会话
  --apply 前重新
  loadRegistry 再跳过
  活跃文件；删除后
  清理 stale 登记
```

### 16.3 具体判定规则与接口契约

1. **登记写入约定**（guard）：
   - 目录：`<agentDir>/state/live-sessions`（`PI_CODING_AGENT_DIR` 或 `~/.pi/agent`）。
   - 文件名：`<sessionId>.json`（key 是 sessionId，不是路径）；内容见 §4.3。
   - 原子写：先写 `<file>.<pid>.tmp`，`renameSync` 到目标；避免 cleanup 读到半截 JSON（半截会被视为 stale）。
   - 失败静默：登记失败不影响 pi；此时会话只能靠 cleanup 的默认保护（对 `--all`/`--name` 无保护）。
2. **读取判定约定**（cleanup / migrate）：
   - `pidAlive(pid)`：`Number.isInteger(pid) && pid > 0`，`process.kill(pid, 0)` 成功或抛 `EPERM` 都视为存活（EPERM 说明进程存在但无权限）。
   - `sessionFile` 规范化后与待删/待迁移文件比对：`path.resolve(...).replace(/\\/g,"/").toLowerCase()`（cleanup 口径，匹配 Windows 大小写不敏感路径）。
   - cleanup 中保护优先级：`当前会话（PI_SESSION_FILE） > 活跃登记（live Set） > 手动保留（--keep）`，命中任何一个都进入 `kept`，不进入 candidates。
   - cleanup `--apply` 删除前**重新读一次 registry**：若扫描期间某个候选文件变成活跃登记，则跳过不删；删除完成后清掉 `stale` 列表中 PID 已死的登记文件。
   - migrate：登记存在且 PID 存活 ⇒ `live=true`，走硬链接流程（§15.4 7b）；迁移成功后把登记的 `sessionFile` 更新为新文件路径、`cwd` 更新为目标目录（保持按 sessionId 的文件名不变，guard 退出时仍能按 id 删除）；不活跃时若存在陈旧登记文件则顺手删除。
3. **“正在使用”的覆盖边界**：
   - 只要 pi 进程存活且 guard 在该进程内已加载并运行，登记就在，cleanup `--all`/`--name` 也会跳过它并输出 `跳过（活跃登记）`。
   - 同一会话在多个窗口打开？登记以 sessionId 为键，后启窗口覆盖同一个文件（内容以最后写入为准）；清理时仍视为活跃，不会删。

### 16.4 运维约束（使用这两个资源时必须遵守）

- **首次安装本包或升级 guard 后**：每个已经打开的 pi 窗口必须执行 `/reload`（或重启）才会运行 guard 的 `session_start` 登记逻辑。没 `/reload` 的旧窗口不会登记，其会话在 cleanup `--all`/`--name` 下会被当成“未在使用”。
- **执行 `--all` / `--name` 前**：确认所有开着的 pi 窗口都已 `/reload` 过，或先把它们关闭；拿不准时先用默认模式 dry-run 检查“保留的已命名会话/活跃/受保护”列表。
- **异常退出**：pi 崩溃/被强杀留下的登记，其 PID 已死，会被 cleanup 的 `loadRegistry` 视为 stale（不保护任何文件，并在 `--apply` 时清理），也会被 guard 下一次 `session_start` 的 `pruneDeadRegistrations` 清理；不会永久阻塞删除或迁移。
- **guard 被卸载/禁用时**：`session-cleanup` 仍能运行，但只剩当前会话/`--keep`/默认模式的时间与命名保护；不要在这种情况下使用 `--all` / `--name`。
- **两资源必须一起发布**：`session-cleanup` 的 SKILL.md 明确写出依赖 `pi-agent-kit` 包中的 `extensions/session-liveness-guard.ts`（随包自动加载）；调整其中任一方的数据格式（登记字段、PID 判定、路径规范化）必须同步修改另一方并更新本节。

### 16.5 协同验收场景

| # | 场景 | 预期 |
|---|---|---|
| 1 | 两个 pi 窗口 A/B 都加载 guard，cleanup `--all`（非 apply） | A、B 会话均在 kept（reason 活跃登记），不出现在 candidates |
| 2 | 窗口 B 存活期间执行 `--all --apply` | A/B 会话保留；输出明确提示跳过；其余未使用会话被删 |
| 3 | 关闭 B 后（session_shutdown 删除登记）再 `--all --apply` | B 的会话可被删除（无残留登记） |
| 4 | 强杀 pi 留下陈旧登记后 `--all --apply` | 陈旧登记被识别为 stale 并清理，对应会话可被删除 |
| 5 | 活跃会话执行 session-migrate `--apply` | 硬链接迁移成功，live 登记 `sessionFile`/`cwd` 更新；之后 cleanup 仍视其为活跃并保留新路径文件 |
| 6 | guard 未加载的窗口打开会话，cleanup `--all` | 会误判为未使用（已知风险）；SKILL.md 要求先 `/reload`，验收以确认约束提示存在为准 |

---

## 17. Extension：session-liveness-guard

### 17.1 定位与职责

pi 全局扩展：登记当前进程正在使用的会话文件，让 `session-cleanup` skill 可靠判断“哪些会话正被某个 pi 窗口打开”，从而绝不删除活跃会话。**只写一个很小 JSON，不修改 pi 的任何行为**。与 `session-cleanup` 的协同机制见 §16。

### 17.2 文件与配置

- 唯一文件：`extensions/session-liveness-guard.ts`（无外部配置项）。
- 登记目录：`<agentDir>/state/live-sessions`，其中 `agentDir = PI_CODING_AGENT_DIR || ~/.pi/agent`。
- 登记文件：`<sessionId>.json`，字段见 §4.3：`version: 1`、`pid`、`sessionId`、`sessionFile`（`resolve` 后绝对路径）、`cwd`、`registeredAt`。

### 17.3 核心流程

```text
默认导出函数(pi):
  状态：registeredSessionId?: string；pruned: boolean

  pi.on("session_start"):
    if (!pruned) { pruned = true; pruneDeadRegistrations(); }
    sessionFile = ctx.sessionManager.getSessionFile()
    sessionId   = ctx.sessionManager.getSessionId()
    if (!sessionFile) return
    try:
      mkdirSync(registryDir, {recursive:true})
      temp = <registryDir>/<sessionId>.json.<process.pid>.tmp
      payload = { version:1, pid:process.pid, sessionId,
                  sessionFile: resolve(sessionFile), cwd: ctx.sessionManager.getCwd(),
                  registeredAt: new Date().toISOString() }
      writeFileSync(temp, JSON.stringify(payload, null, 2) + "\n", "utf8")
      renameSync(temp, file)          // 原子替换
      registeredSessionId = sessionId
    catch: 忽略（登记失败不影响 pi）

  pi.on("session_shutdown"):
    if (!registeredSessionId) return
    try:
      data = JSON.parse(readFileSync(file, "utf8"))
      if (Number(data.pid) === process.pid) unlinkSync(file)
    catch: 忽略（文件可能已被清理）
    registeredSessionId = undefined
```

`pruneDeadRegistrations()`：读取 `registryDir` 下全部 `.json`，逐个 `JSON.parse`；`pidAlive(Number(data.pid))` 为假则 `unlinkSync`；解析失败也直接删除；目录读取失败时返回。

### 17.4 关键决策与原因

- **独立小扩展，不侵入 pi 行为**：只监听 `session_start` / `session_shutdown`，所有错误吞掉，保证即使登记失败也不影响正常会话。
- **只按 PID 判活，不写心跳**：进程存活期间登记即有效，进程死了立即失效；无需定时写盘。
- **启动时清理一次死进程登记**：防止长期运行积累垃圾；因为每个进程只需清一次（`pruned` 标记），多窗口同时启动也不重复扫描。
- **写入走临时文件 + rename**：cleanup 可能在任意时刻读取，原子替换避免读到半截 JSON 被误判 stale。
- **shutdown 删除前校验文件内 pid 等于本进程 pid**：防止多开/会话 id 复用时误删其他进程的登记。
- **文件名用 sessionId**：与 pi 会话 id 一致，cleanup 可直接由登记定位到会话文件（登记内容里也有 `sessionFile`），migrate 按 `<id>.json` 读写更新。

### 17.5 依赖、验证与限制

- 依赖：pi 扩展 API（`pi.on("session_start"|"session_shutdown")`、`ctx.sessionManager.getSessionFile/getSessionId/getCwd`）、Node `fs`。
- 验证：启动 pi 后 `state/live-sessions/<id>.json` 存在且内容正确；退出后文件消失；强杀后下次启动或 cleanup 能清理陈旧登记；无 sessionFile（如某些非持久化会话）时不写登记且不报错。
- 限制：仅在 `session_start` 登记，已打开窗口安装/更新后需 `/reload` 或重启才生效；不处理 PID 复用的极端情况；无跨用户权限处理。

---

## 18. Extension：flash-notify

### 18.1 定位与行为

pi 全局扩展：回答完毕 / 等待提问时调用本机 `flash_notify.exe` 闪屏提醒：

- Agent 完全空闲（`agent_settled`）且最后一条 assistant 文本**不是提问** → 绿色 `#00d700`；
- 最后一条 assistant 文本看起来是在向用户提问 → 黄色 `#edc600`；
- 命令 `/flash-notify on|off|status` 控制开关并持久化到会话条目。

### 18.2 配置常量与可变状态

```ts
const COLOR_DONE = "#00d700";       // 回答完毕（绿）
const COLOR_QUESTION = "#edc600";   // 询问用户（黄）
const FLASH_NOTIFY_PATH: string | null = null; // 指定绝对路径则跳过自动解析
const ONLY_TUI = false;             // true = 仅交互模式；false = print/rpc 等后台模式也闪
const DEBOUNCE_MS = 800;            // 两次闪烁最小间隔
```

模块级状态：`flashPath: string | null`（解析到的 exe）、`lastAssistantText: string`（本轮最后 assistant 文本）、`lastFlashAt: number`（防抖）、`enabled: boolean`（默认 true，可由会话条目恢复）。

### 18.3 核心流程

```text
session_start:
  flashPath = resolveFlashPath()
    1) FLASH_NOTIFY_PATH 非空 -> 直接返回
    2) spawnSync("where", ["flash_notify"]) 成功 -> stdout 第一行 .exe 路径
    3) spawnSync("reg", ["query", "HKCU\\Software\\Microsoft\\Windows\\CurrentVersion\\Uninstall\\flash_notify",
                         "/v", "InstallLocation"]) -> 匹配 InstallLocation REG_SZ <dir> -> join(dir,"flash_notify.exe")
    4) 都失败 -> null（并 ctx.ui.notify 警告“扩展已待机”）
  遍历 ctx.sessionManager.getEntries()：
    若 entry.type === "custom" 且 entry.customType === "flash-notify-state"，
    则 enabled = (entry.data?.enabled !== false)

agent_end(event):
  从 event.messages 末尾向前找第一条 assistant 文本消息（extractText 只拼接 content 中 type==="text" 的块并 trim），
  找到则保存到 lastAssistantText

agent_settled:
  if (!enabled) return
  if (ONLY_TUI && ctx.mode !== "tui") return
  color = looksLikeQuestion(lastAssistantText) ? COLOR_QUESTION : COLOR_DONE
  flash(color)

flash(color):
  if (!flashPath) return
  if (now - lastFlashAt < DEBOUNCE_MS) return
  lastFlashAt = now
  spawn(flashPath, [color], { detached:true, stdio:"ignore", windowsHide:true })
    .on("error", 忽略); child.unref()   // 绝不阻塞 pi

/flash-notify on|off|status:
  on/off -> 改 enabled，pi.appendEntry("flash-notify-state", {enabled})，ctx.ui.notify 提示
  ""/status -> notify 当前开关与解析路径
  其他 -> notify 用法
```

`looksLikeQuestion(text)` 启发式：只看末尾 400 字符（`tail = t.slice(-400)`）：
1. 以问号结尾（容忍结尾 markdown 符号/括号/引号/空白/标点）：`/[?？]["'`)\]*_>~\s,。！!]*$/`；
2. 或匹配常见确认/询问句式：`需要我(做|帮|继续|处理|修改|调整)`、`要不要我`、`是否(需要|希望|确认|要)`、`请(确认|选择|告诉我|提供|输入)`、`你(想|希望|打算)(让我)?(怎么|如何|继续|选|我)`、`可以吗[。！!.\s]*$`、`行吗[。！!.\s]*$`、`怎么样[。！!.\s]*$`。

### 18.4 关键决策与原因

- **`agent_settled`（完全空闲）而不是 `agent_end` 触发闪屏**：避免重试、压缩续跑、排队消息期间误闪；只在真正等待用户输入时提醒。
- **区分完毕/提问颜色**：让用户远距离就能判断是否需要回来处理问题（黄）还是仅完成（绿）。
- **三级解析 exe 路径**：兼容 PATH 安装、setup.exe 写注册表安装、以及手动指定路径；找不到时扩展待机不报错。
- **异步 detach + windowsHide + error 吞掉**：闪屏工具失败/卡顿绝不阻塞 pi 或闪控制台窗口。
- **800ms 防抖**：避免连续事件导致重复闪屏。
- **开关持久化在会话条目**（`pi.appendEntry("flash-notify-state", {enabled})`）：恢复历史会话时保持用户上次选择。

### 18.5 依赖、验证与限制

- 依赖：本机 `flash_notify.exe`（接受颜色参数，如 `#00d700`）、Windows `where.exe` 与 `reg.exe`；pi 扩展事件 `session_start` / `agent_end` / `agent_settled`；命令 `flash-notify`。
- 验证：运行中 `/flash-notify status` 显示路径与开关；普通回答结束闪绿、末尾提问闪黄；`/flash-notify off` 后不闪，`/reload` 或恢复会话后仍关闭。
- 限制：仅 Windows；无 exe 时静默待机（有 warning 通知）；提问判断是启发式，可能对非典型问法误判；`ONLY_TUI` 默认 false（后台模式也闪）。

### 18.6 与 `dependences/notifyOne` 的关系

`dependences/notifyOne/` 是 `flash_notify.exe` 的**源码与构建工程**（原独立项目 `E:\projects\plugins\notifyOne` 并入本仓库），`extensions/flash-notify.ts` 是它的**调用方**：

```text
extensions/flash-notify.ts（pi 扩展，本仓库维护的生效版本）
        │ 运行时：spawn(flashPath, ["#RRGGBB"])，detached / windowsHide
        ▼
本机已安装的 flash_notify.exe（由 setup.exe 释放；解析顺序见 §18.3）
        ▲ 构建产物来源
依赖关系（运行时不经此路径）
dependences/notifyOne/
  ├── main.go / go.mod / rsrc.syso     -> 编译 flash_notify.exe
  ├── setup/                           -> 编译 setup.exe（embed flash_notify.exe）
  ├── build.bat                        -> 依次生成 rsrc.syso、flash_notify.exe、setup.exe
  ├── scripts/                         -> install/uninstall 脚本（安装到本机并写 PATH/注册表）
  ├── docs/design.md                   -> Flash Notify 原始详细设计（本文档 §18 为扩展侧权威设计）
  └── pi-extension/flash-notify.ts     -> 扩展原始副本（与 extensions/flash-notify.ts 目前仅安装注释不同）
```

约定与边界：

- **运行时契约**：`extensions/flash-notify.ts` 只负责以颜色参数调用 `flash_notify.exe` 并 detach；exe 闪烁 3 次后自行退出。扩展**不会**直接从 `dependences/notifyOne/` 启动 exe，而是按 §18.3 三级解析本机已安装的 exe。
- **依赖方向单一**：`dependences/notifyOne/` 不依赖 pi 或 `extensions/flash-notify.ts`；`pi-extension/flash-notify.ts` 只是历史副本，**生效版本始终是 `extensions/flash-notify.ts`**，不要改副本。
- **改动顺序**：若需调整 exe 行为或调用参数，按规则 2 先改本 DESIGN.md §18/§8，再改 `extensions/flash-notify.ts` 与 `dependences/notifyOne/` 源码；重新编译（`build.bat`）后运行 `setup.exe` 安装到本机（仅在仓库里更新 exe 不会让运行时生效）。
- 原项目中的杂项文件 `nul`（内容为系统错误提示文本，非工程内容）未复制；其余源码、产物、脚本与文档完整保留。

---

## 19. Extension：tab-color-status

### 19.1 定位与行为

pi 全局扩展：用 Windows Terminal 选项卡背景色反映 Agent 状态（仅 TUI 模式）：

- Agent 运行中（模型回答/调工具/重试/压缩续跑） → 背景 `#02e066`（绿）；
- Agent 完全空闲（回答完毕、等待提问、会话刚打开） → 背景 `#ffb300`（琥珀）；
- pi 退出 / 切换会话 → 恢复选项卡默认颜色。

原理：Windows Terminal 把选项卡前景/背景映射为调色板虚拟索引 263/264；应用可用 OSC 4;264;rgb:RR/GG/BB 实时改写当前 tab 背景色，不依赖窗口标题，也不改变文字颜色；非 Windows Terminal 会忽略该序列。

### 19.2 配置与实现

```ts
const COLOR_RUNNING = "rgb:02/e0/66"; // #02e066 绿色：Agent 运行中
const COLOR_IDLE = "rgb:ff/b3/00";    // #ffb300 琥珀：回答完毕 / 刚打开
const TAB_BG_INDEX = 264;             // Windows Terminal 选项卡背景色调色板索引
let currentColor: string | null = null; // 去重用
```

```text
writeTerminalSequence(seq):
  仅 process.platform === "win32" 且 process.stdout.isTTY 才写
  优先 writeSync(process.stdout.fd, seq)（立即生效、退出不丢），异常回退 process.stdout.write

setTabBackground(rgb):
  if (currentColor === rgb) return
  currentColor = rgb
  writeTerminalSequence(`\x1b]4;${TAB_BG_INDEX};${rgb}\x1b\\`)

resetTabBackground():
  currentColor = null
  writeTerminalSequence(`\x1b]104;${TAB_BG_INDEX}\x1b\\`)

事件（全部仅在 ctx.mode === "tui" 时执行）：
  session_start    -> setTabBackground(COLOR_IDLE)   // 刚打开/新会话/resume/reload
  agent_start      -> setTabBackground(COLOR_RUNNING)
  agent_settled    -> setTabBackground(COLOR_IDLE)   // 无重试/压缩/排队续跑
  session_shutdown -> resetTabBackground()           // 退出/切会话恢复默认，避免污染 shell
```

### 19.3 关键决策与原因

- **用 OSC 4;264 改调色板中的 tab 背景色**：不依赖窗口标题，不影响文字颜色，且是 Windows Terminal 支持的合法能力。
- **只在 `win32` + `stdout.isTTY` + `ctx.mode === "tui"` 时写**：非 Windows / 非交互模式不会看到该序列，直接跳过；避免污染输出流。
- **`writeSync` 同步写**：切色立即生效，退出清除序列不会留在 stdout 缓冲里丢失。
- **`currentColor` 去重**：避免重复写相同 OSC 序列。
- **`agent_settled` 才回空闲色**：与 flash-notify 一致，重试/压缩续跑期间保持运行色。
- **`session_shutdown` 恢复默认（OSC 104;264）**：不把颜色残留到后续 shell 标签页。

### 19.4 依赖、验证与限制

- 依赖：Windows Terminal、Node `writeSync`、pi 事件 `session_start`/`agent_start`/`agent_settled`/`session_shutdown` 及 `ctx.mode`。
- 验证：在 Windows Terminal 中启动 pi（TUI）：打开即琥珀色；发送消息运行中变绿；结束后回琥珀；退出后选项卡恢复默认色。
- 限制：仅 Windows Terminal 生效（其他终端忽略 OSC 4）；仅 fullscreen/交互 TUI（`ctx.mode === "tui"`）；非 win32 或无 TTY 时静默不生效；不改变文字颜色。

---

## 20. Extension：pi-tui-incremental

> 本章由原 `docs/pi-tui-incremental/DESIGN.md` 并入，保留其全部设计与踩坑记录；路径与文档位置已按合并后的 pi-agent-kit 项目更新。

pi-tui-incremental 是一个 pi coding agent 扩展，用于解决长会话在 fullscreen TUI 下越用越卡的问题。

原版 pi-tui 每一帧都会遍历并重渲染整个 transcript（`documentContainer -> chatContainer` 下的全部消息组件），再把所有行扁平化交给 layout。会话越长，组件和行数越多，每帧开销越大。本扩展把 transcript 改为“绿色窗口（green window）”虚拟渲染：

- 只渲染当前视口附近的目标高度约为 `3 × viewportHeight` 的连续消息块；
- 窗口外的历史消息保留按块缓存的渲染结果，滚动时按需取用/重建；
- 只对当前窗口及滚动条、搜索高亮、鼠标命中、复制选区提供与真实文档一致的虚拟视图；
- 借助 pi 扩展共享 `@earendil-works/pi-tui` 模块实例的机制，以运行时 monkey-patch 方式接入，不修改 pi 的安装文件。

目标用户：在 pi fullscreen TUI 中打开长会话、需要保持流式输出和滚动/搜索/复制交互流畅的用户。

### 20.1 运行环境

| 项 | 说明 |
| --- | --- |
| 宿主/平台 | pi coding agent 扩展（`pi` CLI，fullscreen TUI，TuiAltScreen） |
| 操作系统 | 跨平台（代码不依赖特定系统；当前主要验证环境为 Windows + Git Bash） |
| 技术栈 | TypeScript（由 pi 扩展加载器直接加载 `extensions/pi-tui-incremental.ts`）、ESM、Node.js |
| 宿主版本 | 当前验证于 `@earendil-works/pi-coding-agent` 1.12.0 |
| 外部文档 | Pi 扩展文档：`<pi-coding-agent>/docs/extensions.md`；Pi 包文档：`<pi-coding-agent>/docs/packages.md` |

### 20.2 相关文件

```
pi-agent-kit/
├── package.json                                 # Pi 包清单与 peerDependencies（pi.extensions 指向 ./extensions）
├── DESIGN.md                                    # 本文件（§20 为 pi-tui-incremental 设计）
├── CLAUDE.md                                    # 面向 Agent 的项目说明与强制规则
└── extensions/
    └── pi-tui-incremental.ts                    # 扩展全部实现（钩子、虚拟窗口控制器、滚动/搜索/滚动条、命令）
```

说明：验证脚本与历史会话副本目前位于项目外的临时目录，不属于仓库文件；不要在项目内提交任何真实会话内容。

### 20.3 命名与约定（本扩展相关）

| 约定 | 值 | 用途 |
| --- | --- | --- |
| 扩展身份 | `pi-tui-incremental`（`pi-agent-kit` 包内的扩展） | 扩展文件名 `extensions/pi-tui-incremental.ts`；仓库根 `package.json` 的 `name` 为 `pi-agent-kit` |
| Pi 扩展入口 | `./extensions/pi-tui-incremental.ts` | 仓库根 `package.json` 的 `pi.extensions` 指向 `./extensions`，自动加载该文件 |
| 命令名 | `tui-incremental` | 用户通过 `/tui-incremental` 查看状态或执行 `reset` |
| 全局调试对象 | `globalThis.__piTuiIncremental` | 暴露 `activeController`、`stats`、`snapshot()`、`ensureInstalled()` |
| 进程级运行时状态 | `globalThis.__piTuiIncrementalRuntime` | 跨扩展重载共享 hooks 状态、owner 映射、controller 映射 |
| 私有符号描述名 | `renderChildLines`、`renderedChildLines` | pi-tui `Container` 内部 Symbol，按 `Symbol.description` 查找 |
| 依赖声明 | `peerDependencies` 中 `@earendil-works/pi-tui: "*"`、`@earendil-works/pi-coding-agent: "*"` | 宿主提供的共享模块，禁止放入 `dependencies` 或打包物理副本 |
| 窗口目标高度 | `max(3 × H, H + 1)` | H 为有效视口高度（行） |
| 滚动条模式 | `"auto"` / `"always"` / `"hidden"` | 与原版 ScrollView 设置语义一致 |
| 自动隐藏延迟 | `scrollView.scrollbarHideDelayMs`（默认约 1000ms） | auto 模式下临时滚动条隐藏计时 |

### 20.4 数据结构

核心状态都位于 `extensions/pi-tui-incremental.ts`，通过 `globalThis` 与 pi 内部 Symbol 接入。

```ts
interface HookBlock {
  uid: number;                    // 块唯一编号
  active: boolean;                // 是否仍属于当前 chatContainer
  controller: IncrementalController;
  component: any;                 // chatContainer 的直接子组件
  index: number;                  // 在 chatContainer.children 中的逻辑序号
  width: number;                  // lines 缓存对应宽度
  lines?: string[];               // 该块最近一次渲染结果
  height: number;                 // lines.length（或估算值）
  dirty: boolean;                 // 内容变化，需要重新 render
  inWindow: boolean;              // 是否属于当前绿色窗口
  searchDirty: boolean;           // 搜索文本缓存失效
  searchLowerLines?: string[];    // 归一化后的可搜索行
  estWidth?: number;              // 高度估算缓存
  estHeight?: number;
}

interface HookRuntime {
  hooksInstalled: boolean;
  activeController: IncrementalController | null;
  ownerByComponent: WeakMap<object, HookBlock>; // 组件树 -> 所属聊天块
  suppressDepth: number;                        // 扩展内部渲染时抑制钩子递归
  modeControllers: WeakMap<object, IncrementalController>;
  nextUid: number;
  markOwnerDirty(node: unknown): void;
  assignOwnerTree(node: unknown, block: HookBlock): void;
}

type TopAnchor =
  | { kind: "prefix"; row: number }                              // header/loadedResources 等前缀行
  | { kind: "chat"; block: HookBlock; lineOffset: number };      // 聊天块内某一行

interface ChildLineEntry {         // 必须符合 pi-tui ChildLines entries 协议
  kind: "lines";
  component: any;                  // 与 WindowChildLines.children 一一对应
  lines: string[];
  height: number;
}

interface WindowEntry extends ChildLineEntry {
  block: HookBlock;                // 聊天块（WindowState.entries 只包含聊天块）
  startRow: number;                // 在窗口 lines 中的起始行
}

interface WindowState {
  width: number;
  height: number;                  // 窗口总行数
  lines: string[];                 // 窗口扁平行（前缀 + 聊天块）
  entries: WindowEntry[];          // 聊天块条目（不含前缀）
  prefixLines: string[];           // 前缀行副本
  includePrefix: boolean;
  startBlock: number;
  endBlock: number;
  childLines: WindowChildLines;    // 赋给 documentContainer.childLines
}

class WindowChildLines {           // documentContainer 的虚拟 ChildLines
  width: number;
  height: number;
  lines: string[];
  children: any[];                 // entries 对应的组件数组
  entries: ChildLineEntry[];       // 前缀条目 + 聊天块条目，均带 kind:"lines"
  joined: string[];
  joinLines(): string[];
  anchorAt(row: number): any;
  rowOf(anchor: any): number | undefined;
}
```

搜索状态：

```ts
interface SearchLogicalMatch { blockRef: HookBlock; lineIndex: number; col: number; key: string; }
interface SearchApi { query: string; version: number; matches: SearchLogicalMatch[]; }
```

`IncrementalController` 关键字段：`disabled`、`windowMode`、`width`、`viewportHeight`、`followingEnd`、`blocks`、`blockByComponent`、`topAnchor`、`window`、`contentVersion`、`searchApi`、`scrollbarMode`、`transientScrollbarVisible`、`scrollbarActive`、`stats`，以及 renderer patch 恢复表 `patchedMethodOriginals` 与 `inDoRender` 标记。

### 20.5 架构与模块职责

全部逻辑在 `extensions/pi-tui-incremental.ts`，按职责分为以下层次：

1. **内部符号与运行时层**
   - `findTuiSymbols()`：从 `Container.prototype` 的 Symbol 中查找 `renderChildLines` / `renderedChildLines`；找不到时扩展只告警不启用。
   - `RT`（`__piTuiIncrementalRuntime`）：跨重载共享；`ownerByComponent` 记录组件所属块；`markOwnerDirty(node)` 找到 owner 后标记 `dirty/searchDirty` 并递增 `contentVersion`；`assignOwnerTree(node, block)` 递归把新加入组件的子树绑定到 owner 块（限制遍历字段，避免遍历消息 payload）。
2. **内容变更钩子层**
   - `installHooks()` 用 `wrapMethod` 包装核心组件的变更入口，把变化通知到所属块：
     - `Container`：`addChild`、`removeChild`、`clear`、`invalidate`；对 `chatContainer`/`documentContainer` 的结构修改调用 `markStructureDirty()`；
     - `Box`：`addChild`、`removeChild`、`clear`、`setBgFn`、`setPaddingX`、`invalidate`；
     - `Text`：`setText`、`setCustomBgFn`、`setPaddingX`、`invalidate`；
     - `Markdown`：`setText`、`invalidate`；
     - `MouseRegion`：`invalidate`；
     - `AssistantMessageComponent`：`updateContent`、`setHideThinkingBlock`、`setHiddenThinkingLabel`、`setOutputPad`、`invalidate`；
     - `ToolExecutionComponent`：`updateArgs`、`updateResult`、`updateDisplay`、`setExpanded`、`setOutputPad`、`setShowImages`、`setImageWidthCells`、`markExecutionStarted`、`setArgsComplete`、`invalidate`。
   - 扩展内部通过 `RT.suppressDepth++/--` 渲染块，避免钩子递归把缓存块重新标脏。
   - `installStreamingFastPaths()` 针对活跃流式节点做低风险加速：
     - `ToolExecutionComponent.updateResult(isPartial=true)` 无论组件是否已登记 owner 都只记录最新 result 并设置 `__piTuiPendingResultUpdate=true`，合并到下一帧 `render()`/`updateDisplay()` 执行，避免同一帧重复重建结果展示（新 tool 组件在首次 `syncStructure` 前尚无 owner，不能因此退回逐条重建；其 render 若在结构同步前被调用同样会应用 pending）。
     - 对非自定义渲染器的 tool 尾部预览，在参数/结果未变化且宽度不变时复用上次预览行；自尾向头收集 `maxVisualLines` 条可见行后，对更早的行只计算视觉行数而不构造换行结果：简单单行 SGR/ASCII 行用轻量宽度计数模拟 `wrapTextWithAnsi` 的 word wrap 规则，非 ASCII 或复杂 ANSI 仍回退 `wrapTextWithAnsi`，保证 skipped hint 与原生预览一致；
     - `Markdown.setText` 在所属块内文本未变且已有缓存时直接跳过重复设置；
     - 流式中的长代码块临时以纯色 `mdCodeBlock` 渲染（跳过每帧 `highlightCode`），并记录 `__piTuiPlainCode`；消息结束后丢弃这些纯色 block 缓存并强制重渲染，最终输出与原生高亮逐行一致。
3. **接入层**
   - `installInteractivePatches()` 包装 `InteractiveMode.prototype.init` 与 `mountInteractiveTui`：在原始初始化前后尝试 `attachToMode`，并在 viewport 创建后 `attachViewport`。
   - `attachToMode(mode)`：按 mode 复用/创建 `IncrementalController`，调用 `installDocumentOverride()`。
   - `installDocumentOverride()`：在 `documentContainer` 实例上覆盖私有 Symbol 方法 `renderChildLines` 与 `renderedChildLines`，**不覆盖 `Container.prototype.render`**（避免破坏 pi-tui 的 `isPlainContainer()` 身份判断）。
   - `attachViewport(mode, renderer)`：仅当 `renderer.mode === "fullscreen"` 且存在 `transcriptScrollView` 时启用窗口模式；在 `ScrollView` 实例上覆盖 `scrollBy/scrollTo/scrollToStart/scrollToEnd/updateLayout` 与滚动条相关方法；调用 `patchRenderer(renderer)`。
4. **窗口渲染控制器（`IncrementalController`）**
   - 结构同步 `syncStructure()`：比较 `chatContainer.children` 与 `blocks`，创建/回收 `HookBlock`，用 `blockByComponent` 复用已有块。
   - 块渲染 `ensureBlockLines(block, width)`：宽度变化或 `dirty` 时调用 `block.component.render(width)` 并缓存；渲染期间抑制钩子递归。
   - 窗口构建 `buildTailWindow` / `buildWindowForAnchor` / `finalizeWindow`：按 `topAnchor` 向上下扩展到目标高度；`finalizeWindow` 生成 `WindowChildLines` 并赋给 `documentContainer.childLines`。锚点窗口必须满足两条上下文预算：锚点上方至少 `H` 行（`above >= H`）、锚点下方至少 `H` 行（`window.height - anchorRow >= H`，文档行数不足时以文档末尾为界）；只满足“总高度 >= 3H”是不够的（见 20.7 第 12 条）。
   - 文档渲染 `renderDocument(width)`：每帧入口；检查宽度变化、同步结构、根据 `followingEnd` 或 `topAnchor` 构建窗口，设置 `scrollView.contentHeight = window.height`、当前本地 `currentScrollTop`，更新统计并返回 `window.childLines`；异常时 `restoreNative()` 并回退原生渲染。
   - 逻辑滚动坐标：`logicalTotalHeight`、`getPrefixHeight`、`anchorForLogicalRow`、`logicalTopOfAnchor`、`scrollByLines`、`scrollToLogical`、`scrollToStartLogical`、`scrollToEndLogical`；对外的 `scrollTop` 是逻辑文档行号，窗口内部 `currentScrollTop` 是窗口本地行号。
   - 布局更新 `handleUpdateLayout`：不再走原版 `ScrollView.updateLayout`，根据窗口高度/视口高度和当前本地偏移维护；视口高度变化或滚动接近窗口上下边缘时请求内容重建。
   - 搜索：`extractComponentSearchText` 把组件文本提取为纯文本；`ensureSearchMatches` 只在全部逻辑块中搜索并缓存匹配；`refreshSearch` 计算选中项并在切换时调用 `revealAnchor` 跳转；高亮只针对当前绿色窗口生成。
   - 滚动条：覆盖 ScrollView/渲染器的滚动条交互方法，自行维护 `auto/always/hidden`、hover/拖拽状态，并在 `doRender` 内通过 `applyLineResets` 后绘制滚动条（`paintScrollbarOnLines`）。
5. **扩展入口与命令**
   - 默认导出 `piTuiIncrementalExtension(pi)`：调用 `ensureInstalled()` 并注册 `tui-incremental` 命令。
   - `/tui-incremental`：输出窗口模式、blocks/cached、窗口块数/行数、frames/rendered/rebuilds、viewport/scrollTop/lastFrame，以及整帧 doRender 耗时（最近/最大/慢帧数）、frameParts 拆解、滚动输出优化帧数/节省字节等状态。
   - `/tui-incremental reset`：清空窗口/宽度/搜索等缓存并重绘。

### 20.6 核心流程

#### 20.6.1 扩展加载与接入

```text
pi 加载 package.json -> pi.extensions 指向 ./extensions（加载 extensions/pi-tui-incremental.ts）
  -> 默认导出函数执行 ensureInstalled()
    -> 查找 pi-tui 私有 Symbols（失败则告警退出）
    -> installHooks() 包装组件变更方法
    -> installInteractivePatches() 包装 InteractiveMode.init / mountInteractiveTui
  -> 注册 /tui-incremental 命令
```

#### 20.6.2 首次进入 fullscreen TUI

```text
InteractiveMode.init / mountInteractiveTui
  -> attachToMode(mode) 创建 controller 并在 documentContainer 上覆盖私有渲染 Symbol
  -> 创建 transcript ScrollView 后 attachViewport(mode, renderer)
    -> 校验 renderer.mode === "fullscreen"
    -> 保存 scrollView/renderer，windowMode = true，followingEnd = true
    -> 覆盖 ScrollView 滚动方法与滚动条钩子，patchRenderer()
    -> requestContentRender()
  -> 首次 layout:
    -> ScrollView layout node 调 documentContainer.renderChildLines(width)
    -> controller.renderDocument(width)
      -> syncStructure() 为 chatContainer 每个直接子组件建立 HookBlock
      -> followingEnd=true -> buildTailWindow(width) 只渲染尾部窗口
      -> 返回 WindowChildLines（赋给 documentContainer.childLines）
    -> layout 在 documentContainer 窗口盒上用虚拟高度排版并绘制可见行
```

#### 20.6.3 流式消息/工具更新

```text
AssistantMessageComponent.updateContent / ToolExecutionComponent.updateArgs/updateResult...
  -> 钩子 markOwnerDirty(组件)
    -> 找到所属 HookBlock，标 dirty=true/searchDirty=true，contentVersion++
  -> 后续渲染帧 renderDocument:
    -> syncStructure()（结构未变则 O(n) 比对后返回）
    -> 重新构建尾部/锚点窗口
    -> ensureBlockLines() 仅对 dirty 的块重新 render(width)，其余块复用 lines
    -> 窗口 childLines 变化 -> layout 重绘可见区域
```

活跃流式块的额外约束：

- 流式 partial 更新只渲染当前活跃块；结论/思考/代码块按其 Markdown 文本逐帧重排，帧耗时随该条消息长度增长，但不随历史消息总数增长（历史块全部缓存）。
- 流式期间若代码块超过阈值则跳过语法高亮，使用纯色代码样式；`message_end`（`isStreaming=false`）必须清除 `Markdown.blocks` 缓存后重新渲染一次，确保最终画面与原生 `highlightCode` 结果逐行相等；不能用 `cachedLines` 或 `blocks` 复用流式阶段的纯色行。
- partial tool result 更新合并到下一帧，尾部预览缓存命中时不得跳过 `updateDisplay` 对内容/展开状态变更的失效。
- 无 renderer 工具（pi 通用 fallback）在 `expanded=false` 时使用折叠预览：调用参数按字段摘要（长字符串标出字符数并截断），结果显示前 4 行（每行最多 120 字符）并附 `... (N more lines)`；点击展开（`expanded=true`）仍由 pi 原逻辑输出完整参数与结果。`formatToolExecution` 的包装通过临时替换 `args`/`result` 调用原方法，保留原主题配色后再恢复字段，不修改 pi 源码。
- `patchRenderer` 包装 `renderer.doRender` 时记录整帧耗时（包含布局、绘制和终端写入）到 `stats.lastDoRenderMs` / `stats.maxDoRenderMs` / `stats.slowDoRenderFrames`（单帧 >= 8ms 计为慢帧），并包装 `renderer.terminal.write` 记录 `stats.lastWriteMs` / `stats.maxWriteMs`，派生 `lastOtherMs = doRender - docRender - writeMs` 与 `maxOtherMs`（布局、绘制、diff、其他 hook 与 GC 的总和）；最近的慢帧（最多 8 条：{ms, doc, write, other, bytes}）保存在 controller 内存供 `/tui-incremental` 显示，用于区分卡顿发生在扩展字节码、布局绘制还是终端写入。
- 终端输出滚动优化：在 `doRender` 期间先捕获 `terminal.write` 的整帧输出（不立即发送），`doRender` 结束且 `renderer.previousScreen` / `currentLayout` 更新后，在扩展内检查新旧屏幕是否属于“滚动视口内整体上移 k 行”：对每个候选 k，滚动后行 r 的期望内容是 `oldScreen[r + k]`；视口内与期望不一致的稀疏行和底部 k 个新增行都需重写，选择重写行数最少的候选方案（不再把首个不匹配行之后的整段尾带全部重写；这样视口顶部少量行变化或滚动条导致少量行不一致时，中间仍能通过滚动复用）。满足时不再发送原版整帧 diff（视口滚动会让几十行全部变化，每帧重写十几 KB），改为只向终端发送滚动视口区域（`CSI top;bottom r` + `CSI k S` + 恢复滚动区域）、上述稀疏重写行以及视口外发生变化的少量行，随后按原帧尾部恢复光标/同步输出结束序列；帧内只要出现图片行、无法解析原帧尾部或无法为任意候选 k 保留至少一行精确平移匹配就原样发送捕获到的原始输出。优化确实减少字节时才使用，并累计 `stats.optimizedWriteFrames` / `stats.optimizedSavedBytes` 供 `/tui-incremental` 查看。优化未命中时按拒绝原因分类计数（`controller.optRejects` / `optRejectsBig`，后者只统计原始输出 >=4KB 的大帧；原因包括 `multiWrite`、`notString`、`clearOrImageSeq`、`envelope`、`noOld`、`size`、`noNewScreen`、`noBox`、`region`、`imageRow`、`noDiff`、`noShift`、`suffix`、`notSmaller`），`/tui-incremental` 在存在拒绝记录时额外显示 `outputOptRejects` 行，用于定位真实慢帧为何回退整帧写入。

#### 20.6.4 滚动（滚轮/键盘/滚动条拖拽/跳转）

```text
ScrollView.scrollBy / scrollTo / scrollToStart / scrollToEnd
  -> controller 对应逻辑方法
    -> 在逻辑文档坐标（prefix + 全部聊天块）中计算目标和 TopAnchor
    -> 目标接近尾部且非禁用 follow 时 followingEnd=true，构建尾部窗口
    -> 否则以目标块的 lineOffset 构建锚点窗口，设置本地 currentScrollTop 使锚点处于视口顶部
    -> 更新 scrollView.contentHeight/currentViewportHeight，标记滚动条活动并请求内容渲染
```

**“到底”的判定必须以文档末尾为准，而不是窗口底部**（见 20.7 第 11 条）：

- 窗口内 `currentScrollTop` 的上限是 `maxLocal = window.height - viewportHeight`，它只代表“本窗口滚完了”，不代表文档到底；
- `scrollByLines` 在 `targetLocal >= maxLocal` 时：
  - 若已处于 `followingEnd`（窗口即尾部窗口、视口贴住窗口底）且方向向下 ⇒ 直接吞掉 delta（`return d`），既不动视口也不重建窗口；
  - 否则**必须继续走文档锚点（walk）**，用 `walkAnchorByLines` + `buildWindowForAnchor` 把窗口推到有下文的位置，禁止 clamp 后停在非尾部窗口底部；
  - walk 落点若已越过“文档末尾可停的最顶一行”（`local > maxLocal2` 且 `window.endBlock >= blocks.length`），直接 `scrollToEndLogical()` 把视口钉在末尾并置 `followingEnd`，不能让 clamp 把锚点拉回原位（否则下一次滚动重复同一小步，视口永远推不动）；
  - 窗口内分支先于 walk：`targetLocal <= maxLocal` 且（窗口覆盖末尾 或 未撞到窗口底）时只改本地偏移，`targetLocal === maxLocal` 且窗口覆盖末尾才置 `followingEnd`；
- 锚点窗口的上下文预算：锚点块可能是数百行的大块（长回答、大工具输出），`buildWindowForAnchor` 必须保证锚点下方至少 `H` 行在窗口内，否则窗口底部止于锚点块末尾，`renderDocument` 的 clamp 会把视口顶端拉高到 `window.height - H`，形成“推不动”的循环；
- 自愈兜底：任何一次窗口重建后（`renderDocument` / `handleUpdateLayout` 末尾）都调用 `syncFollowingFromWindow()`：当 `followEnd === true`、未被 `followSuppressedAtEnd` 抑制、`window.endBlock >= blocks.length` 且 `currentScrollTop === maxLocal` 时，把 `followingEnd`/`scrollView.followingEnd` 重新置真。这与原版 `ScrollView.updateLayout` 的“只置真、不置假”语义一致；
- 后果：提示条（`↓ Jump to latest message`）只在“确实还有下文却不在跟随末尾”时出现。

滚动条拖拽由 `handleScrollbarMouseEvent` 接管：命中轨道/滑块后按逻辑总高度计算目标 scrollTop 并调用 `scrollToLogical`。

#### 20.6.5 搜索、复制、鼠标

```text
搜索输入/上下跳转:
  renderer.updateSearchQuery / navigateSearch / refreshSearch
    -> controller.refreshSearch:
      -> 归一化 query，ensureSearchMatches 扫描全部逻辑块（按 contentVersion 缓存）
      -> 选择 current/next/previous 匹配
      -> revealAnchor 将匹配滚动到视口上方约 H/3 处
      -> 只为当前绿色窗口生成高亮 segments 并交给原生渲染器

复制选区/鼠标命中:
  TuiAltScreen 使用 layout 的行坐标与 box.scrollContentLines:
    -> layout 的 scrollContentLines 来自 documentContainer 的 WindowChildLines
    -> 复制/选择/鼠标坐标映射到当前窗口行，再通过 TopAnchor 逻辑坐标换算
    -> WindowChildLines 必须提供与原生 ChildLines 一致的 entries/children 协议
```

#### 20.6.6 恢复/异常路径

- 宽度变化：`renderDocument` 检测 `width !== this.width`，递增 `contentVersion`，清空搜索缓存；`ensureBlockLines` 因 `block.width !== width` 重新渲染所需块。
- 结构变化（新消息、切换会话、清空 transcript）：`Container` 钩子或 `syncStructure()` 检测 `chatContainer.children` 变化，回收旧块并建立新块。
- 运行异常：`renderDocument` 捕获异常后调用 `restoreNative()`，删除实例级覆盖并恢复 renderer 原方法，回退到原生 `Container.renderChildLines`。
- TUI 非 fullscreen：`attachViewport` 把 `windowMode=false`，不接管渲染。

### 20.7 关键设计决策与原因（含踩坑记录）

1. **不修改 pi 安装文件，做成运行时扩展 monkey-patch**
   - 原因：pi 更新会覆盖 `dist/bundle/cli.js` 等文件，直接改源不可持续，且本地修改升级即失效。
   - 通过扩展共享 `@earendil-works/pi-tui` 模块实例并 patch 原型/实例；仓库根 `package.json` 将宿主包放入 `peerDependencies`，不打包副本，避免类身份不一致。
2. **用绿色窗口虚拟化，而不是只做“脏块缓存”**
   - 原因：`layout` 每帧仍需要完整的扁平行数组；即使只重渲染脏块，每帧复制/扫描全部历史行仍是 O(总行数)，会话增长后仍会越来越卡。
   - 窗口高度取 `3 × H`（至少 H+1）：既覆盖视口和上下预取缓冲，又避免保存全部文档行。
3. **只覆盖 `documentContainer` 的私有 Symbol，不改 `Container.prototype.render`**
   - 原因：pi-tui `isPlainContainer()` 会比较组件 `render` 是否为原始 `Container.prototype.render`；修改原型会让所有容器被判为非普通容器，破坏布局/渲染路径。
   - 改为在实例上覆盖 `renderChildLines`/`renderedChildLines`，保留 `Container.prototype.render` 身份。
4. **ScrollView 也做虚拟滚动接管，而非只缩小 documentContainer 内容**
   - 原因：原版 `ScrollView` 的 `contentHeight`、`scrollTop`、`contentLines` 都基于完整文档；若只缩 document 行数，滚动范围、搜索跳转、复制映射会错位。
   - 对外暴露逻辑文档滚动坐标，内部把 `scrollView.contentHeight` 设为窗口高度并维护本地偏移；所有滚动 API 都换算到逻辑坐标。
5. **WindowChildLines 必须严格复刻原生 ChildLines 协议**
   - 踩坑：初版 `entries` 只有 `{ block, lines, startRow, height }`，缺少 `kind:"lines"`，且没有把 header 等前缀组件放入 entries/children 对齐。`/resume` 后鼠标事件进入 `dispatchMouseToChildLines -> entryHeight` 时读取不存在的 `entry.childLines.height`，抛 `Cannot read properties of undefined (reading 'height')`。
   - 决策：entries 统一为 `{ kind:"lines", component, lines, height }`，`children` 与 entries 一一对应，前缀组件也作为条目纳入 `WindowChildLines`；由回归测试覆盖真实的 `handleResumeSession` 切换与 2400 次鼠标事件。
6. **扩展内部渲染必须抑制钩子递归**
   - 原因：`ensureBlockLines` 调 `component.render()` 时会触发组件内部 `Container.addChild/clear/invalidate` 等钩子；若不抑制，会把正在渲染的块重新标脏甚至无限循环。
   - 通过 `RT.suppressDepth` 在块渲染和前缀渲染期间临时屏蔽 `markOwnerDirty` 的副作用。
7. **搜索全部逻辑块，但只给当前窗口加高亮**
   - 原因：用户期望搜索能命中整个会话；但若给全部历史块生成高亮数据，会重新带来 O(总行数) 开销。
   - 决策：逻辑匹配用每块缓存的纯文本行计算，命中数量/选中项在逻辑层维护；`refreshSearch` 只把当前窗口内的匹配交给渲染器，并在跳转时通过 anchor 定位。
8. **滚动条由扩展自己模拟逻辑几何并绘制**
   - 原因：原版滚动条基于 `scrollContentLines` 和完整 `contentHeight`，窗口模式下文档高度只是窗口高度，原版滑块比例/拖拽目标都会错误。
   - 决策：覆盖 renderer 的滚动条命中、hover、拖拽、绘制方法；在 `doRender` 标记内通过 `applyLineResets` 之后用 `compositeTuiLine` 画到最终帧上，保证不被后续重置覆盖；`setScrollbarMode` 同值直接返回，避免原版初始化重复设置导致的可见性/计时异常。
9. **仅接管 fullscreen TUI**
   - 原因：绿色窗口依赖 `TuiAltScreen` 的 layout/scroll/mouse/search/selection 结构；regular 模式下不承诺行为，直接回退原生渲染。
10. **运行时能力检测与异常回退**
    - 找不到私有 Symbol、非 fullscreen、render 异常等情况均不强行启用；异常计数记录在 stats.fallbackErrors 并恢复原生渲染。原因：扩展依赖 pi 内部实现，升级可能变化，必须宁可不生效也不能拖垮 TUI。
11. **`followingEnd` 只在窗口覆盖文档末尾时才算“到底”**
    - 踩坑：早期 `scrollByLines` 用 `window.endBlock >= blocks.length` 判断 `atDocEnd`，但滚到**非尾部窗口**底部时 `atDocEnd === false`，走 else 分支把 `followingEnd` 置假；此后没有任何路径重新评估（`renderDocument` 只按旧值建窗口，`handleUpdateLayout` else 分支还无条件置假），导致 `scrollView.followingEnd` 永久为 false，原版 composite 的 `↓ Jump to latest message` 条每帧都画在滚动区最后一行、挡住内容。
    - 原因：窗口底部 `maxLocal = window.height - viewportHeight` 是“窗口内位移上限”，与“文档是否到底”无关；把二者混用会让状态卡死。
    - 决策：触底且窗口未覆盖文档末尾时继续 walk 文档锚点；窗口重建后用 `syncFollowingFromWindow()` 按“已贴底 + 窗口覆盖末尾”自愈置真，不对半路滚动做任何强制跳转。
12. **锚点窗口必须保证锚点上下各有 H 行上下文（否则滚轮会卡死）**
    - 踩坑：`buildWindowForAnchor` 原本只按“窗口总高度 >= 3H”收集前序/后续块。当锚点块自身高度就 >= 3H（长回答、大工具输出、首条超长消息等）时，`after` 一个块都不收，窗口 = 锚点块本身、底部止于该块末尾；`renderDocument`/`handleUpdateLayout` 再把 `currentScrollTop` clamp 到 `window.height - H`（锚点行被拉高最多数百行），下一次滚动又从被 clamp 的位置取 `anchorAtLocal` → 走 3 行又被 clamp 回同一位置，**视口一格都推不动**，表现为“有时滚轮滚不到会话最下面”（是否能复现取决于滚动过程中锚点是否落进这类大块：从尾部窗口上移、再向下滚时命中概率很高）。
    - 原因：视口顶端锚点的语义要求“锚点 = 视口首行”，因此窗口必须在锚点上方留 H 行（已有 `above >= H`）、下方也留 H 行；缺了下方的预算，`window.height - maxLocal = H` 这条等式会把锚点顶出可停范围，clamp 就成了必然且无法自愈（`syncFollowingFromWindow` 只修 `followingEnd`，不修位置）。
    - 决策：`buildWindowForAnchor` 的 `after` 循环条件改为 `while ((total < targetTotal || total - anchorRow < H) && j < blocks.length)`，即“总高度够 3H”**且**“锚点下方至少 H 行”；同时补两条对称约束：已 `followingEnd` 时向下滚直接吞 delta 不做 walk；walk 落点越过末尾可停位置时 `scrollToEndLogical()` 饱和到底，而不是 clamp 后留在半路。
    - 验证：用 fake controller（伪造 renderer/scrollView/documentContainer，`renderDocument` + `handleUpdateLayout` + 滚轮序列）对随机块高度做模糊测试：修复前 400 组随机高度中 124 组滚轮无法到底（如 `[300,2,1]`、`[120,1,8]`、`[5,1000,1]` 停在 `top=260/80/960` 且 `follow=false` 不再变化），修复后 0 组失败。

### 20.8 外部依赖与 API 清单

| 依赖/API | 用途 | 文档地址 |
| --- | --- | --- |
| `@earendil-works/pi-tui`（宿主共享） | 提供 `Container`、`Box`、`Text`、`Markdown`、`MouseRegion`、`ScrollView`、`visibleWidth`、`stripTerminalSequences`、`compositeTuiLine` 等 | `<pi-coding-agent>/docs/extensions.md` |
| `@earendil-works/pi-coding-agent`（宿主共享） | 提供 `InteractiveMode`、`AssistantMessageComponent`、`ToolExecutionComponent`、`UserMessageComponent` | 同上 |
| pi 私有 Symbols | `Container[renderChildLines]` / `Container[renderedChildLines]`，按 `Symbol.description` 查找 | pi-tui 内部实现，无公开文档 |
| pi `ExtensionAPI` | `pi.registerCommand(name, { description, handler })` | `<pi-coding-agent>/docs/extensions.md` |
| pi-tui layout/scrollbar | `ScrollView` 实例方法、`TuiAltScreen` renderer 方法（`refreshSearch`、`scrollToPrompt`、`applyLineResets` 等） | pi-tui 内部实现，版本依赖 |
| Node.js | `performance.now()`、`setTimeout`/`clearTimeout`、ESM 与原生 TypeScript 类型擦除加载 | https://nodejs.org/ |

### 20.9 开发与调试

#### 环境准备

- 安装可用的 `pi` CLI（当前验证版本 `1.12.0`）。
- 本包无构建步骤，pi 加载器直接执行 `extensions/pi-tui-incremental.ts`；修改后无需 `npm install`/打包。
- 项目没有本地测试依赖；根目录没有 node_modules 要求。

#### 加载方式

- 单次尝试：`pi -e E:/projects/workspace/pi-agent-kit`；仅加载本扩展时也可 `pi -e E:/projects/workspace/pi-agent-kit/extensions/pi-tui-incremental.ts`。
- 持久安装（git 源）：`pi install git:git@github.com:lubin-8828/pi-agent-kit`（随 pi-agent-kit 包加载；pi 克隆到受管目录，开发仓库改动需 push 后 `pi update --extensions`）。

#### 调试命令

- 语法检查：`node --check extensions/pi-tui-incremental.ts`
- 运行中查看状态：`/tui-incremental`
- 清空缓存并重绘：`/tui-incremental reset`
- 代码内调试：`globalThis.__piTuiIncremental.snapshot()` 返回块数、缓存块数、窗口高度/块数、视口、scrollTop、stats 等。

#### 性能/回归验证方法（重要）

- **禁止直接对活跃的真实会话做实验**；先复制会话 JSONL 到临时目录再测试。
- 可在临时目录复用/编写 fake TTY 测试脚本：通过替换 `ProcessTerminal.prototype`（columns/rows、start/write 等）并包装 `InteractiveMode.prototype.init`，用 unbundled CLI `dist/cli.js` + `--no-extensions`（可选 `-e 本扩展`，或加载完整扩展）运行；对副本会话分别验证：
  - 窗口行数与逻辑内容对比；
  - 滚动、滚动条 hover/拖拽、搜索、复制选区；
  - 流式更新帧耗时；
  - 宽度变化与 `/resume`（`handleResumeSession`）后鼠标事件不得抛错。
- 已有验证用例覆盖：`verify-window`（窗口/滚动/搜索/复制/宽度）、`verify-scrollbar`（auto/always/hidden、hover/拖拽）、`verify-mouse` / `verify-resume`（真实 `/resume` 切换后鼠标事件扫描）、`verify-output-opt`（滚动输出优化与模拟终端逐行比对）、`replay-rshell-stream`（真实长会话逐帧流式回放、终端屏幕比对与帧写入统计）；临时脚本位于 `C:/Users/Administrator/AppData/Local/Temp/pi-tui-bench-917/`，如临时目录被清理需按上述方法重建。

#### 常见注意事项

- 修改 `extensions/pi-tui-incremental.ts` 后需重启 pi 或 `/reload` 才能生效；符合当前生命周期时 `/reload` 会先恢复上一代扩展 hook/controller，再安装新版本代码，不会继续使用旧 controller。
- 不要在仓库根 `package.json` 中添加宿主包到 `dependencies`，否则会加载物理副本导致模块身份分裂。
- 修改 `HookBlock`/Window 结构时，同步检查 `WindowChildLines.entries` 的 `kind` 字段、`children` 对齐和 `startRow`，避免破坏鼠标/选区协议。

### 20.10 验收清单

| # | 场景 | 预期 |
| --- | --- | --- |
| 1 | 启动 fullscreen TUI 并加载本扩展 | 不报错；`/tui-incremental` 显示 green-window active |
| 2 | 打开长会话（如万级组件） | 绿色窗口高度约为 3×视口高，不随会话总行数线性增长 |
| 3 | 流式输出 assistant/thinking/tool 更新 | 帧耗时稳定在毫秒级，画面内容与原生一致；视口滚动帧触发滚动输出优化并显著减少写入字节 |
| 4 | 滚轮/键盘/PgUp/PgDn/Home/End | 滚动平滑，无内容错位；滚动到尾部后 follow 模式恢复 |
| 5 | 滚动条 auto/always/hidden | 自动隐藏/常驻/隐藏符合设置；拖拽、hover 状态正常 |
| 6 | 搜索关键词、下一个/上一个 | 能命中窗口外历史内容并跳转，当前窗口高亮正确 |
| 7 | 复制选区、鼠标点击/移动 | 选中的文本与逻辑文档一致，点击命中正确 |
| 8 | 窗口宽度变化 | 重新渲染后内容/布局正确，无残留旧宽度缓存 |
| 9 | `/resume` 切换会话 | 正常重建 transcript；随后移动/点击鼠标无异常 |
| 10 | 非 fullscreen TUI 模式 | 不启用窗口模式，回退原生渲染且功能正常 |
| 11 | 渲染抛异常 | stats.fallbackErrors 增加，恢复原生渲染，不崩溃 |
| 12 | 加载其他扩展（statusline、billion-context 等） | 不冲突，交互/渲染验证通过 |
| 13 | 无 renderer 工具（如 compress）的折叠/展开 | 默认显示参数摘要与 4 行结果预览，点击展开后与原生完整显示一致 |

### 20.11 已知限制

- 仅支持 fullscreen TUI（`renderer.mode === "fullscreen"`）；regular 模式不接管。
- 依赖 pi-tui 私有 Symbol 与内部组件/渲染器方法（当前验证版本 1.12.0）；pi 升级结构变化时可能自动降级为原生渲染或需要适配。
- 首次加载/打开超长会话、窗口宽度变化、以及跳转到未缓存窗口时需要重新渲染相关块或整个窗口，可能产生一次性较高耗时；不承诺首帧零成本。
- 搜索首次构建需要在全部逻辑块上扫描文本，复杂度 O(会话总文本量)（缓存失效后才会重建）。
- 当前只处理 `documentContainer`/`chatContainer` 的 transcript 渲染；其他 TUI 区域（editor、statusline、footer、widgets）保持原版渲染。
- 扩展不做错误自动恢复之外的持久化/配置管理；窗口模式状态由 `/tui-incremental reset` 或重启重置。
- 终端滚动输出优化仅在视口整体平移且非图片帧生效；终端尺寸变化、包含图片序列、可稀疏重写的行数与整屏相比没有字节优势、或帧尾格式不符合预期时会回退为原生整帧输出（正确性优先）。

### 20.12 文档-代码一致性约束（本章）

本章描述的设计与代码必须保持双向一致：

- 任何功能修改：**先改本章**（保证逻辑自洽），**再改代码**；
- 代码完成后：核对与本章一致，不一致时**以本章为准修改代码**；
- 若实践中发现本章的设计有误，应先在本章中修正设计并说明原因，再同步代码；
- 项目庞大后按 `CLAUDE.md` 规则 4 树状拆分本文档，拆分后本章可作为子文档下沉（双向导航），根文档保留概述与导航索引。

---

（完）
