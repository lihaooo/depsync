/**
 * Locate and invoke the bundled ak.exe (Artifact Keeper CLI).
 *
 * Resolution order:
 *   1. DEPSYNC_AK_PATH / DESYNC_AK_PATH env var (dev override)
 *   2. ./ak/ak.exe (or ./ak/ak) relative to the project root
 *   3. `ak` on PATH
 */

import { mkdtempSync, writeFileSync, rmSync } from "node:fs";
import { join } from "node:path";
import { tmpdir } from "node:os";
import type { PushOptions, PushResult } from "./types.js";
import { bundledAkPath, runBin } from "./utils.js";

const AK_PATH = bundledAkPath() ?? "ak";

export function akPath(): string {
  return AK_PATH;
}

/**
 * Create a temp config dir + config.toml for ak pointing at akUrl.
 * Returns { dir, cleanup }.
 */
export function makeConfig(akUrl: string): { dir: string; cleanup: () => void } {
  const dir = mkdtempSync(join(tmpdir(), "depsync-ak-config-"));
  const config = `default_instance = "depsync"
[instances.depsync]
url = "${akUrl}"
api_version = "v1"
`;
  writeFileSync(join(dir, "config.toml"), config, "utf8");
  const cleanup = () => {
    try {
      rmSync(dir, { recursive: true, force: true });
    } catch {
      /* ignore */
    }
  };
  return { dir, cleanup };
}

function akEnv(configDir: string, token: string): Record<string, string | undefined> {
  return {
    ...process.env,
    AK_CONFIG_DIR: configDir,
    AK_TOKEN: token,
    AK_NO_INPUT: "true",
    AK_FORMAT: "quiet",
  };
}

/** Build the env block for ad-hoc ak calls (repo list, connection test). */
export function akEnvFor(configDir: string, token: string) {
  return akEnv(configDir, token);
}

/**
 * Invoke `ak artifact push` for a single file.
 * Already-uploaded artifacts are reported as skipped, not errors.
 */
export async function push({ repo, filePath, dirPath, configDir, token }: PushOptions): Promise<PushResult> {
  const args = ["artifact", "push", repo, filePath, "--quiet"];
  if (dirPath) args.push("--path", dirPath);

  try {
    await runBin(AK_PATH, args, {
      env: akEnv(configDir, token),
      timeoutMs: 5 * 60 * 1000,
    });
    return { success: true, skipped: false };
  } catch (err) {
    const msg = err instanceof Error ? err.message : String(err);
    if (/(EPUBLISHCONFLICT|403|already exists|Conflict|409)/i.test(msg)) {
      return { success: true, skipped: true };
    }
    return { success: false, skipped: false, error: msg.trim() };
  }
}

export interface RepoInfo {
  key: string;
  name?: string;
  pkg_format?: string;
  repo_type?: string;
}

/**
 * List repositories on the AK instance as JSON. Used to populate the repo
 * dropdown and to verify the connection.
 */
export async function listRepos(akUrl: string, token: string): Promise<RepoInfo[]> {
  const { dir, cleanup } = makeConfig(akUrl);
  try {
    const r = await runBin(AK_PATH, ["repo", "list", "--format", "json"], {
      env: akEnv(dir, token),
      timeoutMs: 30000,
    });
    if (r.code !== 0) {
      throw new Error(r.stderr.trim() || r.stdout.trim() || `ak repo list failed (code ${r.code})`);
    }
    return parseRepoJson(r.stdout);
  } finally {
    cleanup();
  }
}

function parseRepoJson(stdout: string): RepoInfo[] {
  const text = stdout.trim();
  if (!text) return [];
  try {
    const parsed = JSON.parse(text);
    if (Array.isArray(parsed)) return normalize(parsed);
    // Some CLIs wrap the list under a key.
    if (parsed && typeof parsed === "object") {
      const arr = (parsed as { items?: unknown[]; repos?: unknown[]; data?: unknown[] }).items
        ?? (parsed as { repos?: unknown[] }).repos
        ?? (parsed as { data?: unknown[] }).data;
      if (Array.isArray(arr)) return normalize(arr);
      // Single object → single repo.
      return normalize([parsed]);
    }
    return [];
  } catch {
    return [];
  }
}

function normalize(arr: unknown[]): RepoInfo[] {
  return arr
    .map((r) => r as Record<string, unknown>)
    .filter(Boolean)
    .map((r) => ({
      key: String(r.key ?? r.name ?? r.repo_key ?? r.id ?? "").trim(),
      name: r.label != null ? String(r.label) : r.display_name != null ? String(r.display_name) : undefined,
      pkg_format: r.pkg_format != null ? String(r.pkg_format) : r.format != null ? String(r.format) : undefined,
      repo_type: r.repo_type != null ? String(r.repo_type) : r.type != null ? String(r.type) : undefined,
    }))
    .filter((r) => r.key);
}

/**
 * Verify the URL + token work. Returns the repo list on success, throws on failure.
 */
export async function testConnection(akUrl: string, token: string): Promise<{ ok: true; repos: RepoInfo[] }> {
  const repos = await listRepos(akUrl, token);
  return { ok: true, repos };
}
