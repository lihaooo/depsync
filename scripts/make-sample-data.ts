/**
 * Generate a realistic sample-data folder under <repo>/sample-data/ so we can
 * exercise DepSync's two upload flows end-to-end:
 *
 *   sample-data/
 *   ├─ npm/                         ← multi-level directory tree of .tgz
 *   │  ├─ lodash-4.17.21.tgz        (flat, at the root)
 *   │  └─ @my-scope/
 *   │     └─ widgets/
 *   │        ├─ widgets-1.2.0.tgz   (deeply nested)
 *   │        └─ widgets-1.3.0.tgz   (sibling, same nesting)
 *   └─ maven/                       ← standard Maven GAV layout
 *      └─ com/
 *         └─ example/
 *            ├─ greeting-lib/
 *            │  └─ 1.0.0/
 *            │     ├─ greeting-lib-1.0.0.jar
 *            │     ├─ greeting-lib-1.0.0.pom
 *            │     └─ greeting-lib-1.0.0-sources.jar
 *            └─ multi-utils/
 *               └─ 2.1.0/
 *                  ├─ multi-utils-2.1.0.jar
 *                  └─ multi-utils-2.1.0.pom
 *
 * Why this shape:
 *   • npm  : exercises recursive tgz discovery (issue #1). A purely-flat folder
 *            would not reveal whether scanTgzDir descends into subdirs.
 *   • maven: the local repo root is `maven/`, so every artifact's dirPath is
 *            `com/example/<artifact>/<version>/` — the GAV multi-level layout
 *            Artifact Keeper expects (issue #2).
 *
 * Run:    bun run scripts/make-sample-data.ts
 * Re-run is safe: existing sample-data/ is deleted and regenerated.
 *
 * NOTE on the tgz contents: each .tgz is a *real* npm-pack-format tarball
 * (`package/package.json`, `package/index.js`) produced with `tar` so that
 * `npm publish <file>` would accept it. The bytes are tiny and deterministic.
 */
import { spawnSync } from "node:child_process";
import {
  existsSync,
  mkdirSync,
  mkdtempSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { join, sep } from "node:path";

const ROOT = join(import.meta.dir, "..");
const OUT = join(ROOT, "sample-data");

// ---------------------------------------------------------------------------
// helpers
// ---------------------------------------------------------------------------

/** Recreate an empty directory. */
function resetDir(dir: string): void {
  if (existsSync(dir)) rmSync(dir, { recursive: true, force: true });
  mkdirSync(dir, { recursive: true });
}

/** Write a UTF-8 file, creating parent dirs as needed. */
function writeFile(path: string, content: string): void {
  const parent = path.split(sep).slice(0, -1).join(sep);
  if (parent && !existsSync(parent)) mkdirSync(parent, { recursive: true });
  writeFileSync(path, content, "utf8");
}

/**
 * Build a minimal but valid npm-pack-format .tgz at `outPath`.
 * The archive contains `package/package.json` + `package/index.js`.
 */
function packNpmTgz(outPath: string, pkg: {
  name: string;
  version: string;
}): void {
  const staging = mkdtempSync(join(tmpdir(), "npm-pack-"));
  try {
    const pkgDir = join(staging, "package");
    mkdirSync(pkgDir, { recursive: true });

    writeFile(
      join(pkgDir, "package.json"),
      JSON.stringify(
        {
          name: pkg.name,
          version: pkg.version,
          description: "DepSync sample-data package (synthetic).",
          main: "index.js",
          license: "MIT",
        },
        null,
        2,
      ) + "\n",
    );
    writeFile(
      join(pkgDir, "index.js"),
      `"use strict";\n// ${pkg.name}@${pkg.version} — DepSync sample-data.\nmodule.exports = {};\n`,
    );

    // npm packs with gzip and a "package/" prefix; bsdtar default gzip does this.
    const parent = outPath.split(sep).slice(0, -1).join(sep);
    if (parent && !existsSync(parent)) mkdirSync(parent, { recursive: true });

    const r = spawnSync(
      "tar",
      ["-czf", outPath, "-C", staging, "package"],
      { shell: false },
    );
    if (r.status !== 0) {
      throw new Error(
        `tar failed for ${outPath}: ${r.stderr?.toString() ?? r.stdout?.toString()}`,
      );
    }
  } finally {
    rmSync(staging, { recursive: true, force: true });
  }
}

/** Build a synthetic .jar (a valid zip) at `outPath`. */
function packJar(outPath: string, marker: string): void {
  // Minimal valid ZIP (empty central payload) — `jar`/unzip accept it.
  // We use `tar` is wrong here; instead emit a tiny real zip via PowerShell.
  const parent = outPath.split(sep).slice(0, -1).join(sep);
  if (parent && !existsSync(parent)) mkdirSync(parent, { recursive: true });

  const ps =
    `Add-Type -AssemblyName System.IO.Compression.FileSystem;` +
    `$src='${marker}';` +
    `$tmp=Join-Path $env:TEMP ([guid]::NewGuid().ToString());` +
    `New-Item -ItemType Directory -Path $tmp | Out-Null;` +
    `Set-Content -Path (Join-Path $tmp 'marker.txt') -Value $src -NoNewline;` +
    `[System.IO.Compression.ZipFile]::CreateFromDirectory($tmp,'${outPath.replace(/'/g, "''")}');` +
    `Remove-Item -Recurse -Force $tmp`;
  const r = spawnSync("powershell", ["-NoProfile", "-Command", ps], {
    shell: false,
  });
  if (r.status !== 0) {
    throw new Error(
      `powershell zip failed for ${outPath}: ${r.stderr?.toString() ?? ""}`,
    );
  }
}

/** A conventional pom.xml for the given coordinates. */
function pomXml(gav: {
  groupId: string;
  artifactId: string;
  version: string;
}): string {
  return `<?xml version="1.0" encoding="UTF-8"?>
<project xmlns="http://maven.apache.org/POM/4.0.0"
         xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance"
         xsi:schemaLocation="http://maven.apache.org/POM/4.0.0 http://maven.apache.org/xsd/maven-4.0.0.xsd">
  <modelVersion>4.0.0</modelVersion>
  <groupId>${gav.groupId}</groupId>
  <artifactId>${gav.artifactId}</artifactId>
  <version>${gav.version}</version>
  <packaging>jar</packaging>
  <description>DepSync sample-data artifact (synthetic).</description>
</project>
`;
}

// ---------------------------------------------------------------------------
// npm sample data
// ---------------------------------------------------------------------------

function buildNpm(base: string): void {
  const npmDir = join(base, "npm");
  resetDir(npmDir);

  // 1) A flat tgz at the root of npm/ — the easy case.
  packNpmTgz(join(npmDir, "lodash-4.17.21.tgz"), {
    name: "lodash",
    version: "4.17.21",
  });

  // 2) Deeply-nested tgz files under a scoped path — the case that
  //    distinguishes a recursive scanner from a flat one.
  packNpmTgz(join(npmDir, "@my-scope", "widgets", "widgets-1.2.0.tgz"), {
    name: "@my-scope/widgets",
    version: "1.2.0",
  });
  packNpmTgz(join(npmDir, "@my-scope", "widgets", "widgets-1.3.0.tgz"), {
    name: "@my-scope/widgets",
    version: "1.3.0",
  });
}

// ---------------------------------------------------------------------------
// maven sample data
// ---------------------------------------------------------------------------

function buildMaven(base: string): void {
  const mvnDir = join(base, "maven");
  resetDir(mvnDir);

  const coords: Array<{
    groupId: string;
    artifactId: string;
    version: string;
    withSources?: boolean;
  }> = [
    { groupId: "com.example", artifactId: "greeting-lib", version: "1.0.0", withSources: true },
    { groupId: "com.example", artifactId: "multi-utils", version: "2.1.0" },
  ];

  for (const c of coords) {
    // groupId dots → slashes, then /artifactId/version/
    const groupPath = c.groupId.replace(/\./g, "/");
    const dir = join(mvnDir, groupPath, c.artifactId, c.version);

    const baseName = `${c.artifactId}-${c.version}`;
    packJar(join(dir, `${baseName}.jar`), `${c.groupId}:${c.artifactId}:${c.version}`);
    writeFile(join(dir, `${baseName}.pom`), pomXml(c));
    if (c.withSources) {
      packJar(join(dir, `${baseName}-sources.jar`), `${baseName} sources`);
    }
  }
}

// ---------------------------------------------------------------------------
// main
// ---------------------------------------------------------------------------

resetDir(OUT);
buildNpm(OUT);
buildMaven(OUT);

console.log(`[make-sample-data] wrote ${OUT.replace(/\\/g, "/")}`);
console.log("Sample layout:");
console.log(`  ${OUT.replace(/\\/g, "/")}/`);
console.log("    npm/    — nested .tgz tree (lodash + @my-scope/widgets/*)");
console.log("    maven/  — GAV layout (com/example/<artifact>/<version>/)");
