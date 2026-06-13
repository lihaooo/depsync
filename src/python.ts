/**
 * Python dependency engine (pip + uv).
 *
 * Accepts three manifest formats via drag-and-drop, normalises to a requirements
 * text, then runs `pip download` to fetch wheels/sdists:
 *   - requirements.txt  → used as-is
 *   - uv.lock           → JSON; every registry package becomes `name==version`
 *   - pyproject.toml    → resolved with `uv pip compile` (needs uv)
 *
 * Note: `uv` has NO `uv pip download` subcommand, so when only uv is present we
 * provision pip via `uv venv --seed` and run `<venv>/python -m pip download`.
 * Zero dependencies: uv.lock is JSON, pyproject is compiled by uv itself.
 */

import { existsSync, mkdirSync, mkdtempSync, writeFileSync, rmSync } from "node:fs";
import { join } from "node:path";
import { tmpdir } from "node:os";
import { runBin, streamCommand } from "./utils.js";

export type PyFormat = "uv-lock" | "requirements" | "pyproject" | "unknown";

export interface PyPackage {
  name: string;
  version: string;
}

export type Downloader =
  | { kind: "pip"; bin: string; label: string }
  | { kind: "python"; bin: string; label: string }
  | { kind: "uv"; uvBin: string; label: string };

/** Pick the best wheel downloader: direct pip → python -m pip → uv (seeded venv). */
export function resolveDownloader(): Downloader {
  const pip = Bun.which("pip") || Bun.which("pip3");
  if (pip) return { kind: "pip", bin: pip, label: "pip" };
  const py = Bun.which("python") || Bun.which("python3");
  if (py) return { kind: "python", bin: py, label: "pip (python -m)" };
  const uv = Bun.which("uv");
  if (uv) return { kind: "uv", uvBin: uv, label: "uv (seeded venv)" };
  throw new Error("uv / pip / python 均未找到，请安装其一（推荐 uv：https://docs.astral.sh/uv/getting-started/installation/）");
}

/** Detect the manifest format from content (filename optional hint). */
export function detectPythonFormat(filename: string | undefined, content: string): PyFormat {
  const name = (filename || "").toLowerCase();
  const text = content.trim();
  if (name.endsWith(".lock") || name.includes("uv.lock")) {
    if (looksLikeUvLock(text)) return "uv-lock";
  }
  if (name.endsWith(".toml") || name.includes("pyproject")) return "pyproject";
  if (name.endsWith(".txt") || name.includes("requirements")) return "requirements";
  if (looksLikeUvLock(text)) return "uv-lock";
  if (/^\s*\[(project|tool\.[\w.-]+|build-system)\]/m.test(text)) return "pyproject";
  return "requirements";
}

function looksLikeUvLock(text: string): boolean {
  if (!text.startsWith("{")) return false;
  try {
    const j = JSON.parse(text);
    return !!j && typeof j === "object" && Array.isArray((j as { packages?: unknown }).packages);
  } catch {
    return false;
  }
}

/** Parse uv.lock into {name, version}, skipping local/workspace packages. */
export function parseUvLock(content: string): PyPackage[] {
  let j: { packages?: Array<{ name?: string; version?: string; source?: Record<string, unknown> }> };
  try {
    j = JSON.parse(content);
  } catch {
    return [];
  }
  const out: PyPackage[] = [];
  for (const p of j.packages || []) {
    if (!p.name || !p.version) continue;
    const src = p.source || {};
    if (src.virtual || src.editable || src.directory || src.git || src.path) continue;
    out.push({ name: p.name, version: p.version });
  }
  return out;
}

/** Count non-comment requirement lines. */
export function countRequirements(content: string): number {
  return content
    .split(/\r?\n/)
    .map((l) => l.trim())
    .filter((l) => l && !l.startsWith("#") && !l.startsWith("-")).length;
}

/** Resolve the manifest to a requirements text. pyproject needs uv to compile. */
async function resolveRequirements(format: PyFormat, content: string, indexUrl: string | undefined): Promise<{ text: string; count: number }> {
  if (format === "requirements") return { text: content, count: countRequirements(content) };
  if (format === "uv-lock") {
    const pkgs = parseUvLock(content);
    return { text: pkgs.map((p) => `${p.name}==${p.version}`).join("\n") + "\n", count: pkgs.length };
  }
  // pyproject.toml — compile with uv.
  const uv = Bun.which("uv");
  if (!uv) throw new Error("解析 pyproject.toml 需要 uv（运行 `uv pip compile`）。请安装 uv 后重试。");
  const dir = mkdtempSync(join(tmpdir(), "depsync-pyproject-"));
  try {
    writeFileSync(join(dir, "pyproject.toml"), content, "utf8");
    const args = ["pip", "compile", join(dir, "pyproject.toml"), "--no-header"];
    if (indexUrl) args.push("--index-url", indexUrl);
    const r = await runBin(uv, args, { cwd: dir, timeoutMs: 5 * 60 * 1000 });
    if (r.code !== 0) throw new Error("uv pip compile 失败：" + (r.stderr || r.stdout).trim().slice(0, 300));
    return { text: r.stdout, count: countRequirements(r.stdout) };
  } finally {
    try { rmSync(dir, { recursive: true, force: true }); } catch { /* ignore */ }
  }
}

export interface DownloadPythonOptions {
  content: string;
  filename?: string;
  outputDir: string;
  downloader: Downloader;
  indexUrl?: string;
  onLog?: (line: string) => void;
}

export interface DownloadPythonResult {
  code: number;
  format: PyFormat;
  packageCount: number;
  error?: string;
}

export async function downloadPython(opts: DownloadPythonOptions): Promise<DownloadPythonResult> {
  if (!existsSync(opts.outputDir)) mkdirSync(opts.outputDir, { recursive: true });
  const format = detectPythonFormat(opts.filename, opts.content);
  const { text, count } = await resolveRequirements(format, opts.content, opts.indexUrl);

  const tmpDir = mkdtempSync(join(tmpdir(), "depsync-pip-"));
  const reqFile = join(tmpDir, "requirements.txt");
  writeFileSync(reqFile, text, "utf8");
  let venvDir: string | null = null;

  try {
    let bin: string;
    let args: string[];
    if (opts.downloader.kind === "uv") {
      // uv lacks `pip download`: seed a venv with pip, then use its python.
      venvDir = join(tmpdir(), `depsync-uvvenv-${Date.now()}-${Math.random().toString(36).slice(2, 6)}`);
      opts.onLog?.(`Provisioning pip via: uv venv --seed`);
      const v = await streamCommand(opts.downloader.uvBin, ["venv", "--seed", venvDir], { onLine: opts.onLog, timeoutMs: 120000 });
      if (v.code !== 0) throw new Error(`uv venv --seed 失败 (code ${v.code})`);
      bin = process.platform === "win32" ? join(venvDir, "Scripts", "python.exe") : join(venvDir, "bin", "python");
      args = ["-m", "pip", "download", "-r", reqFile, "-d", opts.outputDir];
    } else if (opts.downloader.kind === "python") {
      bin = opts.downloader.bin;
      args = ["-m", "pip", "download", "-r", reqFile, "-d", opts.outputDir];
    } else {
      bin = opts.downloader.bin;
      args = ["download", "-r", reqFile, "-d", opts.outputDir];
    }
    if (opts.indexUrl) args.push("--index-url", opts.indexUrl);

    opts.onLog?.(`$ ${bin} ${args.slice(0, 4).join(" ")} … → ${opts.outputDir}`);
    const { code } = await streamCommand(bin, args, { onLine: opts.onLog, timeoutMs: 30 * 60 * 1000 });
    const result: DownloadPythonResult = { code, format, packageCount: count };
    if (code !== 0) result.error = `pip download exited with code ${code}`;
    return result;
  } finally {
    try { rmSync(tmpDir, { recursive: true, force: true }); } catch { /* ignore */ }
    if (venvDir) try { rmSync(venvDir, { recursive: true, force: true }); } catch { /* ignore */ }
  }
}
