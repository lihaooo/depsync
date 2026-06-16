//go:build e2e

package e2e

import (
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"depsync/internal/akclient"
	"depsync/internal/fsutil"
	"depsync/internal/pip"
)

// TestPip_Roundtrip exercises the full DepSync Python flow end to end:
//
//	download (public internet) → push to AK → install from AK (intranet)
//
// It downloads a tiny pure-Python wheel (six), pushes it to a pypi repo on AK
// via the twine-style upload, then installs it pointing pip's index ONLY at AK.
func TestPip_Roundtrip(t *testing.T) {
	requireAK(t)
	pyBin, err := provisionPip(t)
	if err != nil {
		t.Skip(err.Error())
	}

	repo := createRepo(t, "pypi")
	work := t.TempDir()

	// 1. DOWNLOAD (internet machine): pip download a tiny, stable pure-python pkg.
	outDir := filepath.Join(work, "wheels")
	reqFile := filepath.Join(work, "requirements.txt")
	writeFile(t, reqFile, "six==1.16.0\n")
	if err := run(t, "", pyBin, "-m", "pip", "download", "-r", reqFile, "-d", outDir); err != nil {
		t.Fatalf("pip download failed: %v", err)
	}
	files := fsutil.ScanDir(outDir, pip.DefaultExtensions)
	if len(files) == 0 {
		t.Fatal("pip download produced no wheels/sdists")
	}
	t.Logf("downloaded %d files", len(files))

	// 2. UPLOAD (twine push to AK).
	client := akclient.New(akURL, akToken)
	pushed, skipped, failed := 0, 0, 0
	for _, f := range files {
		r := client.PushPyPI(repo, f.AbsPath)
		if !r.Success {
			failed++
			t.Errorf("push %s failed: %s", f.FileName, r.Error)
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

	// 3. INTRANET INSTALL: a fresh venv whose pip installs ONLY from AK's index.
	installDir := filepath.Join(work, "install-venv")
	if err := run(t, "", pyBin, "-m", "venv", "--system-site-packages", installDir); err != nil {
		t.Fatalf("create install venv failed: %v", err)
	}
	installPy := venvPython(installDir)
	indexURL := akURL + "/pypi/" + repo + "/simple"
	// --no-deps because six has no deps and we want to be sure we don't fall
	// back to the public index for anything.
	if err := run(t, "", installPy, "-m", "pip", "install", "--no-deps",
		"--index-url", indexURL, "six==1.16.0"); err != nil {
		t.Fatalf("intranet `pip install` from AK failed: %v", err)
	}
	if err := run(t, "", installPy, "-c", "import six; print('six', six.__version__)"); err != nil {
		t.Fatalf("import six failed after intranet install: %v", err)
	}
	t.Logf("✅ intranet pip install of six succeeded from AK (no internet)")
}

// provisionPip returns a python binary that has pip available. It prefers a
// direct `python` that actually runs (Windows ships a Microsoft Store stub on
// PATH that isn't real Python), else provisions one via `uv venv --seed`.
func provisionPip(t *testing.T) (string, error) {
	t.Helper()
	// Only trust a python that successfully reports a version.
	for _, name := range []string{"python", "python3"} {
		if p, err := exec.LookPath(name); err == nil {
			if check := exec.Command(p, "--version"); check.Run() == nil {
				return p, nil
			}
		}
	}
	if _, err := exec.LookPath("uv"); err == nil {
		venv := filepath.Join(t.TempDir(), "pipvenv")
		if err := run(t, "", "uv", "venv", "--seed", venv); err != nil {
			return "", &skipErr{"uv venv --seed failed: " + err.Error()}
		}
		return venvPython(venv), nil
	}
	return "", &skipErr{"no working python / uv on PATH; cannot provision pip"}
}

// venvPython returns the python binary path inside a venv (OS-aware).
func venvPython(venv string) string {
	if runtime.GOOS == "windows" {
		return filepath.Join(venv, "Scripts", "python.exe")
	}
	return filepath.Join(venv, "bin", "python")
}

type skipErr struct{ msg string }

func (e *skipErr) Error() string { return e.msg }
