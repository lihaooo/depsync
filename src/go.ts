/**
 * Go module engine.
 *
 * Download: run the MACHINE'S OWN `go mod download` inside the project dir
 * (go.mod + go.sum), directing the module cache into the output dir with a
 * chosen GOPROXY. This populates the proxy-protocol tree at
 * `<output>/cache/download/<module>/@v/<version>.{info,mod,zip}` — exactly what
 * a Go proxy (and Artifact Keeper's go repo) serves.
 *
 * Upload: `ak artifact push --path` each .info/.mod/.zip under the cache tree,
 * preserving the `<module>/@v/<version>` layout.
 */

import { existsSync, mkdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { pool, scanDir, streamCommand } from "./utils.js";
import { makeConfig, push as akPush } from "./akbin.js";
import type { ScanFile, UploadResult } from "./types.js";

const GO_PROXY_EXTS = [".info", ".mod", ".zip"]; // canonical module-proxy files (skip .lock/.ziphash)

export interface DownloadGoOptions {
  /** Project directory containing go.mod (and go.sum). */
  projectDir: string;
  /** Module-cache output dir; the proxy tree lands in `<output>/cache/download`. */
  outputDir: string;
  goproxy?: string;
  goBin: string;
  /** Download the entire module graph (`go mod download all`) instead of the build list. */
  all?: boolean;
  onLog?: (line: string) => void;
}

export interface DownloadGoResult {
  code: number;
  cacheDir: string;
  artifacts: ScanFile[];
  error?: string;
}

export async function downloadGo(opts: DownloadGoOptions): Promise<DownloadGoResult> {
  if (!existsSync(opts.outputDir)) mkdirSync(opts.outputDir, { recursive: true });

  const env = {
    ...process.env,
    GOMODCACHE: opts.outputDir,
    GOPROXY: opts.goproxy || process.env.GOPROXY || "https://proxy.golang.org,direct",
    GO111MODULE: "on",
  };
  const args = ["mod", "download"];
  if (opts.all) args.push("all");

  const { code } = await streamCommand(opts.goBin, args, {
    cwd: opts.projectDir,
    env,
    onLine: (line) => opts.onLog?.(line),
    timeoutMs: 30 * 60 * 1000,
  });

  const cacheDir = join(opts.outputDir, "cache", "download");
  const artifacts = existsSync(cacheDir) ? scanDir(cacheDir, GO_PROXY_EXTS) : [];
  const result: DownloadGoResult = { code, cacheDir, artifacts };
  if (code !== 0) result.error = `go mod download exited with code ${code}`;
  return result;
}

/** Resolve a go.mod path from a directory (or a path already ending in go.mod). */
export function resolveGomod(input: string): string {
  return input.toLowerCase().endsWith("go.mod") ? input : join(input, "go.mod");
}

/** Rough count of direct `require` entries in a go.mod (for preview). */
export function countGoRequires(gomodPath: string): number {
  try {
    const text = readFileSync(gomodPath, "utf8");
    // Matches `<module-path> <semver>` — covers both single-line `require X vY`
    // and indented entries inside a `require ( ... )` block.
    const matches = text.match(/[\w.-]+(?:\/[\w.-]+)+\s+v\d+\.\d+\.\d+/g);
    return matches ? matches.length : 0;
  } catch {
    return 0;
  }
}

/* --------------------------------- upload --------------------------------- */

/** Resolve the proxy tree root: descend into `cache/download` if present. */
export function goCacheRoot(dir: string): string {
  const nested = join(dir, "cache", "download");
  return existsSync(nested) ? nested : dir;
}

export interface UploadGoOptions {
  /** Download output dir (the server auto-descends into `cache/download`). */
  dir: string;
  akUrl: string;
  repo: string;
  token: string;
  concurrency?: number;
  onProgress?: (r: UploadResult) => void;
}

export interface UploadGoResult {
  files: ScanFile[];
  results: UploadResult[];
}

export async function uploadGo(opts: UploadGoOptions): Promise<UploadGoResult> {
  const root = goCacheRoot(opts.dir);
  const files = scanDir(root, GO_PROXY_EXTS);
  if (files.length === 0) return { files, results: [] };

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
