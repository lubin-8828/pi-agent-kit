#!/usr/bin/env node
// Migrate a pi session to a new working directory.
// Usage: node migrate-session.mjs --target <dir> [--session <path|id>] [--apply] [--json]

import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { spawn } from "node:child_process";
import { fileURLToPath } from "node:url";

const SELF = fileURLToPath(import.meta.url);

class CliError extends Error {
  constructor(message, exitCode = 1) {
    super(message);
    this.exitCode = exitCode;
  }
}

function usage() {
  return [
    "pi 会话迁移工具",
    "",
    "用法：",
    "  node migrate-session.mjs --target <dir> [--session <path|id>] [--apply] [--json]",
    "",
    "参数：",
    "  --session <path|id>   会话文件路径或会话 ID（默认 PI_SESSION_FILE / PI_SESSION_ID）",
    "  --target <dir>        目标工作目录（必须已存在）",
    "  --agent-dir <dir>     pi agent 目录（默认 PI_CODING_AGENT_DIR 或 ~/.pi/agent）",
    "  --apply               实际执行（不加则只预览，不改任何文件）",
    "  --json                输出 JSON 报告",
    "  --help                显示帮助",
  ].join("\n");
}

function parseArgs(argv) {
  const out = { apply: false, json: false, help: false, cleanup: false };
  const takesValue = new Map([
    ["--session", "session"],
    ["--target", "target"],
    ["--agent-dir", "agentDir"],
    ["--pid", "pid"],
    ["--old-path", "oldPath"],
    ["--old-dir", "oldDir"],
    ["--agent-root", "agentRoot"],
  ]);
  for (let i = 0; i < argv.length; i++) {
    const a = argv[i];
    if (a === "--apply") out.apply = true;
    else if (a === "--json") out.json = true;
    else if (a === "--help" || a === "-h") out.help = true;
    else if (a === "--cleanup") out.cleanup = true;
    else if (takesValue.has(a)) {
      const key = takesValue.get(a);
      const v = argv[++i];
      if (v === undefined) throw new CliError(`参数 ${a} 缺少值`);
      out[key] = v;
    } else {
      throw new CliError(`未知参数：${a}`);
    }
  }
  return out;
}

function getAgentDir(arg) {
  if (arg) return path.resolve(arg);
  if (process.env.PI_CODING_AGENT_DIR) return path.resolve(process.env.PI_CODING_AGENT_DIR);
  return path.join(os.homedir(), ".pi", "agent");
}

function normalizeUserPath(input) {
  let p = String(input).trim();
  if (!p) throw new CliError("目标目录不能为空");
  if (p === "~") p = os.homedir();
  else if (/^~[\\/]/.test(p)) p = path.join(os.homedir(), p.slice(2));
  if (process.platform === "win32") {
    // Git Bash / WSL style paths: /e/foo, /mnt/e/foo, /cygdrive/e/foo
    let m = p.match(/^\/(?:mnt|cygdrive)\/([a-zA-Z])(?:\/|$)(.*)$/);
    if (!m) m = p.match(/^\/([a-zA-Z])(?:\/|$)(.*)$/);
    if (m) p = `${m[1].toUpperCase()}:/${m[2]}`;
  }
  return path.resolve(p);
}

function encodeSessionDirName(cwd) {
  const resolved = path.resolve(cwd);
  const safe = resolved.replace(/^[/\\]/, "").replace(/[/\\:]/g, "-");
  return `--${safe}--`;
}

function comparisonKey(p) {
  let r = path.resolve(p);
  try {
    r = fs.realpathSync.native(r);
  } catch {
    // path may not exist yet
  }
  return process.platform === "win32" ? r.toLowerCase() : r;
}

function isPidAlive(pid) {
  if (!Number.isInteger(pid) || pid <= 0) return false;
  try {
    process.kill(pid, 0);
    return true;
  } catch (e) {
    return e && e.code === "EPERM";
  }
}

function findSessionById(agentDir, id) {
  const sessionsRoot = path.join(agentDir, "sessions");
  const matches = [];
  const walk = (dir) => {
    let entries;
    try {
      entries = fs.readdirSync(dir, { withFileTypes: true });
    } catch {
      return;
    }
    for (const ent of entries) {
      const full = path.join(dir, ent.name);
      if (ent.isDirectory()) walk(full);
      else if (ent.isFile() && ent.name.endsWith(`_${id}.jsonl`)) matches.push(full);
    }
  };
  walk(sessionsRoot);
  if (matches.length === 1) return matches[0];
  if (matches.length > 1) throw new CliError(`找到多个会话 ID ${id} 的文件，请用 --session 指定完整路径：\n${matches.join("\n")}`);
  throw new CliError(`未找到会话 ${id}（在 ${sessionsRoot} 下）`);
}

function resolveSessionFile(args, agentDir) {
  const candidate = args.session || process.env.PI_SESSION_FILE || process.env.PI_SESSION_ID;
  if (!candidate) {
    throw new CliError("未指定会话：请传 --session <文件|id>，或设置 PI_SESSION_FILE / PI_SESSION_ID");
  }
  const asPath = path.resolve(candidate);
  if (fs.existsSync(asPath) && fs.statSync(asPath).isFile()) return asPath;
  return findSessionById(agentDir, candidate);
}

function readSession(file) {
  const buf = fs.readFileSync(file);
  const text = buf.toString("utf8");
  const nl = text.indexOf("\n");
  if (nl < 0) throw new CliError(`会话文件不是有效的 JSONL（缺少换行）：${file}`);
  const rawLine = text.slice(0, nl);
  const firstLine = rawLine.endsWith("\r") ? rawLine.slice(0, -1) : rawLine;
  let header;
  try {
    header = JSON.parse(firstLine);
  } catch (e) {
    throw new CliError(`会话首行不是有效 JSON：${e.message}`);
  }
  if (!header || header.type !== "session" || typeof header.id !== "string" || typeof header.cwd !== "string") {
    throw new CliError("会话首行不是有效的 pi SessionHeader（需要 type=session、id、cwd）");
  }
  return { text, header, rest: text.slice(nl) };
}

function readLiveRegistry(agentDir, sessionId) {
  const file = path.join(agentDir, "state", "live-sessions", `${sessionId}.json`);
  if (!fs.existsSync(file)) return { file, entry: null, alive: false };
  let entry = null;
  try {
    entry = JSON.parse(fs.readFileSync(file, "utf8"));
  } catch {
    return { file, entry: null, alive: false };
  }
  const alive = !!entry && isPidAlive(Number(entry.pid));
  return { file, entry, alive };
}

function writeAtomic(file, data) {
  fs.mkdirSync(path.dirname(file), { recursive: true });
  const tmp = `${file}.tmp-${process.pid}-${Date.now()}`;
  fs.writeFileSync(tmp, data, "utf8");
  fs.renameSync(tmp, file);
}

function tryRemoveOldDir(agentDir, oldDir) {
  try {
    const absOld = path.resolve(oldDir);
    const sessionsRoot = path.resolve(agentDir, "sessions");
    const isDefaultCwdDir =
      path.dirname(absOld) === sessionsRoot &&
      path.basename(absOld).startsWith("--") &&
      path.basename(absOld).endsWith("--");
    if (!isDefaultCwdDir) return false;
    const left = fs.readdirSync(absOld);
    if (left.length === 0) {
      fs.rmdirSync(absOld);
      return true;
    }
  } catch {
    // ignore
  }
  return false;
}

async function runCleanup(args) {
  const pid = Number(args.pid);
  if (!Number.isInteger(pid) || !args.oldPath) throw new CliError("cleanup 参数无效");
  while (isPidAlive(pid)) {
    await new Promise((r) => setTimeout(r, 1000));
  }
  try {
    const st = fs.lstatSync(args.oldPath);
    if (st.isFile() || st.isSymbolicLink()) fs.unlinkSync(args.oldPath);
  } catch {
    // already gone
  }
  if (args.oldDir && args.agentRoot) {
    tryRemoveOldDir(args.agentRoot, args.oldDir);
  }
}

function formatReport(r) {
  const lines = [];
  lines.push(`会话：${r.sessionId}`);
  lines.push(`旧 cwd：${r.oldCwd}`);
  lines.push(`新 cwd：${r.newCwd}`);
  lines.push(`源文件：${r.source}`);
  lines.push(`目标文件：${r.targetFile}`);
  if (r.action === "already_in_target") {
    lines.push("状态：已位于目标目录，无需迁移");
    return lines.join("\n");
  }
  if (r.action === "dry_run") {
    lines.push(`状态：预览（未改动）。${r.live ? `会话活跃，pid=${r.pid}，将使用硬链接并在进程退出后清理旧路径。` : "会话当前不活跃，将直接移动。"}`);
    lines.push("确认无误后加 --apply 执行。");
    return lines.join("\n");
  }
  lines.push(`状态：迁移完成${r.live ? `（活跃会话，pid=${r.pid}，旧路径由清理进程 PID ${r.watcherPid} 待其退出后删除）` : ""}`);
  return lines.join("\n");
}

async function migrate(args) {
  const agentDir = getAgentDir(args.agentDir);
  const target = normalizeUserPath(args.target);
  let st;
  try {
    st = fs.statSync(target);
  } catch {
    throw new CliError(`目标目录不存在：${target}`, 2);
  }
  if (!st.isDirectory()) throw new CliError(`目标不是目录：${target}`, 2);

  const source = resolveSessionFile(args, agentDir);
  const { header, rest } = readSession(source);
  const oldCwd = header.cwd;
  const sessionId = header.id;

  if (comparisonKey(oldCwd) === comparisonKey(target)) {
    const result = {
      ok: true,
      action: "already_in_target",
      sessionId,
      source,
      targetFile: source,
      oldCwd,
      newCwd: target,
      live: false,
    };
    return result;
  }

  const newDir = path.join(agentDir, "sessions", encodeSessionDirName(target));
  const newFile = path.join(newDir, path.basename(source));
  if (fs.existsSync(newFile)) {
    if (comparisonKey(newFile) === comparisonKey(source)) {
      return {
        ok: true,
        action: "already_in_target",
        sessionId,
        source,
        targetFile: newFile,
        oldCwd,
        newCwd: target,
        live: false,
      };
    }
    throw new CliError(`目标会话文件已存在，为避免覆盖已中止：${newFile}`, 2);
  }

  const liveInfo = readLiveRegistry(agentDir, sessionId);
  const live = liveInfo.alive;
  const pid = live ? Number(liveInfo.entry.pid) : null;

  if (!args.apply) {
    return {
      ok: true,
      action: "dry_run",
      sessionId,
      source,
      targetFile: newFile,
      oldCwd,
      newCwd: target,
      live,
      pid,
    };
  }

  const newContent = JSON.stringify({ ...header, cwd: target }) + rest;

  if (!live) {
    writeAtomic(newFile, newContent);
    try {
      fs.unlinkSync(source);
    } catch (e) {
      throw new CliError(`已写入新会话文件，但删除旧文件失败：${e.message}（请手动删除 ${source}）`);
    }
    tryRemoveOldDir(agentDir, path.dirname(source));
    if (fs.existsSync(liveInfo.file)) {
      try {
        fs.unlinkSync(liveInfo.file);
      } catch {
        // ignore
      }
    }
    return {
      ok: true,
      action: "migrated",
      sessionId,
      source,
      targetFile: newFile,
      oldCwd,
      newCwd: target,
      live: false,
      pid: null,
      watcherPid: null,
    };
  }

  // Active session: point the old path at the new file's inode so the running
  // pi process keeps appending to the migrated file.
  writeAtomic(newFile, newContent);
  const backup = `${source}.migrate-bak-${Date.now()}`;
  fs.renameSync(source, backup);
  try {
    fs.linkSync(newFile, source);
  } catch (e) {
    try {
      fs.renameSync(backup, source);
    } catch {
      // best effort rollback
    }
    try {
      fs.unlinkSync(newFile);
    } catch {
      // ignore
    }
    throw new CliError(`创建硬链接失败，已回滚：${e.message}`);
  }
  fs.unlinkSync(backup);

  // Update the live registry so liveness/shutdown management points at the new file.
  try {
    const updated = { ...liveInfo.entry, sessionFile: newFile, cwd: target };
    writeAtomic(liveInfo.file, JSON.stringify(updated, null, 2) + "\n");
  } catch (e) {
    throw new CliError(`会话已硬链接迁移，但更新 live-sessions 登记失败：${e.message}（请手动把 ${liveInfo.file} 的 sessionFile/cwd 更新为新路径）`);
  }

  // Detached watcher removes the old hardlink + empty old directory after pi exits.
  const child = spawn(
    process.execPath,
    [SELF, "--cleanup", "--pid", String(pid), "--old-path", source, "--old-dir", path.dirname(source), "--agent-root", agentDir],
    { detached: true, stdio: "ignore", windowsHide: true },
  );
  child.unref();

  return {
    ok: true,
    action: "migrated",
    sessionId,
    source,
    targetFile: newFile,
    oldCwd,
    newCwd: target,
    live: true,
    pid,
    watcherPid: child.pid ?? null,
  };
}

async function main() {
  const args = parseArgs(process.argv.slice(2));
  if (args.help) {
    process.stdout.write(usage() + "\n");
    return 0;
  }
  if (args.cleanup) {
    await runCleanup(args);
    return 0;
  }
  if (!args.target) throw new CliError("缺少 --target <目标目录>\n\n" + usage());
  try {
    const result = await migrate(args);
    if (args.json) process.stdout.write(JSON.stringify(result) + "\n");
    else process.stdout.write(formatReport(result) + "\n");
    return 0;
  } catch (e) {
    if (args.json) {
      process.stdout.write(JSON.stringify({ ok: false, error: e.message, exitCode: e.exitCode || 1 }) + "\n");
    } else {
      process.stderr.write(`错误：${e.message}\n`);
    }
    return e.exitCode || 1;
  }
}

main()
  .then((code) => process.exit(code))
  .catch((e) => {
    process.stderr.write(`错误：${e?.message || e}\n`);
    process.exit(1);
  });
