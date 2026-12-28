// flash-notify.ts — pi 全局扩展：回答完毕 / 等待提问时用 flash_notify 闪屏提醒
//
// 行为：
//   - pi 回答完毕（agent 完全空闲，等待用户输入）→ flash_notify #00d700（绿色）
//   - pi 在回答末尾向用户提问（以问号结尾或含确认句式）→ flash_notify #edc600（黄色）
//
// 安装：
//   全局生效：复制到 C:\Users\Administrator\.pi\agent\extensions\flash-notify.ts
//   然后 /reload 或重启 pi
//
// 依赖：flash_notify.exe（setup.exe 已安装，PATH 或注册表 InstallLocation 均可解析）
//
// 命令：
//   /flash-notify on|off|status   开关闪屏提醒（状态持久化）

import type { ExtensionAPI } from "@earendil-works/pi-coding-agent";
import { spawn, spawnSync } from "node:child_process";
import { join } from "node:path";

// ==================== 配置（按需修改） ====================
const COLOR_DONE = "#00d700"; // 回答完毕（绿）
const COLOR_QUESTION = "#edc600"; // 询问用户（黄）
const FLASH_NOTIFY_PATH: string | null = null; // 指定绝对路径则跳过自动解析
const ONLY_TUI = false; // true = 仅交互模式闪烁；false = print/rpc 等后台模式也闪
const DEBOUNCE_MS = 800; // 两次闪烁最小间隔
// ==========================================================

const REG_UNINSTALL_KEY =
  "HKCU\\Software\\Microsoft\\Windows\\CurrentVersion\\Uninstall\\flash_notify";

let flashPath: string | null = null;
let lastAssistantText = "";
let lastFlashAt = 0;
let enabled = true;

/** 三级解析 flash_notify.exe 路径：PATH → 注册表 InstallLocation → null */
function resolveFlashPath(): string | null {
  if (FLASH_NOTIFY_PATH) return FLASH_NOTIFY_PATH;

  // 1. PATH 查找（where.exe 为系统程序，无需 shell）
  try {
    const r = spawnSync("where", ["flash_notify"], {
      encoding: "utf8",
      windowsHide: true,
    });
    if (r.status === 0 && r.stdout) {
      const first = r.stdout
        .split(/\r?\n/)
        .map((s) => s.trim())
        .find((s) => s.toLowerCase().endsWith(".exe"));
      if (first) return first;
    }
  } catch {
    /* ignore */
  }

  // 2. 注册表卸载项 InstallLocation（setup.exe 安装时写入）
  try {
    const r = spawnSync(
      "reg",
      ["query", REG_UNINSTALL_KEY, "/v", "InstallLocation"],
      { encoding: "utf8", windowsHide: true },
    );
    if (r.status === 0 && r.stdout) {
      const m = r.stdout.match(/InstallLocation\s+REG_SZ\s+(.+)/i);
      if (m) {
        const dir = m[1].trim();
        if (dir) return join(dir, "flash_notify.exe");
      }
    }
  } catch {
    /* ignore */
  }

  return null;
}

/** 异步触发闪屏，绝不阻塞 pi（detached + 隐藏控制台 + unref） */
function flash(color: string): void {
  if (!flashPath) return;
  const now = Date.now();
  if (now - lastFlashAt < DEBOUNCE_MS) return;
  lastFlashAt = now;

  try {
    const child = spawn(flashPath, [color], {
      detached: true,
      stdio: "ignore",
      windowsHide: true, // 防止新控制台窗口闪现
    });
    child.on("error", () => {});
    child.unref();
  } catch {
    /* ignore */
  }
}

/** 从 assistant 消息中提取纯文本 */
function extractText(message: any): string {
  if (!message || message.role !== "assistant") return "";
  const content = message.content;
  if (!Array.isArray(content)) return "";
  return content
    .filter((b: any) => b && b.type === "text" && typeof b.text === "string")
    .map((b: any) => b.text)
    .join("\n")
    .trim();
}

/** 启发式判断：这段回复是否在向用户提问 */
function looksLikeQuestion(text: string): boolean {
  const t = text.trim();
  if (!t) return false;
  const tail = t.slice(-400); // 只看结尾，提问一般都在最后

  // 1. 以问号收尾（容忍结尾的 markdown 符号、括号、引用符）
  if (/[?？]["'`)\]*_>~\s,。！!]*$/.test(tail)) return true;

  // 2. 常见确认/询问句式
  const QUESTION_PATTERNS = [
    /需要我(做|帮|继续|处理|修改|调整)/,
    /要不要我/,
    /是否(需要|希望|确认|要)/,
    /请(确认|选择|告诉我|提供|输入)/,
    /你(想|希望|打算)(让我)?(怎么|如何|继续|选|我)/,
    /可以吗[。！!.\s]*$/,
    /行吗[。！!.\s]*$/,
    /怎么样[。！!.\s]*$/,
  ];
  return QUESTION_PATTERNS.some((p) => p.test(tail));
}

export default function (pi: ExtensionAPI) {
  pi.on("session_start", async (_event, ctx) => {
    flashPath = resolveFlashPath();

    // 恢复开关状态
    for (const entry of ctx.sessionManager.getEntries()) {
      if (entry.type === "custom" && entry.customType === "flash-notify-state") {
        enabled = (entry.data as any)?.enabled !== false;
      }
    }

    if (!flashPath) {
      ctx.ui.notify(
        "flash-notify: 未找到 flash_notify.exe（PATH 与注册表均无），扩展已待机",
        "warning",
      );
    }
  });

  // 缓存本轮最后一条 assistant 文本（agent_settled 时用于判断是否提问）
  pi.on("agent_end", async (event: any) => {
    const msgs = event?.messages ?? [];
    for (let i = msgs.length - 1; i >= 0; i--) {
      const text = extractText(msgs[i]);
      if (text) {
        lastAssistantText = text;
        return;
      }
    }
  });

  // agent 完全空闲（无重试/压缩/排队消息）= 等待用户输入的时机
  pi.on("agent_settled", async (_event, ctx) => {
    if (!enabled) return;
    if (ONLY_TUI && ctx.mode !== "tui") return;

    const color = looksLikeQuestion(lastAssistantText)
      ? COLOR_QUESTION
      : COLOR_DONE;
    flash(color);
  });

  // /flash-notify on|off|status
  pi.registerCommand("flash-notify", {
    description: "闪屏提醒开关: /flash-notify on|off|status",
    handler: async (args, ctx) => {
      const a = args.trim().toLowerCase();
      if (a === "on") enabled = true;
      else if (a === "off") enabled = false;
      else if (a === "" || a === "status") {
        ctx.ui.notify(
          `flash-notify: ${enabled ? "开启" : "关闭"}\n路径: ${flashPath ?? "未找到"}`,
          "info",
        );
        return;
      } else {
        ctx.ui.notify("用法: /flash-notify on|off|status", "warning");
        return;
      }
      pi.appendEntry("flash-notify-state", { enabled });
      ctx.ui.notify(`闪屏提醒已${enabled ? "开启" : "关闭"}`, "info");
    },
  });
}
