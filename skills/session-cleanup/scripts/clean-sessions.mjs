#!/usr/bin/env node
/**
 * pi 会话清理
 *
 * 默认 dry-run：只统计和列出可删除项，不做任何修改。
 * 加 --apply 才会永久删除（不进回收站）。
 *
 * 保留规则（按优先级）：
 *   1. 当前正在运行的会话（PI_SESSION_FILE）
 *   2. guard 扩展登记的活跃会话（state/live-sessions/*.json，PID 仍存活）
 *   3. 已用 /name 手动命名的顶层会话（名字非空且不以 subagent- 开头）
 *   4. 最近 --keep-recent 分钟内有写入、且确实有过用户消息的文件（默认 30）
 *   5. 刚创建 2 分钟内的空会话（没有任何用户消息，避免误删刚打开的窗口）
 *   6. 子代理运行目录中，最近 --keep-child-hours 小时内有写入的 session.jsonl（默认 24）
 *
 * 其余全部视为“未命名且未在使用”，可删除。
 */

import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import readline from "node:readline";

const rawArgs = process.argv.slice(2);

function hasFlag(name) {
  return rawArgs.includes(name);
}

function option(name, fallback) {
  const index = rawArgs.indexOf(name);
  if (index === -1) return fallback;
  const value = rawArgs[index + 1];
  if (value === undefined || value.startsWith("--")) return fallback;
  return value;
}

function intOption(name, fallback) {
  const value = Number.parseInt(option(name, ""), 10);
  return Number.isFinite(value) && value >= 0 ? value : fallback;
}

const APPLY = hasFlag("--apply");
const JSON_OUT = hasFlag("--json");
const VERBOSE = hasFlag("--verbose");
const DELETE_ALL = hasFlag("--all");
const targetNames = [];
for (let i = 0; i < rawArgs.length; i += 1) {
  if (rawArgs[i] === "--name" && rawArgs[i + 1] && !rawArgs[i + 1].startsWith("--")) {
    targetNames.push(rawArgs[i + 1]);
  }
}
if (DELETE_ALL && targetNames.length > 0) {
  console.error("--all 与 --name 不能同时使用");
  process.exit(2);
}
if (rawArgs.includes("--name") && targetNames.length === 0) {
  console.error("--name 后面需要跟一个会话名");
  process.exit(2);
}
const DELETE_MODE = targetNames.length > 0 ? "name" : DELETE_ALL ? "all" : "default";
const KEEP_RECENT_MIN = intOption("--keep-recent", 30);
const KEEP_CHILD_HOURS = intOption("--keep-child-hours", 24);
const TRIVIAL_GRACE_MIN = 2;

const agentDir = process.env.PI_CODING_AGENT_DIR
  ? path.resolve(process.env.PI_CODING_AGENT_DIR)
  : path.join(os.homedir(), ".pi", "agent");

const sessionsDir = option("--dir", process.env.PI_CODING_AGENT_SESSION_DIR)
  ? path.resolve(option("--dir", process.env.PI_CODING_AGENT_SESSION_DIR))
  : path.join(agentDir, "sessions");

const registryDir = path.join(agentDir, "state", "live-sessions");

const extraKeep = [];
for (let i = 0; i < rawArgs.length; i += 1) {
  if (rawArgs[i] === "--keep" && rawArgs[i + 1] && !rawArgs[i + 1].startsWith("--")) {
    extraKeep.push(path.resolve(rawArgs[i + 1]));
  }
}

function norm(filePath) {
  return path.resolve(filePath).replace(/\\/g, "/").toLowerCase();
}

function formatBytes(bytes) {
  if (bytes < 1024) return `${bytes} B`;
  const units = ["KB", "MB", "GB", "TB"];
  let value = bytes / 1024;
  let unit = units[0];
  for (let i = 1; i < units.length && value >= 1024; i += 1) {
    value /= 1024;
    unit = units[i];
  }
  return `${value.toFixed(value >= 100 ? 0 : 1)} ${unit}`;
}

function pidAlive(pid) {
  if (!Number.isInteger(pid) || pid <= 0) return false;
  try {
    process.kill(pid, 0);
    return true;
  } catch (error) {
    return error && error.code === "EPERM";
  }
}

function listJsonl(dir) {
  const out = [];
  const stack = [dir];
  while (stack.length > 0) {
    const current = stack.pop();
    let entries;
    try {
      entries = fs.readdirSync(current, { withFileTypes: true });
    } catch {
      continue;
    }
    for (const entry of entries) {
      const full = path.join(current, entry.name);
      if (entry.isDirectory()) {
        stack.push(full);
      } else if (entry.isFile() && entry.name.endsWith(".jsonl")) {
        out.push(full);
      }
    }
  }
  return out;
}

function loadRegistry() {
  const live = new Set();
  const stale = [];
  if (!fs.existsSync(registryDir)) return { live, stale };

  for (const name of fs.readdirSync(registryDir)) {
    if (!name.endsWith(".json")) continue;
    const file = path.join(registryDir, name);
    let data;
    try {
      data = JSON.parse(fs.readFileSync(file, "utf8"));
    } catch {
      stale.push({ file, reason: "无法解析" });
      continue;
    }
    if (pidAlive(Number(data.pid)) && typeof data.sessionFile === "string") {
      live.add(norm(data.sessionFile));
    } else {
      stale.push({ file, reason: pidAlive(Number(data.pid)) ? "缺少 sessionFile" : `PID ${data.pid} 已退出` });
    }
  }
  return { live, stale };
}

function scanSession(file) {
  return new Promise((resolve) => {
    let name;
    let hasUserMessage = false;
    let settled = false;
    const result = () => ({ name, hasUserMessage });
    const finish = () => {
      if (settled) return;
      settled = true;
      resolve(result());
    };

    const stream = fs.createReadStream(file, { encoding: "utf8" });
    const lines = readline.createInterface({ input: stream, crlfDelay: Infinity });
    lines.on("line", (line) => {
      if (!hasUserMessage && line.includes('"role":"user"')) hasUserMessage = true;
      if (!line.includes('"session_info"')) return;
      try {
        const entry = JSON.parse(line);
        if (entry && entry.type === "session_info") {
          name = typeof entry.name === "string" ? entry.name.trim() : undefined;
        }
      } catch {
        // 损坏的行忽略，不影响其他条目
      }
    });
    lines.on("close", finish);
    lines.on("error", finish);
    stream.on("error", finish);
  });
}

async function mapLimit(items, limit, worker) {
  const results = new Array(items.length);
  let next = 0;
  const runners = Array.from({ length: Math.min(limit, items.length) }, async () => {
    while (true) {
      const index = next;
      next += 1;
      if (index >= items.length) return;
      results[index] = await worker(items[index], index);
    }
  });
  await Promise.all(runners);
  return results;
}

function removeEmptyDirs(dir, root) {
  let entries;
  try {
    entries = fs.readdirSync(dir, { withFileTypes: true });
  } catch {
    return;
  }
  for (const entry of entries) {
    if (entry.isDirectory()) {
      removeEmptyDirs(path.join(dir, entry.name), root);
    }
  }
  if (path.resolve(dir) === path.resolve(root)) return;
  try {
    if (fs.readdirSync(dir).length === 0) fs.rmdirSync(dir);
  } catch {
    // 目录非空或被占用时忽略
  }
}

async function main() {
  if (!fs.existsSync(sessionsDir)) {
    console.error(`会话目录不存在: ${sessionsDir}`);
    process.exit(2);
  }

  const now = Date.now();
  const currentSession = process.env.PI_SESSION_FILE ? norm(process.env.PI_SESSION_FILE) : null;
  const extraKeepNorm = new Set(extraKeep.map(norm));

  const registry = loadRegistry();
  const files = listJsonl(sessionsDir);

  const topLevelFiles = [];
  const nestedFiles = [];
  for (const file of files) {
    const relative = path.relative(sessionsDir, file);
    const depth = relative.split(path.sep).length;
    if (depth === 2) topLevelFiles.push(file);
    else nestedFiles.push(file);
  }

  // 只解析顶层会话的名字和是否出现过用户消息；嵌套子会话按规则视为自动名。
  const scans = await mapLimit(topLevelFiles, 8, async (file) => {
    try {
      return await scanSession(file);
    } catch {
      return { name: undefined, hasUserMessage: false };
    }
  });
  const scanByFile = new Map(topLevelFiles.map((file, index) => [file, scans[index]]));

  const kept = [];
  const untouched = [];
  const candidates = [];
  let totalBytes = 0;

  for (const file of files) {
    let stat;
    try {
      stat = fs.statSync(file);
    } catch {
      continue;
    }
    totalBytes += stat.size;

    const normalized = norm(file);
    const isTopLevel = scanByFile.has(file);
    const scan = scanByFile.get(file);
    const name = scan?.name;
    const named = isTopLevel && typeof name === "string" && name.length > 0 && !name.startsWith("subagent-");
    const trivial = isTopLevel && !named && !scan?.hasUserMessage;
    const ageMs = now - stat.mtimeMs;
    const item = { file, size: stat.size, mtime: stat.mtimeMs, name, named, trivial, nested: !isTopLevel };

    const protectedReason =
      normalized === currentSession
        ? "当前会话"
        : registry.live.has(normalized)
          ? "活跃登记"
          : extraKeepNorm.has(normalized)
            ? "手动保留"
            : undefined;

    if (protectedReason) {
      kept.push({ ...item, reason: protectedReason });
      continue;
    }

    if (DELETE_MODE === "all") {
      candidates.push({ ...item, targeted: true });
      continue;
    }

    if (DELETE_MODE === "name") {
      if (isTopLevel && typeof name === "string" && targetNames.includes(name)) {
        candidates.push({ ...item, targeted: true });
      } else {
        untouched.push(item);
      }
      continue;
    }

    let reason;
    if (named) reason = "已命名";
    else if (trivial && ageMs < TRIVIAL_GRACE_MIN * 60 * 1000) reason = `空会话，创建不足 ${TRIVIAL_GRACE_MIN} 分钟`;
    else if (!trivial && ageMs < KEEP_RECENT_MIN * 60 * 1000) reason = `最近 ${KEEP_RECENT_MIN} 分钟有写入`;
    else if (!isTopLevel && ageMs < KEEP_CHILD_HOURS * 60 * 60 * 1000) reason = `子代理 ${KEEP_CHILD_HOURS} 小时内运行`;

    if (reason) kept.push({ ...item, reason });
    else candidates.push(item);
  }

  const candidateBytes = candidates.reduce((sum, item) => sum + item.size, 0);
  const keptBytes = kept.reduce((sum, item) => sum + item.size, 0);
  const untouchedBytes = untouched.reduce((sum, item) => sum + item.size, 0);
  const keptNamed = kept.filter((item) => item.reason === "已命名");
  const keptProtected = kept.filter((item) => item.reason !== "已命名");
  const topLevelCandidates = candidates.filter((item) => !item.nested);
  const nestedCandidates = candidates.filter((item) => item.nested);
  const namedCandidates = candidates.filter((item) => item.named);
  const skippedTargets =
    DELETE_MODE === "name" ? kept.filter((item) => item.named && targetNames.includes(item.name)) : [];
  const matchedTargetNames = new Set(
    [...candidates, ...kept]
      .filter((item) => item.named && targetNames.includes(item.name))
      .map((item) => item.name),
  );
  const missingTargets = DELETE_MODE === "name" ? targetNames.filter((name) => !matchedTargetNames.has(name)) : [];

  const summary = {
    sessionsDir,
    mode: APPLY ? "apply" : "dry-run",
    selection: DELETE_MODE,
    targetNames,
    totalFiles: files.length,
    totalBytes,
    keptFiles: kept.length,
    keptBytes,
    keptNamedFiles: keptNamed.length,
    keptProtectedFiles: keptProtected.length,
    untouchedFiles: untouched.length,
    untouchedBytes,
    staleRegistrations: registry.stale.length,
    candidateFiles: candidates.length,
    candidateBytes,
    topLevelCandidateFiles: topLevelCandidates.length,
    topLevelCandidateBytes: topLevelCandidates.reduce((sum, item) => sum + item.size, 0),
    nestedCandidateFiles: nestedCandidates.length,
    nestedCandidateBytes: nestedCandidates.reduce((sum, item) => sum + item.size, 0),
    namedCandidateFiles: namedCandidates.length,
    namedCandidateBytes: namedCandidates.reduce((sum, item) => sum + item.size, 0),
    skippedTargets: skippedTargets.map((item) => ({ file: item.file, name: item.name, reason: item.reason, size: item.size })),
    missingTargets,
    kept: kept.map((item) => ({ file: item.file, reason: item.reason, name: item.name, size: item.size })),
    candidates: candidates.map((item) => ({ file: item.file, size: item.size, nested: item.nested, name: item.name })),
  };

  if (JSON_OUT) {
    console.log(JSON.stringify(summary, null, 2));
  } else {
    const selectionLabel =
      DELETE_MODE === "all"
        ? "删除全部未在使用的会话（含已命名）"
        : DELETE_MODE === "name"
          ? `仅删除指定命名会话: ${targetNames.join(", ")}`
          : "仅删除未命名且未在使用的会话";

    console.log(`pi 会话清理（${APPLY ? "执行删除" : "dry-run，不删除任何文件"}）`);
    console.log(`目录: ${sessionsDir}`);
    console.log(`模式: ${selectionLabel}`);
    console.log("");
    console.log(`总计: ${files.length} 个文件 / ${formatBytes(totalBytes)}`);

    if (DELETE_MODE === "name") {
      console.log(`指定名字命中: ${candidates.length} 个 / ${formatBytes(candidateBytes)}`);
      console.log(`其余不动: ${files.length - candidates.length} 个 / ${formatBytes(totalBytes - candidateBytes)}`);
      if (missingTargets.length > 0) console.log(`未找到: ${missingTargets.join(", ")}`);
      for (const item of skippedTargets) {
        console.log(`跳过（${item.reason}）: [${item.name}] ${item.file}`);
      }
    } else {
      console.log(`保留${DELETE_MODE === "all" ? "（正在使用）" : ""}: ${kept.length} 个 / ${formatBytes(keptBytes)}`);
      if (DELETE_MODE === "default") {
        console.log(`  - 已命名: ${keptNamed.length} 个 / ${formatBytes(keptNamed.reduce((sum, item) => sum + item.size, 0))}`);
        console.log(`  - 当前/活跃/最近写入/子代理保护: ${keptProtected.length} 个`);
      }
    }

    console.log(`可删除: ${candidates.length} 个 / ${formatBytes(candidateBytes)}`);
    console.log(
      `  - 顶层${DELETE_MODE === "default" ? "未命名" : ""}: ${topLevelCandidates.length} 个 / ${formatBytes(summary.topLevelCandidateBytes)}`,
    );
    console.log(`  - 嵌套子代理: ${nestedCandidates.length} 个 / ${formatBytes(summary.nestedCandidateBytes)}`);
    if (namedCandidates.length > 0) {
      console.log(`  - 其中已命名: ${namedCandidates.length} 个 / ${formatBytes(summary.namedCandidateBytes)}`);
    }
    if (registry.stale.length > 0) {
      console.log(`过期活跃登记: ${registry.stale.length} 个${APPLY ? "（将清理）" : "（--apply 时清理）"}`);
    }

    if (keptNamed.length > 0) {
      console.log("");
      console.log("保留的已命名会话:");
      for (const item of keptNamed) {
        console.log(`  [${item.name}] ${item.file}`);
      }
    }

    if (keptProtected.length > 0 && VERBOSE) {
      console.log("");
      console.log("受保护的会话:");
      for (const item of keptProtected) {
        console.log(`  (${item.reason}) ${item.file}`);
      }
    }

    if (candidates.length > 0) {
      const shown = VERBOSE ? candidates : [...candidates].sort((a, b) => b.size - a.size).slice(0, 10);
      console.log("");
      console.log(VERBOSE ? "全部可删除项:" : "最大的 10 个可删除项:");
      for (const item of shown) {
        console.log(`  ${formatBytes(item.size).padStart(9)}  ${item.file}`);
      }
      if (!VERBOSE && candidates.length > shown.length) {
        console.log(`  ... 另有 ${candidates.length - shown.length} 个，用 --verbose 查看全部`);
      }
    }

    if (!APPLY && candidates.length > 0) {
      console.log("");
      console.log("以上为预览。确认后加 --apply 永久删除（不进回收站）。");
    }
  }

  if (!APPLY) return;

  // 删除前重新读取活跃登记，避免扫描期间新启动的会话被误删。
  const finalRegistry = loadRegistry();
  let deletedFiles = 0;
  let deletedBytes = 0;
  const failures = [];

  for (const item of candidates) {
    const normalized = norm(item.file);
    if (normalized === currentSession) continue;
    if (finalRegistry.live.has(normalized)) continue;
    if (extraKeepNorm.has(normalized)) continue;

    let stat;
    try {
      stat = fs.statSync(item.file);
      if (DELETE_MODE === "default") {
        const graceMs = item.trivial ? TRIVIAL_GRACE_MIN * 60 * 1000 : KEEP_RECENT_MIN * 60 * 1000;
        if (now - stat.mtimeMs < graceMs) continue;
        if (item.nested && now - stat.mtimeMs < KEEP_CHILD_HOURS * 60 * 60 * 1000) continue;
      }
    } catch {
      continue;
    }

    try {
      fs.unlinkSync(item.file);
      deletedFiles += 1;
      deletedBytes += stat.size;
    } catch (error) {
      failures.push({ file: item.file, error: error instanceof Error ? error.message : String(error) });
    }
  }

  removeEmptyDirs(sessionsDir, sessionsDir);

  let prunedRegistrations = 0;
  for (const entry of finalRegistry.stale) {
    try {
      fs.unlinkSync(entry.file);
      prunedRegistrations += 1;
    } catch {
      // 忽略
    }
  }

  console.log("");
  console.log(`已删除: ${deletedFiles} 个文件 / ${formatBytes(deletedBytes)}`);
  if (prunedRegistrations > 0) console.log(`已清理过期活跃登记: ${prunedRegistrations} 个`);
  if (failures.length > 0) {
    console.log(`失败: ${failures.length} 个`);
    for (const failure of failures) console.log(`  ${failure.file}: ${failure.error}`);
    process.exitCode = 1;
  }
}

main().catch((error) => {
  console.error(error);
  process.exit(1);
});
