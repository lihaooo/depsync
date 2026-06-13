/**
 * Maven engine.
 *
 * Download: run the MACHINE'S OWN `mvn dependency:go-offline` against the
 * pom.xml, directing everything into a fresh local repository dir
 * (-Dmaven.repo.local). This populates a proper groupId/artifactId/version
 * tree that can be re-published as-is.
 *
 * Upload: walk the local repo and `ak artifact push` each artifact, passing
 * the repo-relative directory via --path so the GAV layout is preserved.
 */

import { existsSync, mkdirSync } from "node:fs";
import { join } from "node:path";
import { pool, scanDir, streamCommand } from "./utils.js";
import { makeConfig, push as akPush } from "./akbin.js";
import type { ScanFile, UploadResult } from "./types.js";

const DEFAULT_EXTENSIONS = [".jar", ".war", ".ear", ".pom", ".xml", ".sha1", ".md5", ".sha256", ".sha512"];

export interface DownloadMavenOptions {
  /** Directory containing pom.xml, or a path to the pom itself. */
  pomPath: string;
  /** Target local-repository directory to populate. */
  outputDir: string;
  mvnBin: string;
  /** Optional extra Maven goals beyond go-offline (e.g. ["dependency:resolve"]). */
  goals?: string[];
  onLog?: (line: string) => void;
}

export interface DownloadMavenResult {
  code: number;
  outputDir: string;
  artifacts: ScanFile[];
  error?: string;
}

/** Resolve a pom path from either a directory or a file. */
export function resolvePom(input: string): string {
  if (input.toLowerCase().endsWith(".xml")) return input;
  return join(input, "pom.xml");
}

export async function downloadMaven(opts: DownloadMavenOptions): Promise<DownloadMavenResult> {
  if (!existsSync(opts.outputDir)) mkdirSync(opts.outputDir, { recursive: true });
  const pom = resolvePom(opts.pomPath);

  const goals = opts.goals && opts.goals.length > 0 ? opts.goals : ["dependency:go-offline"];
  const args = ["-f", pom, `-Dmaven.repo.local=${opts.outputDir}`, ...goals, "--no-transfer-progress"];

  const { code } = await streamCommand(opts.mvnBin, args, {
    onLine: (line) => opts.onLog?.(line),
    timeoutMs: 30 * 60 * 1000,
  });

  const artifacts = scanDir(opts.outputDir, DEFAULT_EXTENSIONS);
  const result: DownloadMavenResult = { code, outputDir: opts.outputDir, artifacts };
  if (code !== 0) {
    result.error = `mvn exited with code ${code}. If go-offline fails to resolve a plugin, try re-running or removing the offending plugin from the build.`;
  }
  return result;
}

/* --------------------------------- upload ---------------------------------- */

export interface UploadMavenOptions {
  dir: string;
  akUrl: string;
  repo: string;
  token: string;
  extensions?: string[];
  concurrency?: number;
  onProgress?: (r: UploadResult) => void;
}

export interface UploadMavenResult {
  files: ScanFile[];
  results: UploadResult[];
}

export async function uploadMaven(opts: UploadMavenOptions): Promise<UploadMavenResult> {
  const files = scanDir(opts.dir, opts.extensions ?? DEFAULT_EXTENSIONS);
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
