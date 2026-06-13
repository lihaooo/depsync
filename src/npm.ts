/**
 * npm engine.
 *
 * Download: parse package-lock.json, then download every dependency as a
 * tarball using the MACHINE'S OWN npm (`npm pack <spec> --pack-destination`).
 * This honours the locally configured registry, auth, and resolution rules
 * rather than reimplementing the registry protocol.
 *
 * Upload:
 *   - "publish" (recommended): `npm publish` to the AK npm registry endpoint
 *     so the package metadata (packument) is registered and the repo is
 *     usable by `npm install` internally.
 *   - "push": `ak artifact push` for environments where only file storage is
 *     wanted.
 */

import { readdirSync, statSync, existsSync, mkdtempSync, writeFileSync, rmSync, mkdirSync } from "node:fs";
import { extname, join, basename } from "node:path";
import { tmpdir } from "node:os";
import { pool, runBin, scanDir } from "./utils.js";
import { makeConfig, push as akPush } from "./akbin.js";
import type { PackageInfo, UploadResult, ScanFile } from "./types.js";

/* ----------------------------- lockfile parsing ---------------------------- */

interface LockfileContent {
  lockfileVersion?: number;
  packages?: Record<string, { version?: string; link?: boolean } | undefined>;
  dependencies?: Record<string, { version: string; dependencies?: LockfileContent["dependencies"] }>;
}

/** Parse package-lock.json (v1/v2/v3) into a deduped list of {name, version}. */
export function parseLockfile(content: string): PackageInfo[] {
  let raw: LockfileContent;
  try {
    raw = JSON.parse(content) as LockfileContent;
  } catch (e) {
    throw new Error("invalid package-lock.json: " + (e instanceof Error ? e.message : String(e)));
  }

  const seen = new Set<string>();
  const pkgs: PackageInfo[] = [];

  if (raw.packages && typeof raw.packages === "object") {
    for (const [pkgPath, info] of Object.entries(raw.packages)) {
      if (!info || typeof info !== "object") continue;
      if (!pkgPath) continue; // root package
      if (info.link) continue; // symlinked workspace
      let name = pkgPath.replace(/^node_modules\//, "");
      if (name.includes("/node_modules/")) continue; // nested under another pkg
      const version = info.version;
      if (!version) continue;
      // Drop an optional registry alias like "node:..." or "npm:..." specs.
      const cleanVersion = version.replace(/^(npm|file|link|git|github|workspace):/, "");
      const key = name + "@" + cleanVersion;
      if (!seen.has(key)) {
        seen.add(key);
        pkgs.push({ name, version: cleanVersion });
      }
    }
  }

  if (pkgs.length === 0 && raw.dependencies && typeof raw.dependencies === "object") {
    walkDepsV1(raw.dependencies, seen, pkgs);
  }

  return pkgs;
}

function walkDepsV1(
  deps: NonNullable<LockfileContent["dependencies"]>,
  seen: Set<string>,
  pkgs: PackageInfo[],
): void {
  for (const [name, info] of Object.entries(deps)) {
    if (!info || typeof info !== "object") continue;
    const version = info.version;
    if (!version) continue;
    const key = name + "@" + version;
    if (!seen.has(key)) {
      seen.add(key);
      pkgs.push({ name, version });
    }
    if (info.dependencies) walkDepsV1(info.dependencies, seen, pkgs);
  }
}

/** Local tarball filename: lodash@4.17.21 → lodash-4.17.21.tgz */
export function tgzFilename(name: string, version: string): string {
  const safe = name.replace(/@/g, "").replace(/\//g, "-");
  return `${safe}-${version}.tgz`;
}

/* -------------------------------- download --------------------------------- */

export interface DownloadNpmOptions {
  packages: PackageInfo[];
  outputDir: string;
  registry: string;
  npmBin: string;
  concurrency?: number;
  onLog?: (line: string) => void;
  onProgress?: (pkg: PackageInfo, result: { success: boolean; skipped: boolean; file?: string; error?: string }) => void;
}

export interface DownloadNpmResult {
  results: { name: string; version: string; success: boolean; skipped: boolean; file?: string; error?: string }[];
  ok: number;
  skipped: number;
  failed: number;
}

/** Download every package via the machine's npm. */
export async function downloadNpm(opts: DownloadNpmOptions): Promise<DownloadNpmResult> {
  if (!existsSync(opts.outputDir)) mkdirSync(opts.outputDir, { recursive: true });
  const concurrency = opts.concurrency ?? 6;

  const results = await pool(opts.packages, concurrency, async (pkg) => {
    const expected = tgzFilename(pkg.name, pkg.version);
    const expectedPath = join(opts.outputDir, expected);
    if (existsSync(expectedPath) && statSync(expectedPath).size > 0) {
      const r = { name: pkg.name, version: pkg.version, success: true, skipped: true, file: expected };
      opts.onProgress?.(pkg, r);
      return r;
    }

    const spec = `${pkg.name}@${pkg.version}`;
    const args = ["pack", spec, "--pack-destination", opts.outputDir];
    if (opts.registry) args.push("--registry", opts.registry);

    try {
      const r = await runBin(opts.npmBin, args, { timeoutMs: 5 * 60 * 1000 });
      const produced = parsePackOutput(r.stdout, expected);

      if (r.code !== 0 && !produced) {
        const err = (r.stderr || r.stdout).trim() || `npm pack failed (code ${r.code})`;
        const res = { name: pkg.name, version: pkg.version, success: false, skipped: false, error: err };
        opts.onProgress?.(pkg, res);
        return res;
      }

      const file = produced ?? expected;
      const fullPath = join(opts.outputDir, file);
      if (!existsSync(fullPath)) {
        const res = { name: pkg.name, version: pkg.version, success: false, skipped: false, error: "tarball not found after pack" };
        opts.onProgress?.(pkg, res);
        return res;
      }
      const res = { name: pkg.name, version: pkg.version, success: true, skipped: false, file };
      opts.onProgress?.(pkg, res);
      return res;
    } catch (err) {
      const msg = err instanceof Error ? err.message : String(err);
      const res = { name: pkg.name, version: pkg.version, success: false, skipped: false, error: msg };
      opts.onProgress?.(pkg, res);
      return res;
    }
  });

  const ok = results.filter((r) => r.success && !r.skipped).length;
  const skipped = results.filter((r) => r.skipped).length;
  const failed = results.filter((r) => !r.success).length;
  return { results, ok, skipped, failed };
}

/** Pick the produced .tgz name out of `npm pack` stdout, falling back to expected. */
function parsePackOutput(stdout: string, expected: string): string | null {
  const lines = stdout.split(/\r?\n/).map((l) => l.trim()).filter(Boolean);
  for (let i = lines.length - 1; i >= 0; i--) {
    const line = lines[i];
    // npm prints either a bare filename or an absolute path.
    const base = line.includes("/") || line.includes("\\") ? basename(line) : line;
    if (/\.tgz$/i.test(base)) return base;
  }
  return null;
}

/* --------------------------------- upload ---------------------------------- */

/** Recursively collect .tgz files. */
export function scanTgzDir(inputDir: string): ScanFile[] {
  return scanDir(inputDir, [".tgz"]);
}

export interface UploadNpmOptions {
  inputDir: string;
  akUrl: string;
  repo: string;
  token: string;
  method: "publish" | "push";
  npmBin?: string;
  concurrency?: number;
  onProgress?: (r: UploadResult) => void;
}

export interface UploadNpmResult {
  files: ScanFile[];
  results: UploadResult[];
}

export async function uploadNpm(opts: UploadNpmOptions): Promise<UploadNpmResult> {
  const files = scanTgzDir(opts.inputDir);
  if (files.length === 0) return { files, results: [] };

  if (opts.method === "publish") {
    return uploadViaPublish(files, opts);
  }
  return uploadViaPush(files, opts);
}

async function uploadViaPublish(files: ScanFile[], opts: UploadNpmOptions): Promise<UploadNpmResult> {
  const npmBin = opts.npmBin ?? "npm";
  const registryURL = `${opts.akUrl.replace(/\/$/, "")}/npm/${opts.repo}/`;
  const tmpDir = mkdtempSync(join(tmpdir(), "depsync-npm-"));
  const npmrcPath = join(tmpDir, ".npmrc");
  writeFileSync(npmrcPath, buildNpmrc(registryURL, opts.token), "utf8");

  try {
    const results = await pool(files, opts.concurrency ?? 4, async (f): Promise<UploadResult> => {
      const result: UploadResult = { file: f.fileName, size: f.size, success: false, skipped: false };
      try {
        const r = await runBin(npmBin, ["publish", f.absPath, "--registry", registryURL, "--provenance=false"], {
          cwd: tmpDir,
          env: { ...process.env, npm_config_userconfig: npmrcPath },
          timeoutMs: 120000,
        });
        const out = `${r.stderr}\n${r.stdout}`;
        if (r.code === 0) {
          result.success = true;
        } else if (/(EPUBLISHCONFLICT|403|already exists|previously published|cannot publish over)/i.test(out)) {
          result.success = true;
          result.skipped = true;
        } else {
          result.error = out.trim() || `npm publish failed (code ${r.code})`;
        }
      } catch (err) {
        const msg = err instanceof Error ? err.message : String(err);
        if (/(EPUBLISHCONFLICT|403|already exists|previously published)/i.test(msg)) {
          result.success = true;
          result.skipped = true;
        } else {
          result.error = msg.trim();
        }
      }
      opts.onProgress?.(result);
      return result;
    });
    return { files, results };
  } finally {
    try { rmSync(tmpDir, { recursive: true, force: true }); } catch { /* ignore */ }
  }
}

async function uploadViaPush(files: ScanFile[], opts: UploadNpmOptions): Promise<UploadNpmResult> {
  const { dir: configDir, cleanup } = makeConfig(opts.akUrl);
  try {
    const results = await pool(files, opts.concurrency ?? 4, async (f): Promise<UploadResult> => {
      const r = await akPush({ repo: opts.repo, filePath: f.absPath, dirPath: f.dirPath || undefined, configDir, token: opts.token });
      const result: UploadResult = { file: f.relPath, size: f.size, success: r.success, skipped: r.skipped, error: r.error };
      opts.onProgress?.(result);
      return result;
    });
    return { files, results };
  } finally {
    cleanup();
  }
}

function buildNpmrc(registryURL: string, token: string): string {
  const host = registryURL.replace(/^https?:\/\//, "").replace(/\/$/, "");
  return `registry=${registryURL}\n//${host}/:_authToken=${token}\n`;
}

/** Best-effort helper used by the UI to compute size of a directory of tarballs. */
export function tgzDirSize(dir: string): number {
  let total = 0;
  try {
    const walk = (d: string) => {
      for (const e of readdirSync(d, { withFileTypes: true })) {
        const full = join(d, e.name);
        if (e.isDirectory()) walk(full);
        else if (e.isFile() && extname(e.name).toLowerCase() === ".tgz") total += statSync(full).size;
      }
    };
    walk(dir);
  } catch { /* ignore */ }
  return total;
}
