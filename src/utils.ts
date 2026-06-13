/**
 * Shared utilities: Bun-native process spawning, concurrency pool,
 * byte formatting, and asset-path resolution (works in both `bun run`
 * and `bun build --compile` modes).
 */

import { join, dirname, relative, sep } from "node:path";
import { existsSync, readdirSync, statSync, mkdirSync, writeFileSync, readFileSync } from "node:fs";

export interface RunResult {
  code: number;
  stdout: string;
  stderr: string;
}

export interface RunOptions {
  cwd?: string;
  env?: Record<string, string | undefined>;
  timeoutMs?: number;
  /** When set, reject on non-zero exit (default: false, resolve with code). */
  rejectOnError?: boolean;
  stdin?: string;
}

/**
 * Spawn a binary, capture stdout/stderr, and resolve on exit.
 * Built on Bun.spawn — no node:child_process / promisify needed.
 */
export async function runBin(bin: string, args: string[], opts: RunOptions = {}): Promise<RunResult> {
  const proc = Bun.spawn({
    cmd: [bin, ...args],
    cwd: opts.cwd,
    env: opts.env as Record<string, string>,
    stdout: "pipe",
    stderr: "pipe",
    stdin: opts.stdin !== undefined ? "pipe" : undefined,
  });

  if (opts.stdin !== undefined && proc.stdin) {
    proc.stdin.write(opts.stdin);
    await proc.stdin.end();
  }

  let timer: ReturnType<typeof setTimeout> | undefined;
  const exited = new Promise<number>((resolve) => {
    if (opts.timeoutMs) {
      timer = setTimeout(() => {
        try { proc.kill(); } catch { /* already exited */ }
      }, opts.timeoutMs);
    }
    proc.exited.then(resolve, () => resolve(-1));
  });

  const [stdout, stderr, code] = await Promise.all([
    new Response(proc.stdout).text(),
    new Response(proc.stderr).text(),
    exited,
  ]);
  if (timer) clearTimeout(timer);

  const result: RunResult = { code, stdout, stderr };
  if (opts.rejectOnError && code !== 0) {
    throw new Error(stderr.trim() || stdout.trim() || `${bin} exited with code ${code}`);
  }
  return result;
}

/**
 * Spawn a binary and stream stdout+stderr line-by-line to `onLine`.
 * Used for long-running tools (mvn, pip) so the UI can show live logs.
 * Resolves with the exit code.
 */
export async function streamCommand(
  bin: string,
  args: string[],
  opts: { cwd?: string; env?: Record<string, string | undefined>; timeoutMs?: number; onLine?: (line: string) => void } = {},
): Promise<{ code: number }> {
  const proc = Bun.spawn({
    cmd: [bin, ...args],
    cwd: opts.cwd,
    env: opts.env as Record<string, string>,
    stdout: "pipe",
    stderr: "pipe",
  });

  let timer: ReturnType<typeof setTimeout> | undefined;
  if (opts.timeoutMs) {
    timer = setTimeout(() => {
      try { proc.kill(); } catch { /* ignore */ }
    }, opts.timeoutMs);
  }

  await Promise.all([
    readLines(proc.stdout as ReadableStream<Uint8Array>, opts.onLine),
    readLines(proc.stderr as ReadableStream<Uint8Array>, opts.onLine),
  ]);
  const code = await proc.exited.catch(() => -1);
  if (timer) clearTimeout(timer);
  return { code };
}

async function readLines(stream: ReadableStream<Uint8Array>, onLine?: (line: string) => void): Promise<void> {
  if (!onLine) {
    // Drain the stream.
    await stream.cancel().catch(() => {});
    return;
  }
  const reader = stream.getReader();
  const decoder = new TextDecoder();
  let buf = "";
  while (true) {
    const { done, value } = await reader.read();
    if (done) break;
    buf += decoder.decode(value, { stream: true });
    let idx: number;
    while ((idx = buf.indexOf("\n")) >= 0) {
      const line = buf.slice(0, idx).replace(/\r$/, "");
      buf = buf.slice(idx + 1);
      if (line.trim()) onLine(line);
    }
  }
  if (buf.trim()) onLine(buf);
}

/**
 * Run async tasks with a concurrency limit. Mirrors the desync helper so
 * download/upload engines stay simple.
 */
export async function pool<T, R>(
  items: T[],
  concurrency: number,
  worker: (item: T, index: number) => Promise<R>,
): Promise<R[]> {
  const results: R[] = new Array(items.length);
  let next = 0;
  const runners = Array.from({ length: Math.min(concurrency, items.length) }, async () => {
    while (true) {
      const idx = next++;
      if (idx >= items.length) break;
      results[idx] = await worker(items[idx], idx);
    }
  });
  await Promise.all(runners);
  return results;
}

export function formatBytes(bytes: number): string {
  if (!bytes || bytes < 0) return "0 B";
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  if (bytes < 1024 * 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
  return `${(bytes / (1024 * 1024 * 1024)).toFixed(1)} GB`;
}

/**
 * Resolve the project root that holds `ak/` and `public/`.
 * - Source mode (`bun run`): two parents up from this file (src/utils.ts → root).
 * - Compiled mode (`bun build --compile`): directory of the executable.
 */
export function projectRoot(): string {
  // import.meta.dir works in both modes in Bun.
  const here = import.meta.dir; // .../src
  const root = join(here, "..");
  if (existsSync(join(root, "ak")) || existsSync(join(root, "public"))) return root;
  // Compiled binary: assets live next to the executable.
  return dirname(process.execPath || process.cwd());
}

export function bundledAkPath(): string | null {
  const root = projectRoot();
  const candidates = [
    process.env.DEPSYNC_AK_PATH,
    join(root, "ak", process.platform === "win32" ? "ak.exe" : "ak"),
    join(root, "ak", "ak.exe"),
    join(root, "ak", "ak"),
  ];
  for (const c of candidates) {
    if (c && existsSync(c)) return c;
  }
  return null;
}

/** Recursively collect files under root whose extension matches. Returns repo-relative paths. */
export function scanDir(rootDir: string, extensions: string[]): { absPath: string; relPath: string; dirPath: string; fileName: string; size: number }[] {
  const extSet = new Set(extensions.map((e) => (e.startsWith(".") ? e : "." + e).toLowerCase()));
  const out: { absPath: string; relPath: string; dirPath: string; fileName: string; size: number }[] = [];
  const walk = (dir: string): void => {
    let entries: ReturnType<typeof readdirSync>;
    try {
      entries = readdirSync(dir, { withFileTypes: true });
    } catch {
      return;
    }
    for (const entry of entries) {
      if (entry.name.startsWith(".ak-tmp")) continue;
      const full = join(dir, entry.name);
      if (entry.isDirectory()) {
        walk(full);
      } else if (entry.isFile()) {
        const ext = extnameLower(entry.name);
        if (extSet.size > 0 && !extSet.has(ext)) continue;
        const rel = relativePosix(rootDir, full);
        const idx = rel.lastIndexOf("/");
        out.push({
          absPath: full,
          relPath: rel,
          dirPath: idx >= 0 ? rel.slice(0, idx + 1) : "",
          fileName: entry.name,
          size: statSync(full).size,
        });
      }
    }
  };
  walk(rootDir);
  return out;
}

function extnameLower(name: string): string {
  const dot = name.lastIndexOf(".");
  return dot >= 0 ? name.slice(dot).toLowerCase() : "";
}

function relativePosix(from: string, to: string): string {
  // node:path relative + normalize Windows backslashes to forward slashes.
  return relative(from, to).split(sep).join("/");
}

export { join, existsSync, readdirSync, statSync, mkdirSync, writeFileSync, readFileSync };
