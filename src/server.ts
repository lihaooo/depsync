/**
 * DepSync HTTP server (Bun.serve).
 *
 * Serves the static UI from public/ and exposes a small JSON API that drives
 * the download/upload engines. Long-running operations run as background jobs
 * whose progress is streamed to the browser over Server-Sent Events.
 */

import { join, dirname } from "node:path";
import { existsSync, readFileSync, mkdtempSync, writeFileSync, rmSync } from "node:fs";
import { tmpdir, homedir } from "node:os";
import { loadConfig, saveConfig } from "./config.js";
import { browse } from "./fsbrowser.js";
import { detectTools, hasTool } from "./tools.js";
import { akPath, listRepos, testConnection } from "./akbin.js";
import { createJob, emit, finish, subscribe, getJob, gcJobs } from "./jobs.js";
import { formatBytes, projectRoot } from "./utils.js";
import { parseLockfile, downloadNpm, scanTgzDir, uploadNpm } from "./npm.js";
import { detectAndParse } from "./lockfiles.js";
import { downloadMaven, uploadMaven, resolvePom } from "./maven.js";
import { uploadPip } from "./pip.js";
import { downloadPython, detectPythonFormat, parseUvLock, countRequirements, resolveDownloader } from "./python.js";
import { downloadGo, uploadGo, resolveGomod, countGoRequires, goCacheRoot } from "./go.js";
import type { DepSyncConfig, UploadResult, Job } from "./types.js";

let cfg: DepSyncConfig = loadConfig();
const PORT = Number(process.env.PORT ?? cfg.port ?? 18080);
// Serve the built React SPA from frontend/dist (production); fall back to the
// legacy vanilla public/ dir if the SPA hasn't been built yet.
const PUBLIC_DIR = existsSync(join(projectRoot(), "frontend", "dist"))
  ? join(projectRoot(), "frontend", "dist")
  : join(projectRoot(), "public");

/* ------------------------------- job helpers ------------------------------- */

/** Create a job, run `work` detached, and return its id immediately. */
function startJob(title: string, work: (job: Job) => Promise<void>): string {
  const job = createJob(title);
  emit(job, "phase", { name: title });
  setTimeout(() => {
    (async () => {
      try {
        await work(job);
      } catch (err) {
        const message = err instanceof Error ? err.message : String(err);
        emit(job, "error", { message });
      } finally {
        finish(job);
        setTimeout(gcJobs, 60_000);
      }
    })();
  }, 0);
  return job.id;
}

function log(job: Job, message: string, level: "info" | "warn" | "error" = "info") {
  emit(job, "log", { message, level });
}

function requireBin(id: "npm" | "mvn" | "pip" | "java" | "go"): string {
  const map: Record<string, string[]> = {
    npm: ["npm"],
    mvn: ["mvn"],
    pip: ["pip", "pip3"],
    java: ["java"],
    go: ["go"],
  };
  for (const b of map[id]) {
    const p = Bun.which(b);
    if (p) return p;
  }
  const urls: Record<string, string> = {
    npm: "https://nodejs.org/en/download",
    mvn: "https://maven.apache.org/download.cgi",
    pip: "https://pip.pypa.io/en/stable/installation/",
    java: "https://adoptium.net/",
    go: "https://go.dev/dl/",
  };
  throw new Error(`${id} was not found on PATH. Install it first: ${urls[id]}`);
}

/** Resolve a Python downloader (delegated to python.ts: pip → python -m pip → uv seeded venv). */

/* --------------------------------- routing --------------------------------- */

function json(data: unknown, status = 200): Response {
  return new Response(JSON.stringify(data), {
    status,
    headers: { "Content-Type": "application/json; charset=utf-8" },
  });
}

async function readBody(req: Request): Promise<any> {
  try {
    return await req.json();
  } catch {
    return {};
  }
}

/* ------------------------------ upload progress ---------------------------- */

function uploadEmitter(job: Job, total: number) {
  let done = 0;
  let ok = 0;
  let skipped = 0;
  let failed = 0;
  return {
    onProgress: (r: UploadResult) => {
      done++;
      if (!r.success) failed++;
      else if (r.skipped) skipped++;
      else ok++;
      emit(job, "item", { name: r.file, status: r.success ? (r.skipped ? "skipped" : "ok") : "fail", detail: r.error });
      emit(job, "progress", { done, total });
    },
    summary: () => ({ ok, skipped, failed, total }),
  };
}

/* --------------------------------- handlers -------------------------------- */

async function handleApi(req: Request, url: URL): Promise<Response | null> {
  const path = url.pathname;
  const method = req.method;

  if (path === "/api/health" && method === "GET") {
    return json({ ok: true, akPath: akPath(), port: PORT });
  }

  if (path === "/api/state" && method === "GET") {
    return json({
      config: cfg,
      port: PORT,
      akPath: akPath(),
      quickPaths: {
        home: homedir(),
        desktop: join(homedir(), "Desktop"),
        downloads: join(homedir(), "Downloads"),
        project: projectRoot(),
      },
    });
  }

  if (path === "/api/tools" && method === "GET") {
    return json({ tools: await detectTools() });
  }

  if (path === "/api/config" && method === "POST") {
    const body = await readBody(req);
    cfg = saveConfig(body);
    return json({ config: cfg });
  }

  if (path === "/api/fs/browse" && method === "POST") {
    const body = await readBody(req);
    try {
      return json(browse(body.path));
    } catch (err) {
      return json({ error: err instanceof Error ? err.message : String(err) }, 400);
    }
  }

  /* ----------------------------- AK connection ---------------------------- */

  if (path === "/api/ak/test" && method === "POST") {
    const body = await readBody(req);
    try {
      const res = await testConnection(body.akUrl, body.token);
      cfg = saveConfig({ akUrl: body.akUrl, token: body.token, repos: res.repos.map((r) => r.key) });
      return json({ ok: true, repos: res.repos });
    } catch (err) {
      return json({ ok: false, error: err instanceof Error ? err.message : String(err) }, 200);
    }
  }

  if (path === "/api/ak/repos" && method === "POST") {
    const body = await readBody(req);
    try {
      const repos = await listRepos(body.akUrl, body.token);
      cfg = saveConfig({ akUrl: body.akUrl, token: body.token, repos: repos.map((r) => r.key) });
      return json({ repos });
    } catch (err) {
      return json({ error: err instanceof Error ? err.message : String(err) }, 400);
    }
  }

  /* --------------------------------- npm ---------------------------------- */

  if (path === "/api/npm/scan" && method === "POST") {
    const body = await readBody(req);
    try {
      // Drag-and-drop: parse any supported lockfile (npm/pnpm/yarn/bun).
      if (typeof body.content === "string") {
        const { packages, format } = detectAndParse(body.filename, body.content);
        return json({ packages, count: packages.length, format });
      }
      // Directory: read package-lock.json (npm).
      if (!body.dir) return json({ error: "dir or content is required" }, 400);
      const lockPath = join(body.dir, "package-lock.json");
      if (!existsSync(lockPath)) return json({ error: "package-lock.json not found in directory" }, 400);
      const packages = parseLockfile(readFileSync(lockPath, "utf8"));
      return json({ packages, count: packages.length, format: "npm", path: lockPath });
    } catch (err) {
      return json({ error: err instanceof Error ? err.message : String(err) }, 400);
    }
  }

  if (path === "/api/npm/download" && method === "POST") {
    const body = await readBody(req);
    const npmBin = requireBin("npm");
    cfg = saveConfig({ lastNpmOutDir: body.outputDir, lastNpmRegistry: body.registry || cfg.lastNpmRegistry });
    const registry = body.registry || "https://registry.npmjs.org";
    const id = startJob("Download npm dependencies", async (job) => {
      // Packages may come pre-parsed (drag-and-drop) or be read from a project dir.
      let packages;
      if (Array.isArray(body.packages) && body.packages.length) {
        packages = body.packages;
        log(job, `Using ${packages.length} packages from uploaded package-lock.json`);
      } else {
        if (!body.dir) throw new Error("dir or packages is required");
        const lockPath = join(body.dir, "package-lock.json");
        log(job, `Reading ${lockPath}`);
        packages = parseLockfile(readFileSync(lockPath, "utf8"));
      }
      emit(job, "total", { total: packages.length });
      log(job, `Resolved ${packages.length} packages from registry ${registry}`);
      emit(job, "phase", { name: "Downloading via npm pack" });
      let dlDone = 0;
      const r = await downloadNpm({
        packages,
        outputDir: body.outputDir,
        registry,
        npmBin,
        concurrency: body.concurrency ?? 6,
        onLog: (line) => log(job, line),
        onProgress: (pkg, res) => {
          dlDone++;
          emit(job, "item", {
            name: `${pkg.name}@${pkg.version}`,
            status: res.success ? (res.skipped ? "skipped" : "ok") : "fail",
            detail: res.error,
          });
          emit(job, "progress", { done: dlDone, total: packages.length });
        },
      });
      emit(job, "summary", { ok: r.ok, skipped: r.skipped, failed: r.failed, total: packages.length });
      log(job, `Done: ${r.ok} downloaded, ${r.skipped} cached, ${r.failed} failed → ${body.outputDir}`, r.failed ? "warn" : "info");
    });
    return json({ jobId: id });
  }

  if (path === "/api/npm/upload" && method === "POST") {
    const body = await readBody(req);
    const files = scanTgzDir(body.inputDir);
    if (files.length === 0) return json({ error: "No .tgz files found in directory" }, 400);
    const id = startJob("Upload npm", async (job) => {
      emit(job, "total", { total: files.length });
      const totalBytes = files.reduce((s, f) => s + f.size, 0);
      // npm publish is the only usable method: ak artifact push would store the
      // .tgz without registering the packument, so the package couldn't be
      // installed internally. Default to publish.
      const method = body.method === "push" ? "push" : "publish";
      log(job, `Uploading ${files.length} tarballs (${formatBytes(totalBytes)}) via ${method === "publish" ? "npm publish" : "ak artifact push"}`);
      const npmBin = method === "publish" ? requireBin("npm") : undefined;
      const em = uploadEmitter(job, files.length);
      await uploadNpm({
        inputDir: body.inputDir,
        akUrl: body.akUrl,
        repo: body.repo,
        token: body.token,
        method,
        npmBin: npmBin ?? "npm",
        concurrency: body.concurrency ?? 4,
        onProgress: em.onProgress,
      });
      emit(job, "summary", em.summary());
      log(job, `Upload complete: ${em.summary().ok} ok, ${em.summary().skipped} skipped, ${em.summary().failed} failed`);
    });
    return json({ jobId: id });
  }

  /* -------------------------------- maven --------------------------------- */

  if (path === "/api/maven/scan" && method === "POST") {
    const body = await readBody(req);
    const pom = resolvePom(body.dir);
    if (!existsSync(pom)) return json({ error: "pom.xml not found" }, 400);
    return json({ pom });
  }

  if (path === "/api/maven/download" && method === "POST") {
    const body = await readBody(req);
    const mvnBin = requireBin("mvn");
    cfg = saveConfig({ lastMavenPomDir: body.pomDir, lastMavenOutDir: body.outputDir });
    const id = startJob("Download Maven dependencies", async (job) => {
      const pom = resolvePom(body.pomDir);
      log(job, `$ mvn dependency:go-offline (pom: ${pom})`);
      emit(job, "phase", { name: "Running mvn dependency:go-offline" });
      const r = await downloadMaven({
        pomPath: pom,
        outputDir: body.outputDir,
        mvnBin,
        onLog: (line) => log(job, line),
      });
      emit(job, "total", { total: r.artifacts.length });
      emit(job, "progress", { done: r.artifacts.length, total: r.artifacts.length });
      emit(job, "summary", { ok: r.artifacts.length, skipped: 0, failed: 0, total: r.artifacts.length });
      if (r.error) log(job, r.error, "warn");
      log(job, `Populated local repo with ${r.artifacts.length} artifacts → ${body.outputDir}`, r.code !== 0 ? "warn" : "info");
    });
    return json({ jobId: id });
  }

  if (path === "/api/maven/upload" && method === "POST") {
    const body = await readBody(req);
    const id = startJob("Upload Maven artifacts", async (job) => {
      // Scan first to get a count and stream progress.
      const { scanDir } = await import("./utils.js");
      const files = scanDir(body.dir, [".jar", ".war", ".ear", ".pom", ".xml", ".sha1", ".md5", ".sha256", ".sha512"]);
      if (files.length === 0) {
        log(job, "No artifacts found in directory", "warn");
        emit(job, "summary", { ok: 0, skipped: 0, failed: 0, total: 0 });
        return;
      }
      emit(job, "total", { total: files.length });
      log(job, `Pushing ${files.length} artifacts to repo '${body.repo}' via ak artifact push (preserving layout)`);
      const em = uploadEmitter(job, files.length);
      await uploadMaven({
        dir: body.dir,
        akUrl: body.akUrl,
        repo: body.repo,
        token: body.token,
        concurrency: body.concurrency ?? 4,
        onProgress: em.onProgress,
      });
      emit(job, "summary", em.summary());
      log(job, `Upload complete: ${em.summary().ok} ok, ${em.summary().skipped} skipped, ${em.summary().failed} failed`);
    });
    return json({ jobId: id });
  }

  /* --------------------------------- go ----------------------------------- */

  if (path === "/api/go/scan" && method === "POST") {
    const body = await readBody(req);
    const gomod = resolveGomod(body.dir);
    if (!existsSync(gomod)) return json({ error: "go.mod not found" }, 400);
    return json({ gomod, goSum: existsSync(join(dirname(gomod), "go.sum")), requires: countGoRequires(gomod) });
  }

  if (path === "/api/go/download" && method === "POST") {
    const body = await readBody(req);
    const goBin = requireBin("go");
    const id = startJob("Download Go modules", async (job) => {
      const gomod = resolveGomod(body.projectDir);
      if (!existsSync(gomod)) throw new Error("go.mod not found");
      emit(job, "phase", { name: "Running go mod download" });
      log(job, `$ go mod download  GOPROXY=${body.goproxy || "(default)"}  → ${body.outputDir}`);
      const r = await downloadGo({
        projectDir: dirname(gomod),
        outputDir: body.outputDir,
        goproxy: body.goproxy,
        goBin,
        all: !!body.all,
        onLog: (line) => log(job, line),
      });
      emit(job, "total", { total: r.artifacts.length });
      emit(job, "summary", { ok: r.artifacts.length, skipped: 0, failed: r.code !== 0 ? 1 : 0, total: r.artifacts.length });
      if (r.error) log(job, r.error, "warn");
      log(job, `下载 ${r.artifacts.length} 个代理文件 (.info/.mod/.zip) → ${r.cacheDir}`, r.code !== 0 ? "warn" : "info");
    });
    return json({ jobId: id });
  }

  if (path === "/api/go/upload" && method === "POST") {
    const body = await readBody(req);
    const id = startJob("Upload Go modules", async (job) => {
      const { scanDir } = await import("./utils.js");
      const files = scanDir(goCacheRoot(body.dir), [".info", ".mod", ".zip"]);
      if (files.length === 0) {
        log(job, "未找到 Go 代理文件（.info/.mod/.zip）。请确认指向下载输出目录。", "warn");
        emit(job, "summary", { ok: 0, skipped: 0, failed: 0, total: 0 });
        return;
      }
      emit(job, "total", { total: files.length });
      log(job, `Pushing ${files.length} Go proxy files to repo '${body.repo}' via ak artifact push (保留模块路径)`);
      const em = uploadEmitter(job, files.length);
      await uploadGo({
        dir: body.dir,
        akUrl: body.akUrl,
        repo: body.repo,
        token: body.token,
        concurrency: body.concurrency ?? 4,
        onProgress: em.onProgress,
      });
      emit(job, "summary", em.summary());
      log(job, `Upload complete: ${em.summary().ok} ok, ${em.summary().skipped} skipped, ${em.summary().failed} failed`);
    });
    return json({ jobId: id });
  }

  /* --------------------------------- pip ---------------------------------- */

  if (path === "/api/pip/scan" && method === "POST") {
    const body = await readBody(req);
    if (typeof body.content !== "string") return json({ error: "content is required" }, 400);
    try {
      const format = detectPythonFormat(body.filename, body.content);
      let count = 0;
      let packages: { name: string; version: string }[] | undefined;
      if (format === "uv-lock") {
        packages = parseUvLock(body.content);
        count = packages.length;
      } else if (format === "requirements") {
        count = countRequirements(body.content);
      }
      return json({ format, count, packages, needsCompile: format === "pyproject" });
    } catch (err) {
      return json({ error: err instanceof Error ? err.message : String(err) }, 400);
    }
  }

  if (path === "/api/pip/download" && method === "POST") {
    const body = await readBody(req);
    const downloader = resolveDownloader();
    const content =
      typeof body.content === "string" ? body.content : typeof body.requirementsContent === "string" ? body.requirementsContent : undefined;
    if (!content && !body.requirementsPath) {
      return json({ error: "content (requirements.txt / uv.lock / pyproject.toml) or requirementsPath is required" }, 400);
    }
    cfg = saveConfig({ lastPipOutDir: body.outputDir });
    const id = startJob("Download Python packages", async (job) => {
      emit(job, "phase", { name: `Running ${downloader.label} download` });
      // Normalise to content: drag-drop provides it directly; path mode reads the file.
      const dlContent = content ?? (existsSync(body.requirementsPath) ? readFileSync(body.requirementsPath, "utf8") : "");
      const filename = content ? body.filename : body.requirementsPath;
      const r = await downloadPython({
        content: dlContent,
        filename,
        outputDir: body.outputDir,
        downloader,
        indexUrl: body.indexUrl,
        onLog: (line) => log(job, line),
      });
      const { scanDir } = await import("./utils.js");
      const artifacts = scanDir(body.outputDir, [".whl", ".tar.gz", ".zip", ".egg", ".tar.bz2"]);
      emit(job, "total", { total: Math.max(r.packageCount, artifacts.length) });
      emit(job, "summary", { ok: artifacts.length, skipped: 0, failed: r.code !== 0 ? 1 : 0, total: Math.max(r.packageCount, artifacts.length) });
      if (r.error) log(job, r.error, "warn");
      log(job, `[${r.format}] 解析 ${r.packageCount} 个包，下载 ${artifacts.length} 个文件 → ${body.outputDir}`, r.code !== 0 ? "warn" : "info");
    });
    return json({ jobId: id });
  }

  if (path === "/api/pip/upload" && method === "POST") {
    const body = await readBody(req);
    const id = startJob("Upload Python packages", async (job) => {
      const { scanDir } = await import("./utils.js");
      const files = scanDir(body.dir, [".whl", ".tar.gz", ".zip", ".egg", ".tar.bz2"]);
      if (files.length === 0) {
        log(job, "No packages found in directory", "warn");
        emit(job, "summary", { ok: 0, skipped: 0, failed: 0, total: 0 });
        return;
      }
      emit(job, "total", { total: files.length });
      log(job, `Pushing ${files.length} packages to repo '${body.repo}' via ak artifact push`);
      const em = uploadEmitter(job, files.length);
      await uploadPip({
        dir: body.dir,
        akUrl: body.akUrl,
        repo: body.repo,
        token: body.token,
        concurrency: body.concurrency ?? 4,
        onProgress: em.onProgress,
      });
      emit(job, "summary", em.summary());
      log(job, `Upload complete: ${em.summary().ok} ok, ${em.summary().skipped} skipped, ${em.summary().failed} failed`);
    });
    return json({ jobId: id });
  }

  /* --------------------------------- SSE ---------------------------------- */

  const jobMatch = path.match(/^\/api\/jobs\/([^/]+)\/events$/);
  if (jobMatch && method === "GET") {
    const job = getJob(jobMatch[1]);
    if (!job) return json({ error: "job not found" }, 404);
    const stream = new ReadableStream<Uint8Array>({
      start(controller) {
        const enc = new TextEncoder();
        const sub = {
          write: (s: string) => {
            try { controller.enqueue(enc.encode(s)); } catch { /* closed */ }
          },
          close: () => { try { controller.close(); } catch { /* ignore */ } },
        };
        const unsub = subscribe(job, sub);
        req.signal?.addEventListener("abort", () => { unsub(); sub.close(); });
      },
    });
    return new Response(stream, {
      headers: {
        "Content-Type": "text/event-stream",
        "Cache-Control": "no-cache",
        Connection: "keep-alive",
      },
    });
  }

  return null;
}

/* ----------------------------- static file serving -------------------------- */

const MIME: Record<string, string> = {
  ".html": "text/html; charset=utf-8",
  ".js": "text/javascript; charset=utf-8",
  ".mjs": "text/javascript; charset=utf-8",
  ".css": "text/css; charset=utf-8",
  ".json": "application/json; charset=utf-8",
  ".svg": "image/svg+xml",
  ".ico": "image/x-icon",
  ".png": "image/png",
  ".woff2": "font/woff2",
};

function serveStatic(urlPath: string): Response | null {
  let rel = urlPath === "/" ? "index.html" : urlPath.replace(/^\//, "");
  // Block path traversal.
  if (rel.includes("..")) return new Response("Forbidden", { status: 403 });
  const full = join(PUBLIC_DIR, rel);
  if (!existsSync(full)) {
    // SPA fallback for unknown non-asset routes.
    if (!urlPath.includes(".")) {
      const index = join(PUBLIC_DIR, "index.html");
      if (existsSync(index)) return new Response(Bun.file(index), { headers: { "Content-Type": "text/html; charset=utf-8" } });
    }
    return new Response("Not found", { status: 404 });
  }
  const ext = rel.slice(rel.lastIndexOf("."));
  const headers: Record<string, string> = {};
  if (MIME[ext]) headers["Content-Type"] = MIME[ext];
  return new Response(Bun.file(full), { headers });
}

/* --------------------------------- bootstrap ------------------------------- */

const server = Bun.serve({
  port: PORT,
  async fetch(req) {
    const url = new URL(req.url);
    if (url.pathname.startsWith("/api/")) {
      try {
        const res = await handleApi(req, url);
        if (res) return res;
        return json({ error: "not found" }, 404);
      } catch (err) {
        // Never leak Bun's HTML error page to API callers.
        return json({ error: err instanceof Error ? err.message : String(err) }, 500);
      }
    }
    return serveStatic(url.pathname) ?? new Response("Not found", { status: 404 });
  },
});

const banner = `
╭───────────────────────────────────────────────╮
│  DepSync  —  offline dependency downloader     │
│  http://localhost:${server.port}${" ".repeat(Math.max(0, 24 - String(server.port).length))}│
│  ak: ${akPath().padEnd(40)}│
╰───────────────────────────────────────────────╯
`;
console.log(banner);
