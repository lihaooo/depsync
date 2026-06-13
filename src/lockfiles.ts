/**
 * Multi-format lockfile parsers. Each returns a deduped list of {name, version}
 * suitable for `npm pack <name>@<version>`.
 *
 * Supported:
 *   - package-lock.json  (npm, v1/v2/v3)        → parseNpmLockfile (from npm.ts)
 *   - pnpm-lock.yaml     (pnpm v5/v6/v9)        → parsePnpmLock
 *   - yarn.lock          (yarn v1 + Berry)      → parseYarnLock
 *   - bun.lock           (Bun ≥1.2 text format) → parseBunLock
 *
 * detectAndParse() picks the right parser by filename, then by content sniff.
 *
 * Zero dependencies — these are tolerant line-based parsers that only need the
 * top-level `packages` mapping (or yarn's `version` lines), not a full YAML AST.
 */

import type { PackageInfo } from "./types.js";
import { parseLockfile as parseNpmLockfile } from "./npm.js";

export { parseNpmLockfile };

function stripQuotes(s: string): string {
  return s.replace(/^['"]|['"]$/g, "");
}
/** A version-looking token: contains a digit, no whitespace, not absurdly long. */
function validVersion(v: string): boolean {
  return !!v && /\d/.test(v) && !/\s/.test(v) && v.length < 200;
}
function dedupe(pkgs: PackageInfo[]): PackageInfo[] {
  const seen = new Set<string>();
  const out: PackageInfo[] = [];
  for (const p of pkgs) {
    const k = p.name + "@" + p.version;
    if (p.name && !seen.has(k)) {
      seen.add(k);
      out.push(p);
    }
  }
  return out;
}

/* --------------------------------- pnpm ---------------------------------- *
 * pnpm-lock.yaml: top-level `packages:` map. Keys (v5/v6) are `/name/version`
 * or `/@scope/name/version` (with `(peer)` / `_patch` suffixes); (v9) they are
 * `name@version` / `@scope/name@version` (with `[peer]` suffixes). */
export function parsePnpmLock(content: string): PackageInfo[] {
  const lines = content.split(/\r?\n/);
  const pkgs: PackageInfo[] = [];
  let inPackages = false;
  for (const line of lines) {
    if (/^packages:\s*$/.test(line)) {
      inPackages = true;
      continue;
    }
    if (!inPackages) continue;
    if (/^\S/.test(line)) {
      inPackages = false; // a new top-level key ends the packages block
      continue;
    }
    // 2-space indent + non-space start = a package key (allows inline values
    // like `lodash@4.17.21: {}`); 4-space body lines don't match.
    const m = line.match(/^  (\S[^:]*):/);
    if (!m) continue;
    const parsed = parsePnpmKey(stripQuotes(m[1]));
    if (parsed && validVersion(parsed.version)) pkgs.push(parsed);
  }
  return dedupe(pkgs);
}

function parsePnpmKey(rawKey: string): PackageInfo | null {
  let k = rawKey.replace(/^\//, ""); // drop leading slash (v5/v6)
  k = k.replace(/\(.*$/, "").replace(/\[.*$/, "").replace(/_.*$/, ""); // drop peer/patch suffixes
  // v5/v6 slash-style: name/version[/peername@peerver...] — the version is the
  // first segment (after the name) that starts with a digit.
  const segs = k.split("/");
  const vi = segs.findIndex((s, i) => i > 0 && /^\d/.test(s));
  if (vi > 0) return { name: segs.slice(0, vi).join("/"), version: segs[vi] };
  // v9 @-style: name@version
  const atMatch = k.match(/^(.+?)@(\d[^@]*)$/);
  if (atMatch) return { name: atMatch[1], version: atMatch[2] };
  return null;
}

/* ----------------------------- yarn (v1/Berry) --------------------------- *
 * Headers at column 0: `"spec1", "spec2":`; body has `version "X"` (v1) or
 * `version: X` (Berry). The name is the package part of the first spec. */
function specToName(spec: string): string | null {
  if (!spec) return null;
  if (spec.startsWith("@")) {
    const i = spec.indexOf("@", 1);
    return i > 0 ? spec.slice(0, i) : spec;
  }
  const i = spec.indexOf("@");
  return i > 0 ? spec.slice(0, i) : spec;
}

export function parseYarnLock(content: string): PackageInfo[] {
  const lines = content.split(/\r?\n/);
  const pkgs: PackageInfo[] = [];
  let names: string[] = [];
  for (const line of lines) {
    if (/^\s*$/.test(line) || /^\s*#/.test(line)) continue;
    if (!/^[ \t]/.test(line)) {
      const header = line.replace(/:$/, "").trim();
      names = header
        ? (header.split(",").map((s) => specToName(stripQuotes(s.trim()))).filter(Boolean) as string[])
        : [];
    } else {
      // yarn v1: `version "X"` (no colon); Berry/bun: `version: X` — colon optional.
      const vm = line.match(/^[ \t]+version[ \t]*[:=]?[ \t]*"?([^"\s]+)"?/);
      if (vm && names.length) {
        if (validVersion(vm[1])) for (const name of names) pkgs.push({ name, version: vm[1] });
        names = [];
      }
    }
  }
  return dedupe(pkgs);
}

/* --------------------------------- bun ----------------------------------- *
 * bun.lock: top-level `packages:` map, keys at 2-space indent embed the
 * resolved version as `name@source:version` (e.g. `lodash@npm:4.17.21`). */
export function parseBunLock(content: string): PackageInfo[] {
  const lines = content.split(/\r?\n/);
  const pkgs: PackageInfo[] = [];
  let inPackages = false;
  for (const line of lines) {
    if (/^packages:\s*$/.test(line)) {
      inPackages = true;
      continue;
    }
    if (!inPackages) continue;
    if (/^\S/.test(line)) {
      inPackages = false;
      continue;
    }
    // bun keys embed a source separator (`name@npm:version`) so match the LAST
    // colon; bun package entries have nested (not inline) values, so require EOL.
    const m = line.match(/^  (.+):\s*$/);
    if (!m) continue;
    const parsed = parseBunKey(stripQuotes(m[1]));
    if (parsed && validVersion(parsed.version)) pkgs.push(parsed);
  }
  return dedupe(pkgs);
}

function parseBunKey(key: string): PackageInfo | null {
  const atIdx = key.startsWith("@") ? key.indexOf("@", 1) : key.indexOf("@");
  if (atIdx <= 0) return null;
  const name = key.slice(0, atIdx);
  let rest = key.slice(atIdx + 1); // "npm:4.17.21" | "4.17.21" | "file:./x"
  const colon = rest.indexOf(":");
  if (colon > 0) rest = rest.slice(colon + 1);
  const ver = rest.replace(/::.*$/, "").trim();
  return { name, version: ver };
}

/* ------------------------------ dispatcher ------------------------------- */
export type LockFormat = "npm" | "pnpm" | "yarn" | "bun" | "unknown";

export function detectAndParse(
  filename: string | undefined,
  content: string,
): { packages: PackageInfo[]; format: LockFormat } {
  const name = (filename || "").toLowerCase();
  const text = content.trim();
  let format: LockFormat = "unknown";
  let packages: PackageInfo[] = [];
  try {
    if (name.endsWith(".json") || name.includes("package-lock") || text.startsWith("{")) {
      format = "npm";
      packages = parseNpmLockfile(content);
    } else if (name.includes("pnpm-lock") || name.endsWith(".yaml") || name.endsWith(".yml")) {
      format = "pnpm";
      packages = parsePnpmLock(content);
    } else if (name.includes("bun.lock")) {
      format = "bun";
      packages = parseBunLock(content);
    } else if (name.includes("yarn.lock")) {
      format = "yarn";
      packages = parseYarnLock(content);
    } else if (text.startsWith("{")) {
      format = "npm";
      packages = parseNpmLockfile(content);
    } else if (/^[ \t]+version[ \t]*[:=]/m.test(content)) {
      format = "yarn";
      packages = parseYarnLock(content);
    } else if (/^packages:/m.test(content) && /@npm:|@workspace:|@file:/.test(content)) {
      format = "bun";
      packages = parseBunLock(content);
    } else {
      format = "pnpm";
      packages = parsePnpmLock(content);
    }
  } catch {
    packages = [];
    format = "unknown";
  }
  return { packages: dedupe(packages), format };
}
