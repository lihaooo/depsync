//go:build e2e

package e2e

import (
	"path/filepath"
	"testing"

	"depsync/internal/akclient"
	"depsync/internal/fsutil"
	"depsync/internal/golang"
)

// TestGo_Roundtrip exercises the full DepSync Go flow end to end:
//
//	download (public internet) → push to AK → install from AK (intranet)
//
// It uses a small, stable dependency (golang.org/x/mod). The download step uses
// goproxy.cn (the same mirror DepSync's UI offers) so it works in networks where
// proxy.golang.org is blocked. The "intranet install" step points GOPROXY ONLY
// at the AK repo (no `,direct`), proving the pushed artifacts are usable offline.
func TestGo_Roundtrip(t *testing.T) {
	requireAK(t)
	requireBin(t, "go")
	const (
		depModule = "golang.org/x/mod"
		depVer    = "v0.17.0"
		proxy     = "https://goproxy.cn,direct"
	)

	repo := createRepo(t, "go")
	work := t.TempDir()

	// 1. A throwaway module that requires one small dependency.
	modDir := filepath.Join(work, "proj")
	writeFile(t, filepath.Join(modDir, "go.mod"), joinLines(
		"module e2e-go-probe",
		"",
		"go 1.22",
		"",
		"require "+depModule+" "+depVer,
	))
	writeFile(t, filepath.Join(modDir, "main.go"), joinLines(
		"package main",
		"",
		`import _ "`+depModule+`/modfile"`,
		"",
		"func main() {}",
	))

	// 2. DOWNLOAD (internet machine): populate the proxy cache tree.
	cacheDir := filepath.Join(work, "gocache")
	dl := golang.Download(golang.DownloadOptions{
		ProjectDir: modDir,
		OutputDir:  cacheDir,
		Goproxy:    proxy,
		GoBin:      "go",
	})
	if dl.Code != 0 {
		t.Fatalf("go mod download failed (code %d): %s", dl.Code, dl.Error)
	}
	if len(dl.Artifacts) == 0 {
		t.Fatal("download produced no proxy artifacts")
	}
	t.Logf("downloaded %d proxy files", len(dl.Artifacts))

	// 3. UPLOAD (push to AK).
	client := akclient.New(akURL, akToken)
	pushed, skipped, failed := 0, 0, 0
	for _, f := range dl.Artifacts {
		r := client.PushGo(repo, f.AbsPath, f.DirPath)
		if !r.Success {
			failed++
			t.Errorf("push %s failed: %s", f.RelPath, r.Error)
		} else if r.Skipped {
			skipped++
		} else {
			pushed++
		}
	}
	t.Logf("pushed=%d skipped=%d failed=%d", pushed, skipped, failed)
	if failed > 0 {
		t.Fatalf("%d push failures", failed)
	}
	if pushed+skipped == 0 {
		t.Fatal("nothing was pushed or skipped")
	}

	// 4. INTRANET INSTALL: GOPROXY points ONLY at AK (no direct fallback).
	//    A clean cache + a fresh `go mod download` must succeed purely from AK.
	intranetCache := filepath.Join(work, "gocache-ak")
	installDir := filepath.Join(work, "install-proj")
	writeFile(t, filepath.Join(installDir, "go.mod"), joinLines(
		"module e2e-go-install",
		"",
		"go 1.22",
		"",
		"require "+depModule+" "+depVer,
	))
	writeFile(t, filepath.Join(installDir, "main.go"), joinLines(
		"package main",
		"",
		`import _ "`+depModule+`/modfile"`,
		"",
		"func main() {}",
	))
	goproxy := akURL + "/go/" + repo
	// On an intranet machine the public checksum DB (sum.golang.org) is
	// unreachable, so it must be disabled — exactly as a real AK consumer would.
	err := runEnv(t, installDir, map[string]string{
		"GOPROXY":    goproxy,
		"GOMODCACHE": intranetCache,
		"GOFLAGS":    "-mod=mod",
		"GOSUMDB":    "off",
		"GONOSUMDB":  "*",
	}, "go", "mod", "download")
	if err != nil {
		t.Fatalf("intranet `go mod download` from AK failed: %v", err)
	}
	artifacts := fsutil.ScanDir(intranetCache, golang.ProxyExts)
	if len(artifacts) == 0 {
		t.Fatal("intranet cache is empty after install — AK did not serve the module")
	}
	t.Logf("✅ intranet install pulled %d files from AK (no internet)", len(artifacts))
}

func joinLines(parts ...string) string {
	out := ""
	for i, p := range parts {
		if i > 0 {
			out += "\n"
		}
		out += p
	}
	return out + "\n"
}
