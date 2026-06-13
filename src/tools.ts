/**
 * Detect build/package tools on the host (npm, mvn, pip, java, ak, ...).
 *
 * `Bun.which` resolves an executable name against PATH (honouring PATHEXT on
 * Windows), so we pass bare names. For each tool we optionally probe `--version`
 * so the UI can show what's installed.
 */

import type { ToolStatus } from "./types.js";
import { runBin, bundledAkPath } from "./utils.js";

interface ToolDef {
  id: string;
  name: string;
  bins: string[];
  purpose: string;
  downloadUrl: string;
  versionArgs?: string[];
  /** Extract a version string from command output. */
  readVersion?: (out: string) => string | undefined;
}

const TOOLS: ToolDef[] = [
  {
    id: "node",
    name: "Node.js",
    bins: ["node"],
    purpose: "JavaScript runtime (ships npm)",
    downloadUrl: "https://nodejs.org/en/download",
    versionArgs: ["--version"],
  },
  {
    id: "npm",
    name: "npm",
    bins: ["npm"],
    purpose: "Download & publish npm packages",
    downloadUrl: "https://nodejs.org/en/download",
    versionArgs: ["--version"],
    readVersion: (s) => s.split(/\r?\n/).find((l) => /\d+\.\d+\.\d+/.test(l))?.trim(),
  },
  {
    id: "java",
    name: "Java (JDK/JRE)",
    bins: ["java"],
    purpose: "Required to run Maven",
    downloadUrl: "https://adoptium.net/",
    versionArgs: ["-version"],
    readVersion: (s) => {
      const m = s.match(/version "([^"]+)"/);
      return m ? m[1] : undefined;
    },
  },
  {
    id: "mvn",
    name: "Maven",
    bins: ["mvn"],
    purpose: "Download Maven dependencies (pom.xml)",
    downloadUrl: "https://maven.apache.org/download.cgi",
    versionArgs: ["--version"],
    readVersion: (s) => s.split(/\r?\n/).find((l) => /Apache Maven/.test(l))?.trim(),
  },
  {
    id: "python",
    name: "Python",
    bins: ["python", "python3"],
    purpose: "Python runtime",
    downloadUrl: "https://www.python.org/downloads/",
    versionArgs: ["--version"],
    readVersion: (s) => s.split(/\r?\n/).find((l) => /Python/.test(l))?.trim(),
  },
  {
    id: "pip",
    name: "pip",
    bins: ["pip", "pip3"],
    purpose: "Download Python packages (requirements.txt)",
    downloadUrl: "https://pip.pypa.io/en/stable/installation/",
    versionArgs: ["--version"],
    readVersion: (s) => s.split(/\r?\n/)[0]?.trim(),
  },
  {
    id: "uv",
    name: "uv",
    bins: ["uv"],
    purpose: "Astral uv 包管理器（Python，推荐）—— 支持 uv.lock / pyproject.toml",
    downloadUrl: "https://docs.astral.sh/uv/getting-started/installation/",
    versionArgs: ["--version"],
    readVersion: (s) => s.split(/\r?\n/)[0]?.trim(),
  },
  {
    id: "go",
    name: "Go",
    bins: ["go"],
    purpose: "下载 Go 模块（go mod download）",
    downloadUrl: "https://go.dev/dl/",
    versionArgs: ["version"],
    readVersion: (s) => s.split(/\r?\n/).find((l) => /go version/.test(l))?.replace(/^go version /, "").trim(),
  },
  {
    id: "gradle",
    name: "Gradle",
    bins: ["gradle"],
    purpose: "Gradle builds (optional)",
    downloadUrl: "https://gradle.org/install/",
    versionArgs: ["--version"],
    readVersion: (s) => s.match(/Gradle\s+([\d.]+)/)?.[1],
  },
];

export async function detectTools(): Promise<ToolStatus[]> {
  const out: ToolStatus[] = [];

  for (const def of TOOLS) {
    let path: string | null = null;
    for (const b of def.bins) {
      const found = Bun.which(b);
      if (found) {
        path = found;
        break;
      }
    }
    const status: ToolStatus = {
      id: def.id,
      name: def.name,
      found: !!path,
      path,
      purpose: def.purpose,
      downloadUrl: def.downloadUrl,
    };

    if (path && def.versionArgs) {
      try {
        const r = await runBin(path, def.versionArgs, { timeoutMs: 8000 });
        const combined = `${r.stdout}\n${r.stderr}`;
        status.version = def.readVersion?.(combined);
      } catch {
        /* version probe is best-effort */
      }
    }
    out.push(status);
  }

  // ak is bundled (preferred) or on PATH.
  const akPath = bundledAkPath() ?? Bun.which("ak");
  const akStatus: ToolStatus = {
    id: "ak",
    name: "Artifact Keeper CLI (ak)",
    found: !!akPath,
    path: akPath,
    purpose: "Push artifacts to the intranet repository",
    downloadUrl: "https://github.com/",
  };
  if (akPath) {
    try {
      const r = await runBin(akPath, ["--version"], { timeoutMs: 8000 });
      akStatus.version = (r.stdout || r.stderr).split(/\r?\n/)[0]?.trim() || undefined;
    } catch {
      /* ignore */
    }
  }
  out.push(akStatus);

  return out;
}

/** Quick single-tool check used by engines before they run. */
export function hasTool(id: string): boolean {
  const def = TOOLS.find((t) => t.id === id);
  if (!def) return false;
  return def.bins.some((b) => !!Bun.which(b));
}
