# pi-agent-kit

lubin 的个人工作用 [pi](https://github.com/earendil-works/pi) coding agent 资源合集：**3 个 skill + 4 个 extension**，打成一个 pi package，集中管理、一次安装。

非工作用、或非本人创建的 skill 不放进本仓库，仍放在 `~/.pi/agent/skills/` 独立管理。

## 安装

推荐用**本地路径**安装：

```bash
git clone https://github.com/lubin-8828/pi-agent-kit E:/projects/workspace/pi-agent-kit
pi install E:/projects/workspace/pi-agent-kit
```

安装后 `/reload` 或重启 pi 生效。以后更新：`git pull` 后 `/reload`。

> 也可以 `pi install https://github.com/lubin-8828/pi-agent-kit` 直接装 git 源。但 pi 更新 git 包时会执行 `git clean -fdx`，会删掉安装目录里所有未跟踪文件。用本地路径方式可以避免这个问题。

## 内容

| 资源 | 说明 | 额外依赖 |
|---|---|---|
| `skills/pi-init-project` | 初始化/补齐项目 `DESIGN.md` 与 `CLAUDE.md` | 无 |
| `skills/session-cleanup` | 批量清理 pi 历史会话 | 依赖 `session-liveness-guard` 扩展 |
| `skills/session-migrate` | 迁移 pi 会话到另一工作目录 | 无 |
| `extensions/flash-notify.ts` | 回答完毕 / 提问时调用 `flash_notify.exe` 闪屏提醒 | 本机安装的 flash_notify（源码与构建工程在 `dependences/notifyOne/`） |
| `extensions/session-liveness-guard.ts` | 登记活跃会话，供 session-cleanup 判断 | 无 |
| `extensions/tab-color-status.ts` | Windows Terminal 选项卡背景色反映 Agent 状态 | Windows Terminal |
| `extensions/pi-tui-incremental.ts` | fullscreen TUI 长会话虚拟化 transcript 渲染（实验性）；设计见 `DESIGN.md` §20 | 无（使用宿主共享的 `@earendil-works/pi-tui` / `pi-coding-agent`） |

## 目录结构

```
pi-agent-kit/
├── package.json          # pi package 清单（pi.extensions + pi.skills）
├── README.md
├── DESIGN.md             # 项目权威设计文档（按 skill 与 extension 分章）
├── CLAUDE.md             # 面向 Agent 的项目说明与强制规则
├── dependences/
│   └── notifyOne/        # flash_notify.exe 的源码与构建工程（flash-notify 扩展的依赖）
├── extensions/
│   ├── flash-notify.ts
│   ├── pi-tui-incremental.ts
│   ├── session-liveness-guard.ts
│   └── tab-color-status.ts
└── skills/
    ├── pi-init-project/
    ├── session-cleanup/
    └── session-migrate/
```

## 不进 git 的内容

- `node_modules/`
- `__pycache__/`、`*.pyc`、`.DS_Store`
