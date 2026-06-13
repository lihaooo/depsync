/**
 * Shared type definitions for DepSync.
 */

export interface PackageInfo {
  name: string;
  version: string;
}

export interface ScanFile {
  absPath: string;
  relPath: string;
  /** Directory portion of the repo-relative path (trailing slash). For ak push --path. */
  dirPath: string;
  fileName: string;
  size: number;
}

export interface UploadResult {
  file: string;
  size: number;
  success: boolean;
  skipped: boolean;
  error?: string;
}

export interface PushOptions {
  repo: string;
  filePath: string;
  /** Repo-relative directory to place the file under. */
  dirPath?: string;
  configDir: string;
  token: string;
}

export interface PushResult {
  success: boolean;
  skipped: boolean;
  error?: string;
}

export interface ToolStatus {
  id: string;
  name: string;
  /** Whether the executable was found on PATH. */
  found: boolean;
  /** Resolved path, if found. */
  path: string | null;
  /** Human-readable purpose. */
  purpose: string;
  /** Official download page for when the tool is missing. */
  downloadUrl: string;
  /** Optional detected version string. */
  version?: string;
}

export type Ecosystem = "npm" | "maven" | "pypi";

/** A single buffered SSE event for a job. */
export interface JobEvent {
  type: string;
  data: unknown;
}

/** Final aggregate counts for a download/upload job. */
export interface JobSummary {
  ok: number;
  skipped: number;
  failed: number;
  total: number;
}

/** An in-memory background job streaming progress to clients. */
export interface Job {
  id: string;
  title: string;
  events: JobEvent[];
  subscribers: Set<Subscriber>;
  done: boolean;
  startedAt: number;
  /** Last emitted summary (authoritative final counts), replayed in `done`. */
  summary?: JobSummary;
}

/** Minimal write/close interface so jobs can fan events to many SSE streams. */
export interface Subscriber {
  write: (frame: string) => void;
  close: () => void;
}

/** Persisted user configuration (AK connection + remembered dirs). */
export interface DepSyncConfig {
  akUrl: string;
  token: string;
  repos: string[];
  lastNpmRegistry: string;
  lastNpmOutDir: string;
  lastMavenPomDir: string;
  lastMavenOutDir: string;
  lastPipReq: string;
  lastPipOutDir: string;
  port: number;
}
