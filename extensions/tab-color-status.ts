// tab-color-status.ts — pi 全局扩展：用 Windows Terminal 选项卡背景色反映 Agent 状态
//
// 行为：
//   - Agent 运行中（模型回答 / 调工具 / 重试 / 压缩续跑）→ 选项卡背景 #02e066（绿色）
//   - Agent 完全空闲（回答完毕、等待提问、会话刚打开）  → 选项卡背景 #ffb300（琥珀）
//   - pi 退出 / 切换会话                              → 恢复选项卡默认颜色
//
// 原理：
//   Windows Terminal 把选项卡前景/背景映射为调色板虚拟索引 263/264。
//   应用可用 OSC 4;264;rgb:RR/GG/BB 实时改写当前 tab 的背景色，
//   不依赖窗口标题，也不会改变文字颜色。非 Windows Terminal 会忽略该序列。
//
// 安装：随 pi-agent-kit 包加载（extensions/tab-color-status.ts），安装包后 /reload 或重启 pi 生效。

import type { ExtensionAPI } from "@earendil-works/pi-coding-agent";
import { writeSync } from "node:fs";

// ==================== 配置（按需修改） ====================
const COLOR_RUNNING = "rgb:02/e0/66"; // #02e066 绿色：Agent 运行中
const COLOR_IDLE = "rgb:ff/b3/00"; // #ffb300 琥珀：回答完毕 / 刚打开
const TAB_BG_INDEX = 264; // Windows Terminal 选项卡背景色调色板索引
// ==========================================================

let currentColor: string | null = null;

/** 直接写终端控制序列；仅在 Windows TUI 下启用，其他终端会忽略 OSC 4 */
function writeTerminalSequence(sequence: string): void {
  if (process.platform !== "win32") return;
  if (!process.stdout.isTTY) return;
  try {
    // 同步写，确保切色立即生效、退出时也不会丢在 stdout 缓冲里
    writeSync(process.stdout.fd, sequence);
  } catch {
    process.stdout.write(sequence);
  }
}

function setTabBackground(rgb: string): void {
  if (currentColor === rgb) return;
  currentColor = rgb;
  writeTerminalSequence(`\x1b]4;${TAB_BG_INDEX};${rgb}\x1b\\`);
}

function resetTabBackground(): void {
  currentColor = null;
  writeTerminalSequence(`\x1b]104;${TAB_BG_INDEX}\x1b\\`);
}

export default function (pi: ExtensionAPI) {
  // 会话刚打开 / 新会话 / resume / reload：空闲色
  pi.on("session_start", async (_event, ctx) => {
    if (ctx.mode !== "tui") return;
    setTabBackground(COLOR_IDLE);
  });

  // 底层 agent loop 开始：运行色
  pi.on("agent_start", async (_event, ctx) => {
    if (ctx.mode !== "tui") return;
    setTabBackground(COLOR_RUNNING);
  });

  // agent 完全 settle：无重试、无压缩、无排队续跑，才回到空闲色
  pi.on("agent_settled", async (_event, ctx) => {
    if (ctx.mode !== "tui") return;
    setTabBackground(COLOR_IDLE);
  });

  // pi 退出 / 会话切换：恢复选项卡默认颜色，避免污染后续 shell
  pi.on("session_shutdown", async (_event, ctx) => {
    if (ctx.mode !== "tui") return;
    resetTabBackground();
  });
}
