package server

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sync"

	"github.com/go-chi/chi/v5"

	"depsync/internal/akclient"
	"depsync/internal/config"
	"depsync/internal/fsbrowser"
	"depsync/internal/fsutil"
	"depsync/internal/golang"
	"depsync/internal/jobs"
	"depsync/internal/lockfiles"
	"depsync/internal/maven"
	"depsync/internal/npm"
	"depsync/internal/pip"
	"depsync/internal/python"
	"depsync/internal/tools"
	"depsync/internal/types"
)

// requireBin resolves a tool by id, writing an error response if missing.
// Returns the bin path and true on success.
func requireBin(w http.ResponseWriter, id string) (string, bool) {
	if p := tools.ResolveToolBin(id); p != "" {
		return p, true
	}
	url := requireBinURLs[id]
	writeError(w, http.StatusBadRequest,
		fmt.Sprintf("%s 未找到（已尝试 PATH 与 *_HOME 环境变量）。请先安装：%s", id, url))
	return "", false
}

func registerAPI(r chi.Router, port int) {
	r.Get("/api/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok": true, "akPath": AKPathLabel, "port": port,
		})
	})

	r.Get("/api/state", func(w http.ResponseWriter, r *http.Request) {
		cfg := config.Load()
		home, _ := os.UserHomeDir()
		writeJSON(w, http.StatusOK, map[string]any{
			"config": cfg,
			"port":   port,
			"akPath": AKPathLabel,
			"quickPaths": map[string]string{
				"home":      home,
				"desktop":   filepath.Join(home, "Desktop"),
				"downloads": filepath.Join(home, "Downloads"),
				"project":   config.Dir(),
			},
		})
	})

	r.Get("/api/tools", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"tools": tools.Detect()})
	})

	r.Post("/api/config", func(w http.ResponseWriter, r *http.Request) {
		var patch types.DepSyncConfig
		readBody(r, &patch)
		cfg := config.Save(patch)
		writeJSON(w, http.StatusOK, map[string]any{"config": cfg})
	})

	r.Post("/api/fs/browse", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Path string `json:"path"`
		}
		readBody(r, &body)
		res, err := fsbrowser.Browse(body.Path)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, res)
	})

	r.Post("/api/fs/mkdir", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Path string `json:"path"`
		}
		readBody(r, &body)
		if err := fsbrowser.Mkdir(body.Path); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"path": body.Path})
	})

	/* ----------------------------- AK connection ---------------------------- */

	r.Post("/api/ak/test", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			AKURL string `json:"akUrl"`
			Token string `json:"token"`
		}
		readBody(r, &body)
		client := akclient.New(body.AKURL, body.Token)
		repos, err := client.TestConnection()
		if err != nil {
			// Preserve HTTP 200 with {ok:false,error}.
			writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		keys := repoKeys(repos)
		config.Save(types.DepSyncConfig{AKURL: body.AKURL, Token: body.Token, Repos: keys})
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "repos": repos})
	})

	r.Post("/api/ak/repos", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			AKURL string `json:"akUrl"`
			Token string `json:"token"`
		}
		readBody(r, &body)
		client := akclient.New(body.AKURL, body.Token)
		repos, err := client.ListRepos()
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		config.Save(types.DepSyncConfig{AKURL: body.AKURL, Token: body.Token, Repos: repoKeys(repos)})
		writeJSON(w, http.StatusOK, map[string]any{"repos": repos})
	})

	/* --------------------------------- npm ---------------------------------- */

	registerNpm(r)
	registerMaven(r)
	registerGo(r)
	registerPip(r)

	/* --------------------------------- SSE ---------------------------------- */

	r.Get("/api/jobs/{id}/events", handleSSE)
}

func repoKeys(repos []types.RepoInfo) []string {
	keys := make([]string, 0, len(repos))
	for _, r := range repos {
		keys = append(keys, r.Key)
	}
	return keys
}

/* --------------------------------- npm ---------------------------------- */

func registerNpm(r chi.Router) {
	r.Post("/api/npm/scan", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Content  string `json:"content"`
			Filename string `json:"filename"`
			Dir      string `json:"dir"`
		}
		readBody(r, &body)
		if body.Content != "" {
			res := lockfiles.DetectAndParse(body.Filename, body.Content)
			writeJSON(w, http.StatusOK, map[string]any{
				"packages": res.Packages, "count": len(res.Packages), "format": string(res.Format),
			})
			return
		}
		if body.Dir == "" {
			writeError(w, http.StatusBadRequest, "dir or content is required")
			return
		}
		lockPath := filepath.Join(body.Dir, "package-lock.json")
		data, err := os.ReadFile(lockPath)
		if err != nil {
			writeError(w, http.StatusBadRequest, "package-lock.json not found in directory")
			return
		}
		pkgs, _ := npm.ParseLockfile(string(data))
		writeJSON(w, http.StatusOK, map[string]any{
			"packages": pkgs, "count": len(pkgs), "format": "npm", "path": lockPath,
		})
	})

	r.Post("/api/npm/download", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Packages    []types.PackageInfo `json:"packages"`
			Dir         string              `json:"dir"`
			OutputDir   string              `json:"outputDir"`
			Registry    string              `json:"registry"`
			Concurrency int                 `json:"concurrency"`
		}
		readBody(r, &body)
		npmBin, ok := requireBin(w, "npm")
		if !ok {
			return
		}
		cfg := config.Load()
		registry := body.Registry
		savedReg := registry
		if savedReg == "" {
			savedReg = cfg.LastNpmRegistry
		}
		config.Save(types.DepSyncConfig{LastNpmOutDir: body.OutputDir, LastNpmRegistry: savedReg})
		if registry == "" {
			registry = "https://registry.npmjs.org"
		}

		// Resolve packages up front (provided directly, or read from a project
		// dir's package-lock.json) so validation happens in the HTTP layer.
		packages := body.Packages
		if len(packages) == 0 {
			if body.Dir == "" {
				writeError(w, http.StatusBadRequest, "dir or packages is required")
				return
			}
			lockPath := filepath.Join(body.Dir, "package-lock.json")
			data, err := os.ReadFile(lockPath)
			if err != nil {
				writeError(w, http.StatusBadRequest, "could not read package-lock.json: "+err.Error())
				return
			}
			packages, _ = npm.ParseLockfile(string(data))
		}

		id := startJob("Download npm dependencies", func(c *jobCtx) {
			jobs.Emit(c.job, "total", map[string]int{"total": len(packages)})
			c.log(fmt.Sprintf("Resolved %d packages from registry %s", len(packages), registry))
			jobs.Emit(c.job, "phase", map[string]string{"name": "Downloading via npm pack"})

			dlDone := 0
			summary := npm.Download(npm.DownloadOptions{
				Packages: packages, OutputDir: body.OutputDir, Registry: registry, NpmBin: npmBin,
				Concurrency: body.Concurrency,
				OnLog:       func(line string) { c.log(line) },
				OnProgress: func(pkg types.PackageInfo, res npm.DownloadResult) {
					dlDone++
					status := "ok"
					if !res.Success {
						status = "fail"
					} else if res.Skipped {
						status = "skipped"
					}
					jobs.Emit(c.job, "item", map[string]any{
						"name": pkg.Name + "@" + pkg.Version, "status": status, "detail": res.Error,
					})
					jobs.Emit(c.job, "progress", map[string]int{"done": dlDone, "total": len(packages)})
				},
			})
			jobs.Emit(c.job, "summary", types.JobSummary{OK: summary.OK, Skipped: summary.Skipped, Failed: summary.Failed, Total: len(packages)})
			level := "info"
			if summary.Failed > 0 {
				level = "warn"
			}
			c.log(fmt.Sprintf("Done: %d downloaded, %d cached, %d failed → %s",
				summary.OK, summary.Skipped, summary.Failed, body.OutputDir), level)
			if summary.Failed > 0 {
				c.emitJobError(
					fmt.Sprintf("下载完成，但有 %d 个包失败。", summary.Failed),
					"常见原因：包名/版本错误、网络中断、npm registry 不可达。\n请检查日志中带 ✗ 的条目，修正后点击「重试」整体重跑（已下载的包会被识别为缓存而跳过）。",
					true,
				)
			}
		})
		writeJSON(w, http.StatusOK, map[string]string{"jobId": id})
	})

	r.Post("/api/npm/upload", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			InputDir    string `json:"inputDir"`
			AKURL       string `json:"akUrl"`
			Repo        string `json:"repo"`
			Token       string `json:"token"`
			Method      string `json:"method"`
			Concurrency int    `json:"concurrency"`
		}
		readBody(r, &body)
		files := npm.ScanTgzDir(body.InputDir)
		if len(files) == 0 {
			writeError(w, http.StatusBadRequest, "No .tgz files found in directory")
			return
		}
		method := "publish"
		if body.Method == "push" {
			method = "push"
		}
		npmBin := ""
		if method == "publish" {
			b, ok := requireBin(w, "npm")
			if !ok {
				return
			}
			npmBin = b
		}

		id := startJob("Upload npm", func(c *jobCtx) {
			jobs.Emit(c.job, "total", map[string]int{"total": len(files)})
			var totalBytes int64
			for _, f := range files {
				totalBytes += f.Size
			}
			which := "npm publish"
			if method == "push" {
				which = "ak artifact push"
			}
			c.log(fmt.Sprintf("Uploading %d tarballs (%s) via %s", len(files), formatBytes(totalBytes), which))
			em := newUploadEmitter(c.job, len(files))
			npm.Upload(npm.UploadOptions{
				InputDir: body.InputDir, AKURL: body.AKURL, Repo: body.Repo, Token: body.Token,
				Method: method, NpmBin: npmBin, Concurrency: body.Concurrency, OnProgress: em.onProgress,
			})
			s := em.summary()
			jobs.Emit(c.job, "summary", s)
			c.log(fmt.Sprintf("Upload complete: %d ok, %d skipped, %d failed", s.OK, s.Skipped, s.Failed))
			if s.Failed > 0 {
				c.emitJobError(
					fmt.Sprintf("上传完成，但有 %d 个包失败。", s.Failed),
					"常见原因：AK 未连接/Token 无效、仓库不存在、网络中断、npm publish 冲突。\n请检查日志中带 ✗ 的条目，确认 AK 连接正常后点击「重试」整体重跑（已上传的包会自动跳过）。",
					true,
				)
			}
		})
		writeJSON(w, http.StatusOK, map[string]string{"jobId": id})
	})
}

/* -------------------------------- maven --------------------------------- */

func registerMaven(r chi.Router) {
	r.Post("/api/maven/scan", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Dir string `json:"dir"`
		}
		readBody(r, &body)
		pom := maven.ResolvePom(body.Dir)
		if _, err := os.Stat(pom); err != nil {
			writeError(w, http.StatusBadRequest, "pom.xml not found")
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"pom": pom})
	})

	r.Post("/api/maven/download", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			PomDir    string `json:"pomDir"`
			OutputDir string `json:"outputDir"`
			Mirror    string `json:"mirror"`
		}
		readBody(r, &body)
		mvnBin, ok := requireBin(w, "mvn")
		if !ok {
			return
		}
		config.Save(types.DepSyncConfig{LastMavenPomDir: body.PomDir, LastMavenOutDir: body.OutputDir})

		id := startJob("Download Maven dependencies", func(c *jobCtx) {
			pom := maven.ResolvePom(body.PomDir)
			mirrorNote := ""
			if body.Mirror != "" {
				mirrorNote = fmt.Sprintf(" -s <tmp settings.xml> (mirror: %s)", body.Mirror)
			}
			c.log(fmt.Sprintf("$ mvn dependency:go-offline%s (pom: %s)", mirrorNote, pom))
			jobs.Emit(c.job, "phase", map[string]string{"name": "Running mvn dependency:go-offline"})
			res := maven.Download(maven.DownloadOptions{
				PomPath: pom, OutputDir: body.OutputDir, MvnBin: mvnBin, Mirror: body.Mirror,
				OnLog: func(line string) { c.log(line) },
			})
			n := len(res.Artifacts)
			jobs.Emit(c.job, "total", map[string]int{"total": n})
			jobs.Emit(c.job, "progress", map[string]int{"done": n, "total": n})
			jobs.Emit(c.job, "summary", types.JobSummary{OK: n, Skipped: 0, Failed: 0, Total: n})
			if res.Error != "" {
				c.log(res.Error, "warn")
			}
			level := "info"
			if res.Code != 0 {
				level = "warn"
			}
			c.log(fmt.Sprintf("填充本地仓库 %d 个制品 → %s", n, body.OutputDir), level)
			if res.Code != 0 {
				c.emitJobError(
					"Maven 依赖下载失败（mvn 退出码非 0）。",
					"常见原因：pom.xml 中依赖不可解析、镜像仓库不可达、网络中断。\n请查看上方日志中的报错行；可尝试更换镜像源后点击「重试」。",
					true,
				)
			}
		})
		writeJSON(w, http.StatusOK, map[string]string{"jobId": id})
	})

	r.Post("/api/maven/upload", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Dir         string `json:"dir"`
			AKURL       string `json:"akUrl"`
			Repo        string `json:"repo"`
			Token       string `json:"token"`
			Concurrency int    `json:"concurrency"`
		}
		readBody(r, &body)
		id := startJob("Upload Maven artifacts", func(c *jobCtx) {
			files := mavenScanFiles(body.Dir)
			if len(files) == 0 {
				c.emitJobError(
					"在所选目录中未找到任何 Maven 制品（.jar/.pom/.war 等）。",
					"请确认选择的目录是 mvn 下载后的本地仓库根目录（包含 com/、org/ 等多层 GAV 结构）。",
					true,
				)
				jobs.Emit(c.job, "summary", types.JobSummary{OK: 0, Skipped: 0, Failed: 0, Total: 0})
				return
			}
			jobs.Emit(c.job, "total", map[string]int{"total": len(files)})
			c.log(fmt.Sprintf("Pushing %d artifacts to repo '%s' preserving layout", len(files), body.Repo))
			em := newUploadEmitter(c.job, len(files))
			maven.Upload(maven.UploadOptions{
				Dir: body.Dir, AKURL: body.AKURL, Repo: body.Repo, Token: body.Token,
				Concurrency: body.Concurrency, OnProgress: em.onProgress,
			})
			s := em.summary()
			jobs.Emit(c.job, "summary", s)
			c.log(fmt.Sprintf("Upload complete: %d ok, %d skipped, %d failed", s.OK, s.Skipped, s.Failed))
			if s.Failed > 0 {
				c.emitJobError(
					fmt.Sprintf("上传完成，但有 %d 个制品失败。", s.Failed),
					"常见原因：AK 未连接/Token 无效、仓库不是 maven 格式、文件名不符合 GAV 规范、网络中断。\n请检查日志中带 ✗ 的条目，确认 AK 仓库格式为 maven 后点击「重试」整体重跑（已上传的会自动跳过）。",
					true,
				)
			}
		})
		writeJSON(w, http.StatusOK, map[string]string{"jobId": id})
	})
}

// scan helpers, They use fsutil.ScanDir with the right
// extension list per ecosystem.
func mavenScanFiles(dir string) []types.ScanFile {
	return fsutil.ScanDir(dir, maven.DefaultExtensions)
}

func goScanFiles(dir string) []types.ScanFile {
	return fsutil.ScanDir(golang.GoCacheRoot(dir), golang.ProxyExts)
}

func pipScanFiles(dir string) []types.ScanFile {
	return fsutil.ScanDir(dir, pip.DefaultExtensions)
}

/* ---------------------------------- go ---------------------------------- */

func registerGo(r chi.Router) {
	r.Post("/api/go/scan", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Dir string `json:"dir"`
		}
		readBody(r, &body)
		gomod := golang.ResolveGomod(body.Dir)
		if _, err := os.Stat(gomod); err != nil {
			writeError(w, http.StatusBadRequest, "go.mod not found")
			return
		}
		goSum := filepath.Join(filepath.Dir(gomod), "go.sum")
		_, hasSum := os.Stat(goSum)
		writeJSON(w, http.StatusOK, map[string]any{
			"gomod": gomod, "goSum": hasSum == nil, "requires": golang.CountRequires(gomod),
		})
	})

	r.Post("/api/go/download", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			ProjectDir string `json:"projectDir"`
			OutputDir  string `json:"outputDir"`
			Goproxy    string `json:"goproxy"`
			All        bool   `json:"all"`
		}
		readBody(r, &body)
		goBin, ok := requireBin(w, "go")
		if !ok {
			return
		}
		gomod := golang.ResolveGomod(body.ProjectDir)
		if _, err := os.Stat(gomod); err != nil {
			writeError(w, http.StatusBadRequest, "go.mod not found")
			return
		}
		id := startJob("Download Go modules", func(c *jobCtx) {
			jobs.Emit(c.job, "phase", map[string]string{"name": "Running go mod download"})
			proxy := body.Goproxy
			if proxy == "" {
				proxy = "(default)"
			}
			c.log(fmt.Sprintf("$ go mod download  GOPROXY=%s  → %s", proxy, body.OutputDir))
			res := golang.Download(golang.DownloadOptions{
				ProjectDir: filepath.Dir(gomod), OutputDir: body.OutputDir, Goproxy: body.Goproxy,
				GoBin: goBin, All: body.All,
				OnLog: func(line string) { c.log(line) },
			})
			n := len(res.Artifacts)
			jobs.Emit(c.job, "total", map[string]int{"total": n})
			failed := 0
			if res.Code != 0 {
				failed = 1
			}
			jobs.Emit(c.job, "summary", types.JobSummary{OK: n, Skipped: 0, Failed: failed, Total: n})
			if res.Error != "" {
				c.log(res.Error, "warn")
			}
			level := "info"
			if res.Code != 0 {
				level = "warn"
			}
			c.log(fmt.Sprintf("下载 %d 个代理文件 (.info/.mod/.zip) → %s", n, res.CacheDir), level)
			if res.Code != 0 {
				c.emitJobError(
					"Go 模块下载失败（go mod download 退出码非 0）。",
					"常见原因：GOPROXY 不可达、模块不存在、go.sum 校验失败、网络中断。\n请查看上方日志中的报错行；可尝试更换 GOPROXY（如 goproxy.cn）后点击「重试」。",
					true,
				)
			}
		})
		writeJSON(w, http.StatusOK, map[string]string{"jobId": id})
	})

	r.Post("/api/go/upload", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Dir         string `json:"dir"`
			AKURL       string `json:"akUrl"`
			Repo        string `json:"repo"`
			Token       string `json:"token"`
			Concurrency int    `json:"concurrency"`
		}
		readBody(r, &body)
		id := startJob("Upload Go modules", func(c *jobCtx) {
			files := goScanFiles(body.Dir)
			if len(files) == 0 {
				c.emitJobError(
					"在所选目录中未找到任何 Go 代理文件（.info/.mod/.zip）。",
					"请确认选择的目录是 go mod download 后的模块缓存目录（$GOMODCACHE 或下载输出目录）。",
					true,
				)
				jobs.Emit(c.job, "summary", types.JobSummary{OK: 0, Skipped: 0, Failed: 0, Total: 0})
				return
			}
			jobs.Emit(c.job, "total", map[string]int{"total": len(files)})
			c.log(fmt.Sprintf("Pushing %d Go proxy files to repo '%s' 保留模块路径", len(files), body.Repo))
			em := newUploadEmitter(c.job, len(files))
			golang.Upload(golang.UploadOptions{
				Dir: body.Dir, AKURL: body.AKURL, Repo: body.Repo, Token: body.Token,
				Concurrency: body.Concurrency, OnProgress: em.onProgress,
			})
			s := em.summary()
			jobs.Emit(c.job, "summary", s)
			c.log(fmt.Sprintf("Upload complete: %d ok, %d skipped, %d failed", s.OK, s.Skipped, s.Failed))
			if s.Failed > 0 {
				c.emitJobError(
					fmt.Sprintf("上传完成，但有 %d 个模块文件失败。", s.Failed),
					"常见原因：AK 未连接/Token 无效、仓库不是 go 格式、网络中断。\n请检查日志中带 ✗ 的条目，确认 AK 仓库格式为 go 后点击「重试」整体重跑（已上传的会自动跳过）。",
					true,
				)
			}
		})
		writeJSON(w, http.StatusOK, map[string]string{"jobId": id})
	})
}

/* --------------------------------- pip ---------------------------------- */

func registerPip(r chi.Router) {
	r.Post("/api/pip/scan", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Content  string `json:"content"`
			Filename string `json:"filename"`
		}
		readBody(r, &body)
		if body.Content == "" {
			writeError(w, http.StatusBadRequest, "content is required")
			return
		}
		format := python.DetectFormat(body.Filename, body.Content)
		count := 0
		var packages []types.PackageInfo
		switch format {
		case python.FormatUvLock:
			packages = python.ParseUvLock(body.Content)
			count = len(packages)
		case python.FormatRequirements:
			count = python.CountRequirements(body.Content)
		}
		needsCompile := format == python.FormatPyproject
		writeJSON(w, http.StatusOK, map[string]any{
			"format": string(format), "count": count, "packages": packages, "needsCompile": needsCompile,
		})
	})

	r.Post("/api/pip/download", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Content             string `json:"content"`
			RequirementsContent string `json:"requirementsContent"`
			RequirementsPath    string `json:"requirementsPath"`
			Filename            string `json:"filename"`
			OutputDir           string `json:"outputDir"`
			IndexURL            string `json:"indexUrl"`
		}
		readBody(r, &body)
		dl, err := python.ResolveDownloader()
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		content := body.Content
		if content == "" {
			content = body.RequirementsContent
		}
		if content == "" && body.RequirementsPath == "" {
			writeError(w, http.StatusBadRequest,
				"content (requirements.txt / uv.lock / pyproject.toml) or requirementsPath is required")
			return
		}
		config.Save(types.DepSyncConfig{LastPipOutDir: body.OutputDir})

		id := startJob("Download Python packages", func(c *jobCtx) {
			jobs.Emit(c.job, "phase", map[string]string{"name": fmt.Sprintf("Running %s download", dl.Label)})
			dlContent := content
			filename := body.Filename
			if dlContent == "" {
				if data, err := os.ReadFile(body.RequirementsPath); err == nil {
					dlContent = string(data)
				} else {
					dlContent = ""
				}
				filename = body.RequirementsPath
			}
			res, err := python.Download(python.DownloadOptions{
				Content: dlContent, Filename: filename, OutputDir: body.OutputDir,
				Downloader: dl, IndexURL: body.IndexURL,
				OnLog: func(line string) { c.log(line) },
			})
			if err != nil {
				c.emitJobError(
					"Python 包下载出错。",
					"常见原因：requirements/lock 文件格式错误、下载器（uv/pip）调用失败、索引源不可达。\n请查看上方日志中的报错信息，修正输入后点击「重试」。",
					true,
				)
				return
			}
			artifacts := pipScanFiles(body.OutputDir)
			total := res.PackageCount
			if len(artifacts) > total {
				total = len(artifacts)
			}
			jobs.Emit(c.job, "total", map[string]int{"total": total})
			failed := 0
			if res.Code != 0 {
				failed = 1
			}
			jobs.Emit(c.job, "summary", types.JobSummary{OK: len(artifacts), Skipped: 0, Failed: failed, Total: total})
			if res.Error != "" {
				c.log(res.Error, "warn")
			}
			level := "info"
			if res.Code != 0 {
				level = "warn"
			}
			c.log(fmt.Sprintf("[%s] 解析 %d 个包，下载 %d 个文件 → %s",
				res.Format, res.PackageCount, len(artifacts), body.OutputDir), level)
			if res.Code != 0 {
				c.emitJobError(
					"Python 包下载失败（下载器退出码非 0）。",
					"常见原因：包名/版本错误、索引源（index-url）不可达、网络中断。\n请查看上方日志中的报错行；可尝试更换索引源后点击「重试」。",
					true,
				)
			}
		})
		writeJSON(w, http.StatusOK, map[string]string{"jobId": id})
	})

	r.Post("/api/pip/upload", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Dir         string `json:"dir"`
			AKURL       string `json:"akUrl"`
			Repo        string `json:"repo"`
			Token       string `json:"token"`
			Concurrency int    `json:"concurrency"`
		}
		readBody(r, &body)
		id := startJob("Upload Python packages", func(c *jobCtx) {
			files := pipScanFiles(body.Dir)
			if len(files) == 0 {
				c.emitJobError(
					"在所选目录中未找到任何 Python 包（.whl/.tar.gz/.egg 等）。",
					"请确认选择的目录是 pip/uv 下载后的输出目录。",
					true,
				)
				jobs.Emit(c.job, "summary", types.JobSummary{OK: 0, Skipped: 0, Failed: 0, Total: 0})
				return
			}
			jobs.Emit(c.job, "total", map[string]int{"total": len(files)})
			c.log(fmt.Sprintf("Pushing %d packages to repo '%s'", len(files), body.Repo))
			em := newUploadEmitter(c.job, len(files))
			pip.Upload(pip.UploadOptions{
				Dir: body.Dir, AKURL: body.AKURL, Repo: body.Repo, Token: body.Token,
				Concurrency: body.Concurrency, OnProgress: em.onProgress,
			})
			s := em.summary()
			jobs.Emit(c.job, "summary", s)
			c.log(fmt.Sprintf("Upload complete: %d ok, %d skipped, %d failed", s.OK, s.Skipped, s.Failed))
			if s.Failed > 0 {
				c.emitJobError(
					fmt.Sprintf("上传完成，但有 %d 个包失败。", s.Failed),
					"常见原因：AK 未连接/Token 无效、仓库不是 pypi 格式、网络中断。\n请检查日志中带 ✗ 的条目，确认 AK 仓库格式为 pypi 后点击「重试」整体重跑（已上传的会自动跳过）。",
					true,
				)
			}
		})
		writeJSON(w, http.StatusOK, map[string]string{"jobId": id})
	})
}

/* --------------------------------- SSE ---------------------------------- */

// handleSSE streams job events to the browser. Buffered events are replayed,
// then live events are flushed as they arrive.
func handleSSE(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	job := jobs.Get(id)
	if job == nil {
		writeError(w, http.StatusNotFound, "job not found")
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "streaming unsupported")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	sub := newSSESubscriber(w, flusher)
	unsub := jobs.Subscribe(job, sub)

	<-r.Context().Done()
	unsub()
	sub.Close()
}

// sseSubscriber implements jobs.Subscriber over an HTTP response writer.
//
// It is concurrency-safe and tolerates writes after the underlying connection
// has gone away (browser tab closed, navigation, etc.). A write to a dead
// connection would otherwise panic deep inside net/http
// (bufio.(*Writer).Flush → chunkWriter.flush) because the connection's internal
// writer is torn down on close — and that panic kills the whole process since
// it happens on an upload goroutine, not the request goroutine. We prevent
// this by marking the subscriber closed on the first failed write and by
// recovering from any panic during a write.
type sseSubscriber struct {
	w        http.ResponseWriter
	flusher  http.Flusher
	mu       sync.Mutex
	closed   bool
}

func newSSESubscriber(w http.ResponseWriter, f http.Flusher) *sseSubscriber {
	return &sseSubscriber{w: w, flusher: f}
}

func (s *sseSubscriber) Write(payload string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	// A panic can still escape fmt.Fprint / Flush if the response is mid-tear-
	// down (the http response's internal *bufio.Writer becomes nil). Recover
	// and mark this subscriber dead so subsequent Emit calls no-op.
	defer func() {
		if r := recover(); r != nil {
			s.closed = true
		}
	}()
	if _, err := fmt.Fprint(s.w, payload); err != nil {
		// Broken pipe / client gone — stop trying to write to this connection.
		s.closed = true
		return
	}
	s.flusher.Flush()
}

func (s *sseSubscriber) Close() {
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
}

// Closed reports whether the subscriber's connection is gone. Safe for
// concurrent use; jobs.Emit consults this to prune dead subscribers.
func (s *sseSubscriber) Closed() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.closed
}
