#!/usr/bin/env node
// 等待原 pi 进程退出后删除迁移遗留的旧会话路径硬链接；仅在旧、新路径仍指向同一 inode 时才删除。
import fs from "node:fs";
import path from "node:path";

const isWin = process.platform === "win32";
const argv = process.argv.slice(2);

function opt(name) {
  const i = argv.indexOf(name);
  return i >= 0 ? argv[i + 1] : undefined;
}

const pidRaw = opt("--pid");
const oldPath = opt("--old");
const newPath = opt("--new");
const oldDir = opt("--old-dir") || (oldPath ? path.dirname(oldPath) : undefined);

if (!pidRaw || !oldPath || !newPath) {
  process.exit(2);
}
const pid = Number(pidRaw);
if (!Number.isInteger(pid) || pid <= 0) process.exit(2);

function normKey(p) {
  let r = path.resolve(p);
  if (isWin) r = r.toLowerCase();
  return r;
}

function sleepSync(ms) {
  Atomics.wait(new Int32Array(new SharedArrayBuffer(4)), 0, 0, ms);
}

function pidAlive(n) {
  try {
    process.kill(n, 0);
    return true;
  } catch (err) {
    return err && err.code === "EPERM";
  }
}

function sameFile(a, b) {
  try {
    const sa = fs.statSync(a, { bigint: true });
    const sb = fs.statSync(b, { bigint: true });
    return sa.dev === sb.dev && sa.ino === sb.ino;
  } catch {
    return false;
  }
}

// 旧路径已经不存在则无需等待
if (!fs.existsSync(oldPath)) process.exit(0);

while (pidAlive(pid)) {
  sleepSync(1000);
}

if (!fs.existsSync(oldPath) || !fs.existsSync(newPath)) process.exit(0);
if (!sameFile(oldPath, newPath)) process.exit(0);

try {
  fs.unlinkSync(oldPath);
} catch {
  process.exit(0);
}

// 清理空的旧 cwd 目录（例如 sessions/--E--old-project--）
if (oldDir && normKey(oldDir) !== normKey(path.dirname(newPath))) {
  try {
    if (fs.readdirSync(oldDir).length === 0) fs.rmdirSync(oldDir);
  } catch {
    // 非空/已删除不影响结果
  }
}
process.exit(0);
