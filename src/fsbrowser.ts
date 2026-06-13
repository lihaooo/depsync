/**
 * Server-side directory browser for the UI folder picker.
 * On Windows, an empty/root request lists available drives.
 */

import { readdirSync, statSync, existsSync } from "node:fs";
import { join, dirname } from "node:path";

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
  /** true when cwd is the (Windows) drive root — parent jumps back to drive list. */
  isDriveRoot: boolean;
}

function listWindowsDrives(): string[] {
  const drives: string[] = [];
  for (let code = 65; code <= 90; code++) {
    const letter = String.fromCharCode(code);
    const root = `${letter}:\\`;
    if (existsSync(root)) drives.push(root);
  }
  return drives;
}

function parentOf(p: string): string | null {
  const parent = dirname(p);
  if (parent === p) return null;
  return parent;
}

export function browse(input: string | undefined | null): BrowseResult {
  let dir = (input ?? "").trim();

  // Empty request → list drives (Windows) or root (Unix).
  if (!dir || dir === "/" || dir === "\\") {
    if (process.platform === "win32") {
      const drives = listWindowsDrives();
      return {
        cwd: "",
        entries: drives.map((d) => ({ name: d, path: d, isDir: true, size: 0 })),
        parent: null,
        isDriveRoot: true,
      };
    }
    dir = "/";
  }

  if (!existsSync(dir)) {
    // If the user typed a partial path, try its parent.
    const parent = parentOf(dir);
    if (parent && existsSync(parent) && statSync(parent).isDirectory()) {
      dir = parent;
    } else {
      throw new Error(`Path not found: ${dir}`);
    }
  }

  let cwd = dir;
  if (!statSync(cwd).isDirectory()) cwd = dirname(cwd);

  const entries: FsEntry[] = [];
  for (const entry of readdirSync(cwd, { withFileTypes: true })) {
    if (entry.isBlockDevice() || entry.isCharacterDevice()) continue;
    const full = join(cwd, entry.name);
    const isDir = entry.isDirectory();
    let size = 0;
    if (!isDir) {
      try { size = statSync(full).size; } catch { /* ignore */ }
    }
    entries.push({ name: entry.name, path: full, isDir, size });
  }
  entries.sort((a, b) => (a.isDir === b.isDir ? a.name.localeCompare(b.name) : a.isDir ? -1 : 1));

  const isDriveRoot = process.platform === "win32" && /^[A-Za-z]:\\?$/.test(cwd);
  return { cwd, entries, parent: parentOf(cwd), isDriveRoot };
}
