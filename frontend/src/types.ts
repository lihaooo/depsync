import type { LucideIcon } from "lucide-react";

export interface PackageInfo {
  name: string;
  version: string;
}

export interface ToolStatus {
  id: string;
  name: string;
  found: boolean;
  path: string | null;
  purpose: string;
  downloadUrl: string;
  version?: string;
}

export interface RepoInfo {
  key: string;
  name?: string;
  pkg_format?: string;
  repo_type?: string;
}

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

export interface QuickPaths {
  home: string;
  desktop: string;
  downloads: string;
  project: string;
}

export interface FsEntry {
  name: string;
  path: string;
  isDir: boolean;
  size: number;
}
export interface BrowseResult {
  cwd: string;
  entries: FsEntry[];
  parent: string | null;
  isDriveRoot: boolean;
  error?: string;
}

/* ---------- ecosystem registry field descriptors ---------- */
export type FieldType = "dropzone" | "dir" | "file" | "text" | "number" | "repo" | "seg" | "combobox";

export interface PresetOption {
  label: string;
  value: string;
}

export interface FieldDef {
  key?: string;
  type: FieldType;
  label: string;
  storeKey?: string; // dropzone: where parsed result is stored
  parse?: "lockfile" | "pylock";
  sub?: string;
  hint?: string;
  mono?: boolean;
  default?: string | number;
  placeholder?: string;
  options?: [string, string][]; // seg
  presets?: PresetOption[]; // combobox
  scan?: boolean; // dir: show a "scan" button
  /** dir: auto-fill a default staging path under the user's Downloads dir. */
  autoOutput?: boolean;
}

export interface FlowDef {
  endpoint: string;
  title: string;
  desc: string;
  badge?: string;
  fields: FieldDef[];
}

export interface Ecosystem {
  id: string;
  name: string;
  fullName: string;
  format: string;
  accent: string; // hex e.g. "#cb3837"
  status: "live" | "soon";
  tools: string[];
  /** When true, the ecosystem is "ready" if ANY tool is present (e.g. uv OR pip). */
  requireAny?: boolean;
  icon: LucideIcon;
  plan?: string;
  scan?: { endpoint: string; key: string; file: string };
  download?: FlowDef;
  upload?: FlowDef;
}
