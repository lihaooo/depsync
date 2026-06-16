//go:build e2e

package e2e

import (
	"path/filepath"
	"testing"

	"depsync/internal/akclient"
	"depsync/internal/fsutil"
	"depsync/internal/maven"
)

// TestMaven_Roundtrip exercises the full DepSync Maven flow end to end:
//
//	download (public internet) → push to AK → resolve from AK (intranet)
//
// It uses a single small dependency (commons-lang3). The intranet step runs mvn
// with a settings.xml mirror that redirects ALL requests to the AK maven repo,
// proving the pushed artifacts are usable on an offline machine.
func TestMaven_Roundtrip(t *testing.T) {
	requireAK(t)
	requireBin(t, "mvn", "java")

	repo := createRepo(t, "maven")
	work := t.TempDir()

	// 1. A minimal pom that depends on one small, stable artifact.
	dep := struct{ G, A, V string }{"org.apache.commons", "commons-lang3", "3.14.0"}
	pomDir := filepath.Join(work, "proj")
	pomPath := filepath.Join(pomDir, "pom.xml")
	writeFile(t, pomPath, joinLines(
		`<?xml version="1.0" encoding="UTF-8"?>`,
		`<project xmlns="http://maven.apache.org/POM/4.0.0"`,
		`         xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance"`,
		`         xsi:schemaLocation="http://maven.apache.org/POM/4.0.0 http://maven.apache.org/xsd/maven-4.0.0.xsd">`,
		`    <modelVersion>4.0.0</modelVersion>`,
		`    <groupId>e2e</groupId>`,
		`    <artifactId>maven-probe</artifactId>`,
		`    <version>1.0.0</version>`,
		`    <dependencies>`,
		`        <dependency>`,
		`            <groupId>`+dep.G+`</groupId>`,
		`            <artifactId>`+dep.A+`</artifactId>`,
		`            <version>`+dep.V+`</version>`,
		`        </dependency>`,
		`    </dependencies>`,
		`</project>`,
	))

	// 2. DOWNLOAD (internet machine): mvn dependency:go-offline into a local repo.
	outDir := filepath.Join(work, "localrepo")
	dl := maven.Download(maven.DownloadOptions{
		PomPath:   pomPath,
		OutputDir: outDir,
		MvnBin:    "mvn",
	})
	if dl.Code != 0 {
		t.Fatalf("mvn dependency:go-offline failed (code %d): %s", dl.Code, dl.Error)
	}
	if len(dl.Artifacts) == 0 {
		t.Fatal("download produced no artifacts")
	}
	t.Logf("downloaded %d artifacts", len(dl.Artifacts))

	// 3. UPLOAD (push to AK), preserving GAV layout.
	client := akclient.New(akURL, akToken)
	pushed, skipped, failed := 0, 0, 0
	for _, f := range dl.Artifacts {
		r := client.PushMaven(repo, f.AbsPath, f.DirPath)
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

	// 4. INTRANET RESOLVE: a settings.xml mirror redirects ALL of Maven to AK.
	//    A fresh empty local repo + `mvn dependency:get` must fetch from AK only.
	intranetRepo := filepath.Join(work, "localrepo-ak")
	settings := joinLines(
		`<settings xmlns="http://maven.apache.org/SETTINGS/1.2.0"`,
		`        xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance"`,
		`        xsi:schemaLocation="http://maven.apache.org/SETTINGS/1.2.0 https://maven.apache.org/xsd/settings-1.2.0.xsd">`,
		`    <mirrors>`,
		`        <mirror>`,
		`            <id>ak-intranet</id>`,
		`            <mirrorOf>*</mirrorOf>`,
		`            <name>Artifact Keeper intranet</name>`,
		`            <url>`+akURL+"/maven/"+repo+`</url>`,
		`        </mirror>`,
		`    </mirrors>`,
		`</settings>`,
	)
	settingsPath := filepath.Join(work, "settings.xml")
	writeFile(t, settingsPath, settings)

	err := run(t, "", "mvn",
		"-s", settingsPath,
		"-Dmaven.repo.local="+intranetRepo,
		"dependency:get",
		"-Dartifact="+dep.G+":"+dep.A+":"+dep.V,
		"--no-transfer-progress",
	)
	if err != nil {
		t.Fatalf("intranet `mvn dependency:get` from AK failed: %v", err)
	}
	// Verify the jar + pom landed in the intranet local repo.
	artifacts := fsutil.ScanDir(intranetRepo, maven.DefaultExtensions)
	if len(artifacts) == 0 {
		t.Fatal("intranet local repo is empty — AK did not serve the artifact")
	}
	t.Logf("✅ intranet resolve pulled %d files from AK (no internet)", len(artifacts))
}
