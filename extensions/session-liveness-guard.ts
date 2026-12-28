// session-liveness-guard.ts — pi 全局扩展：登记当前进程正在使用的会话文件
//
// 目的：让 session-cleanup skill 能可靠判断“哪些会话正被某个 pi 窗口打开”，
// 从而绝不删除活跃会话。本扩展只写一个很小的登记文件，不修改 pi 的任何行为。
//
// 登记位置：<agentDir>/state/live-sessions/<sessionId>.json
// 进程退出（session_shutdown）时删除；异常退出留下的陈旧登记由清理脚本按 PID 判断后清除。

import type { ExtensionAPI } from "@earendil-works/pi-coding-agent";
import { mkdirSync, readFileSync, readdirSync, renameSync, unlinkSync, writeFileSync } from "node:fs";
import { homedir } from "node:os";
import { join, resolve } from "node:path";

function getRegistryDir(): string {
  const agentDir = process.env.PI_CODING_AGENT_DIR
    ? resolve(process.env.PI_CODING_AGENT_DIR)
    : join(homedir(), ".pi", "agent");
  return join(agentDir, "state", "live-sessions");
}

function registrationFile(sessionId: string): string {
  return join(getRegistryDir(), `${sessionId}.json`);
}

function pidAlive(pid: number): boolean {
  if (!Number.isInteger(pid) || pid <= 0) return false;
  try {
    process.kill(pid, 0);
    return true;
  } catch (error) {
    return error instanceof Error && "code" in error && error.code === "EPERM";
  }
}

function pruneDeadRegistrations(): void {
  let names: string[];
  try {
    names = readdirSync(getRegistryDir());
  } catch {
    return;
  }
  for (const name of names) {
    if (!name.endsWith(".json")) continue;
    const file = join(getRegistryDir(), name);
    try {
      const data = JSON.parse(readFileSync(file, "utf8"));
      if (!pidAlive(Number(data.pid))) unlinkSync(file);
    } catch {
      try {
        unlinkSync(file);
      } catch {
        // 忽略
      }
    }
  }
}

export default function (pi: ExtensionAPI) {
  let registeredSessionId: string | undefined;
  let pruned = false;

  pi.on("session_start", async (_event, ctx) => {
    if (!pruned) {
      pruned = true;
      pruneDeadRegistrations();
    }

    const sessionFile = ctx.sessionManager.getSessionFile();
    const sessionId = ctx.sessionManager.getSessionId();
    if (!sessionFile) return;

    try {
      mkdirSync(getRegistryDir(), { recursive: true });
      const file = registrationFile(sessionId);
      const temporary = `${file}.${process.pid}.tmp`;
      const payload = {
        version: 1,
        pid: process.pid,
        sessionId,
        sessionFile: resolve(sessionFile),
        cwd: ctx.sessionManager.getCwd(),
        registeredAt: new Date().toISOString(),
      };
      writeFileSync(temporary, `${JSON.stringify(payload, null, 2)}\n`, "utf8");
      renameSync(temporary, file);
      registeredSessionId = sessionId;
    } catch {
      // 登记失败不影响 pi 正常运行
    }
  });

  pi.on("session_shutdown", async (_event, _ctx) => {
    if (!registeredSessionId) return;
    const file = registrationFile(registeredSessionId);
    try {
      const data = JSON.parse(readFileSync(file, "utf8"));
      if (Number(data.pid) === process.pid) unlinkSync(file);
    } catch {
      // 文件可能已被清理；忽略
    }
    registeredSessionId = undefined;
  });
}
