/**
 * Persistent user configuration (AK connection + remembered directories).
 * Stored as JSON next to the project root so it survives restarts.
 */

import { existsSync, readFileSync, writeFileSync, mkdirSync } from "node:fs";
import { join } from "node:path";
import { projectRoot } from "./utils.js";
import type { DepSyncConfig } from "./types.js";

const CONFIG_PATH = join(projectRoot(), "depsync.config.json");

export const DEFAULT_CONFIG: DepSyncConfig = {
  akUrl: "",
  token: "",
  repos: [],
  lastNpmRegistry: "https://registry.npmjs.org",
  lastNpmOutDir: "",
  lastMavenPomDir: "",
  lastMavenOutDir: "",
  lastPipReq: "",
  lastPipOutDir: "",
  port: 18080,
};

export function loadConfig(): DepSyncConfig {
  try {
    if (!existsSync(CONFIG_PATH)) return { ...DEFAULT_CONFIG };
    const raw = JSON.parse(readFileSync(CONFIG_PATH, "utf8"));
    return { ...DEFAULT_CONFIG, ...raw };
  } catch {
    return { ...DEFAULT_CONFIG };
  }
}

export function saveConfig(patch: Partial<DepSyncConfig>): DepSyncConfig {
  const merged = { ...loadConfig(), ...patch };
  try {
    const dir = projectRoot();
    if (!existsSync(dir)) mkdirSync(dir, { recursive: true });
    writeFileSync(CONFIG_PATH, JSON.stringify(merged, null, 2), "utf8");
  } catch {
    /* best-effort persistence */
  }
  return merged;
}
