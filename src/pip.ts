/**
 * Python (PyPI) engine.
 *
 * Download: run the MACHINE'S OWN `pip download -r requirements.txt -d <dir>`
 * to collect wheels/sdists for the current platform.
 *
 * Upload: `ak artifact push` each artifact into the PyPI-format repo.
 */

import { existsSync, mkdirSync } from "node:fs";
import { pool, scanDir, streamCommand } from "./utils.js";
import { makeConfig, push as akPush } from "./akbin.js";
import type { ScanFile, UploadResult } from "./types.js";

const DEFAULT_EXTENSIONS = [".whl", ".tar.gz", ".zip", ".egg", ".tar.bz2"];

export interface DownloadPipOptions {
  requirementsPath: string;
  outputDir: string;
  pipBin: string;
  /** Extra index URL for private/internet mirrors. */
  indexUrl?: string;
  onLog?: (line: string) => void;
}

export interface DownloadPipResult {
  code: number;
  artifacts: ScanFile[];
  error?: string;
}

export async function downloadPip(opts: DownloadPipOptions): Promise<DownloadPipResult> {
  if (!existsSync(opts.outputDir)) mkdirSync(opts.outputDir, { recursive: true });

  const args = ["download", "-r", opts.requirementsPath, "-d", opts.outputDir];
  if (opts.indexUrl) args.push("--index-url", opts.indexUrl);

  const { code } = await streamCommand(opts.pipBin, args, {
    onLine: (line) => opts.onLog?.(line),
    timeoutMs: 30 * 60 * 1000,
  });

  const artifacts = scanDir(opts.outputDir, DEFAULT_EXTENSIONS);
  const result: DownloadPipResult = { code, artifacts };
  if (code !== 0) result.error = `pip exited with code ${code}`;
  return result;
}

/* --------------------------------- upload ---------------------------------- */

export interface UploadPipOptions {
  dir: string;
  akUrl: string;
  repo: string;
  token: string;
  concurrency?: number;
  onProgress?: (r: UploadResult) => void;
}

export interface UploadPipResult {
  files: ScanFile[];
  results: UploadResult[];
}

export async function uploadPip(opts: UploadPipOptions): Promise<UploadPipResult> {
  const files = scanDir(opts.dir, DEFAULT_EXTENSIONS);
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
