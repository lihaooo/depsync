package maven

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"depsync/internal/types"
)

func TestResolvePomDirectory(t *testing.T) {
	dir := t.TempDir()
	if got := ResolvePom(dir); got != filepath.Join(dir, "pom.xml") {
		t.Errorf("got %q", got)
	}
}

func TestResolvePomXmlFilePassthrough(t *testing.T) {
	file := filepath.Join(t.TempDir(), "pom.xml")
	if got := ResolvePom(file); got != file {
		t.Errorf("got %q, want passthrough %q", got, file)
	}
}

func TestResolvePomUpperCaseXml(t *testing.T) {
	file := "/some/path/my.POM.XML"
	if got := ResolvePom(file); got != file {
		t.Errorf("uppercase .xml should pass through; got %q", got)
	}
}

func TestMavenSettingsXML(t *testing.T) {
	xml := mavenSettingsXML("https://mirror.example.com/maven2")
	if !strings.Contains(xml, "<mirrorOf>*</mirrorOf>") {
		t.Errorf("missing mirrorOf: %q", xml)
	}
	if !strings.Contains(xml, "https://mirror.example.com/maven2") {
		t.Errorf("missing mirror url: %q", xml)
	}
	if !strings.Contains(xml, "<mirrors>") || !strings.Contains(xml, "</mirrors>") {
		t.Errorf("missing mirrors block: %q", xml)
	}
}

func TestDefaultExtensionsComplete(t *testing.T) {
	want := map[string]bool{
		".jar": true, ".war": true, ".ear": true, ".pom": true, ".xml": true,
		".sha1": true, ".md5": true, ".sha256": true, ".sha512": true,
	}
	for _, ext := range DefaultExtensions {
		if !want[ext] {
			t.Errorf("unexpected extension %q", ext)
		}
	}
	for ext := range want {
		found := false
		for _, e := range DefaultExtensions {
			if e == ext {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("missing extension %q", ext)
		}
	}
}

func TestDownloadCreatesOutputDir(t *testing.T) {
	// We can't run real mvn, but we can verify Download creates the output dir
	// before invoking the binary. A missing mvnBin causes Stream to return -1
	// without panicking; the output dir must still exist afterwards.
	root := t.TempDir()
	out := filepath.Join(root, "newout")
	_ = os.WriteFile(filepath.Join(root, "pom.xml"), []byte("<project/>"), 0o644)
	Download(DownloadOptions{
		PomPath:   filepath.Join(root, "pom.xml"),
		OutputDir: out,
		MvnBin:    "no-such-mvn-binary",
	})
	if info, err := os.Stat(out); err != nil || !info.IsDir() {
		t.Errorf("output dir not created: %v", err)
	}
}

// TestIsArtifactFileExcludesMavenMetadata reproduces the bug where
// `org/codehaus/mojo/maven-metadata-aliyunmaven.xml` was uploaded and Artifact
// Keeper rejected it with "Invalid Maven filename: expected to start with
// codehaus-mojo". Group/version-level metadata and provenance markers must be
// excluded; real artifacts must be kept.
func TestIsArtifactFileExcludesMavenMetadata(t *testing.T) {
	excluded := []string{
		// The exact filename from the reported error.
		"maven-metadata-aliyunmaven.xml",
		"maven-metadata-central.xml",
		"maven-metadata-local.xml",
		"resolver-metadata.xml",
		"tracking.xml",
		"_remote.repositories",
		"_maven.repositories",
		"guava-32.1.3-jre.jar.lastUpdated",
		"MAVEN-METADATA-aliyun.xml", // case-insensitive prefix
	}
	for _, name := range excluded {
		if isArtifactFile(name) {
			t.Errorf("isArtifactFile(%q) = true, want false (should be excluded)", name)
		}
	}

	kept := []string{
		"guava-32.1.3-jre.jar",
		"guava-32.1.3-jre.pom",
		"guava-32.1.3-jre-sources.jar",
		"guava-32.1.3-jre.jar.sha1",
		"guava-32.1.3-jre.jar.sha256",
		// A real artifact that happens to use .xml is still kept.
		"some-artifact-1.0.xml",
	}
	for _, name := range kept {
		if !isArtifactFile(name) {
			t.Errorf("isArtifactFile(%q) = false, want true (real artifact)", name)
		}
	}
}

// TestFilterArtifactsDropsMetadata confirms the scan → filter pipeline excludes
// metadata files while preserving real artifacts.
func TestFilterArtifactsDropsMetadata(t *testing.T) {
	in := []types.ScanFile{
		{FileName: "maven-metadata-aliyunmaven.xml", RelPath: "org/codehaus/mojo/maven-metadata-aliyunmaven.xml"},
		{FileName: "guava-32.1.3-jre.jar", RelPath: "com/google/guava/guava/32.1.3-jre/guava-32.1.3-jre.jar"},
		{FileName: "guava-32.1.3-jre.pom", RelPath: "com/google/guava/guava/32.1.3-jre/guava-32.1.3-jre.pom"},
		{FileName: "_remote.repositories", RelPath: "com/google/guava/guava/32.1.3-jre/_remote.repositories"},
	}
	out := filterArtifacts(in)
	if len(out) != 2 {
		names := make([]string, len(out))
		for i, f := range out {
			names[i] = f.FileName
		}
		t.Fatalf("filterArtifacts kept %d files %v, want 2", len(out), names)
	}
	for _, f := range out {
		if strings.Contains(f.FileName, "metadata") || strings.HasPrefix(f.FileName, "_") {
			t.Errorf("metadata leaked through filter: %q", f.FileName)
		}
	}
}
