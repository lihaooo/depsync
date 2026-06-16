//go:build e2e

package e2e

import (
	"os"
	"path/filepath"
	"testing"

	"depsync/internal/npm"
	"depsync/internal/types"
)

// TestNpm_Roundtrip exercises the full DepSync npm flow end to end:
//
//	download (public internet) → publish to AK → install from AK (intranet)
//
// It packs a tiny, stable package (is-odd) from the public registry, publishes
// it to an npm repo on AK via `npm publish`, then installs it pointing npm's
// registry ONLY at AK.
func TestNpm_Roundtrip(t *testing.T) {
	requireAK(t)
	requireBin(t, "npm")

	repo := createRepo(t, "npm")
	work := t.TempDir()

	// 1. DOWNLOAD (internet machine): npm pack the closure of a tiny package.
	//    is-odd@3.0.1 depends on is-number@^6.0.0, so we pack BOTH — exactly as
	//    a real DepSync user would after parsing a package-lock.json. Publishing
	//    only the top-level package would leave transitive deps unresolvable on
	//    the intranet.
	const (
		topPkg = "is-odd"
		topVer = "3.0.1"
		depPkg = "is-number"
		depVer = "6.0.0"
	)
	outDir := filepath.Join(work, "tgz")
	packages := []types.PackageInfo{
		{Name: topPkg, Version: topVer},
		{Name: depPkg, Version: depVer},
	}
	registry := os.Getenv("NPM_REGISTRY")
	if registry == "" {
		registry = "https://registry.npmjs.org"
	}
	summary := npm.Download(npm.DownloadOptions{
		Packages:    packages,
		OutputDir:   outDir,
		Registry:    registry,
		NpmBin:      "npm",
		Concurrency: 2,
	})
	if summary.OK == 0 {
		t.Fatalf("npm pack produced nothing (ok=%d skipped=%d failed=%d)", summary.OK, summary.Skipped, summary.Failed)
	}
	t.Logf("downloaded: ok=%d skipped=%d failed=%d", summary.OK, summary.Skipped, summary.Failed)

	// 2. UPLOAD (npm publish to AK — registers the packument so it's installable).
	registryURL := akURL + "/npm/" + repo + "/"
	var published, skipped, failed int
	npm.Upload(npm.UploadOptions{
		InputDir: outDir,
		AKURL:    akURL,
		Repo:     repo,
		Token:    akToken,
		Method:   "publish",
		NpmBin:   "npm",
		OnProgress: func(r types.UploadResult) {
			if !r.Success {
				failed++
				t.Errorf("publish %s failed: %s", r.File, r.Error)
			} else if r.Skipped {
				skipped++
			} else {
				published++
			}
		},
	})
	t.Logf("published=%d skipped=%d failed=%d", published, skipped, failed)
	if failed > 0 {
		t.Fatalf("%d publish failures", failed)
	}
	if published+skipped == 0 {
		t.Fatal("nothing was published or skipped")
	}

	// 3. INTRANET INSTALL: npm install --registry <AK npm repo>, isolated cache.
	installDir := filepath.Join(work, "install-proj")
	writeFile(t, filepath.Join(installDir, "package.json"),
		`{"name":"e2e-npm-install","version":"1.0.0","dependencies":{"`+topPkg+`":"`+topVer+`"}}`)
	cacheDir := filepath.Join(work, "npm-cache")
	err := runEnv(t, installDir, map[string]string{
		"npm_config_registry": registryURL,
		"npm_config_cache":    cacheDir,
		"npm_config_offline":  "false",
	}, "npm", "install", "--no-audit", "--no-fund", "--loglevel=error")
	if err != nil {
		t.Fatalf("intranet `npm install` from AK failed: %v", err)
	}
	// Verify the top package is resolvable: npm view <pkg> version against AK only.
	if err := runEnv(t, installDir, map[string]string{
		"npm_config_registry": registryURL,
		"npm_config_cache":    cacheDir,
	}, "npm", "view", topPkg, "version"); err != nil {
		t.Fatalf("intranet `npm view` from AK failed: %v", err)
	}
	// Confirm both the top package and its transitive dep landed in node_modules.
	for _, name := range []string{topPkg, depPkg} {
		if _, err := os.Stat(filepath.Join(installDir, "node_modules", name, "package.json")); err != nil {
			t.Fatalf("%s not in node_modules after install: %v", name, err)
		}
	}
	t.Logf("✅ intranet npm install of %s(+%s) succeeded from AK (no internet)", topPkg, depPkg)
}
