package python

import (
	"strings"
	"testing"
)

func TestDetectFormatByFilename(t *testing.T) {
	cases := []struct {
		filename string
		want     Format
	}{
		{"requirements.txt", FormatRequirements},
		{"requirements-dev.txt", FormatRequirements},
		{"uv.lock", FormatUvLock},
		{"some.lock", FormatUvLock}, // .lock + valid uv content (set below)
		{"pyproject.toml", FormatPyproject},
		{"my-pyproject.toml", FormatPyproject},
	}
	// For .lock cases we need uv-lock-shaped content.
	uvContent := `{"packages":[{"name":"x","version":"1.0.0"}]}`
	reqContent := "requests==2.0\n"
	for _, tc := range cases {
		content := reqContent
		if tc.want == FormatUvLock {
			content = uvContent
		}
		if got := DetectFormat(tc.filename, content); got != tc.want {
			t.Errorf("DetectFormat(%q) = %s, want %s", tc.filename, got, tc.want)
		}
	}
}

func TestDetectFormatRequirementsContent(t *testing.T) {
	content := "requests==2.31.0\nnumpy\n# comment\nflask>=2.0"
	if got := DetectFormat("", content); got != FormatRequirements {
		t.Errorf("got %s, want requirements", got)
	}
}

func TestDetectFormatUvLockByContent(t *testing.T) {
	content := `{"version":1,"packages":[{"name":"requests","version":"2.31.0"}]}`
	if got := DetectFormat("", content); got != FormatUvLock {
		t.Errorf("got %s, want uv-lock", got)
	}
}

func TestDetectFormatUvLockNotJsonReturnsRequirements(t *testing.T) {
	// A .lock file that isn't valid uv-lock JSON falls through to requirements.
	content := "not json"
	if got := DetectFormat("foo.lock", content); got != FormatRequirements {
		t.Errorf("got %s, want requirements (fallback)", got)
	}
}

func TestDetectFormatPyprojectBySection(t *testing.T) {
	content := strings.Join([]string{
		"[project]",
		"name = \"mypkg\"",
		"version = \"1.0.0\"",
		"",
		"[build-system]",
		"requires = [\"setuptools\"]",
	}, "\n")
	if got := DetectFormat("", content); got != FormatPyproject {
		t.Errorf("got %s, want pyproject", got)
	}
}

func TestParseUvLockBasic(t *testing.T) {
	content := `{"packages":[{"name":"requests","version":"2.31.0"},{"name":"numpy","version":"1.26.0"}]}`
	pkgs := ParseUvLock(content)
	if len(pkgs) != 2 {
		t.Fatalf("got %d packages: %+v", len(pkgs), pkgs)
	}
	if pkgs[0].Name != "requests" || pkgs[0].Version != "2.31.0" {
		t.Errorf("pkgs[0] = %+v", pkgs[0])
	}
}

func TestParseUvLockSkipsLocalSources(t *testing.T) {
	content := `{"packages":[
		{"name":"local-pkg","version":"0.1.0","source":{"directory":"."}},
		{"name":"git-pkg","version":"1.0.0","source":{"git":"https://github.com/x/y"}},
		{"name":"editable","version":"0.0.1","source":{"editable":"."}},
		{"name":"virtual","version":"0.0.1","source":{"virtual":"."}},
		{"name":"path-pkg","version":"2.0.0","source":{"path":"./local"}},
		{"name":"registry-pkg","version":"3.1.0"}
	]}`
	pkgs := ParseUvLock(content)
	if len(pkgs) != 1 {
		t.Fatalf("got %d packages (should skip all but registry-pkg): %+v", len(pkgs), pkgs)
	}
	if pkgs[0].Name != "registry-pkg" || pkgs[0].Version != "3.1.0" {
		t.Errorf("pkgs[0] = %+v", pkgs[0])
	}
}

func TestParseUvLockInvalidJson(t *testing.T) {
	if pkgs := ParseUvLock("not json"); len(pkgs) != 0 {
		t.Errorf("got %v, want empty", pkgs)
	}
}

func TestParseUvLockSkipsMissingNameOrVersion(t *testing.T) {
	content := `{"packages":[
		{"name":"no-version"},
		{"version":"1.0.0"},
		{"name":"good","version":"1.0.0"}
	]}`
	pkgs := ParseUvLock(content)
	if len(pkgs) != 1 || pkgs[0].Name != "good" {
		t.Fatalf("got %+v", pkgs)
	}
}

func TestCountRequirementsBasic(t *testing.T) {
	content := strings.Join([]string{
		"requests==2.31.0",
		"numpy",
		"# this is a comment",
		"flask>=2.0",
		"-r other-requirements.txt",
		"",
		"   ",
	}, "\n")
	// 3 real requirements (requests, numpy, flask); comment/option/blank skipped.
	if got := CountRequirements(content); got != 3 {
		t.Errorf("got %d, want 3", got)
	}
}

func TestCountRequirementsEmpty(t *testing.T) {
	if got := CountRequirements(""); got != 0 {
		t.Errorf("got %d", got)
	}
	if got := CountRequirements("# only comments\n# more"); got != 0 {
		t.Errorf("got %d", got)
	}
}

func TestCountRequirementsOnlyOptions(t *testing.T) {
	content := "--index-url https://x\n--find-links ./wheels"
	if got := CountRequirements(content); got != 0 {
		t.Errorf("got %d, want 0", got)
	}
}

func TestLooksLikeUvLock(t *testing.T) {
	good := `{"packages":[]}`
	bad := `{not json`
	nonObj := `"hello"`
	if !looksLikeUvLock(good) {
		t.Error("valid uv.lock JSON should match")
	}
	if looksLikeUvLock(bad) {
		t.Error("invalid JSON should not match")
	}
	if looksLikeUvLock(nonObj) {
		t.Error("non-object JSON should not match")
	}
}

func TestFormatStringValues(t *testing.T) {
	// Sanity-check the Format constants match their TS string counterparts.
	if string(FormatUvLock) != "uv-lock" {
		t.Error("FormatUvLock wrong")
	}
	if string(FormatRequirements) != "requirements" {
		t.Error("FormatRequirements wrong")
	}
	if string(FormatPyproject) != "pyproject" {
		t.Error("FormatPyproject wrong")
	}
}
