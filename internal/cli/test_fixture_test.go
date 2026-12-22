//go:build !windows

package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tnkqq/vii/internal/project"
)

func fixture(t *testing.T, vipScript string) project.Config {
	t.Helper()
	repo := t.TempDir()
	src := filepath.Join(repo, "SRC")
	exe := filepath.Join(src, "Atlantis", "exe")
	lib := filepath.Join(exe, "linux", "lib")
	for _, dir := range []string{lib, filepath.Join(exe, "Support"),
		filepath.Join(repo, "CompSrc", "Demo"), filepath.Join(repo, "box-res"),
		filepath.Join(repo, "CompSrc", "Demo", "FR3")} {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	files := map[string]string{
		filepath.Join(lib, "vip"): vipScript,
		filepath.Join(lib, "frres"): `#!/bin/sh
for arg do case "$arg" in /r:*) target=${arg#/r:};; esac; done
printf '+FR3' >> "$target"
`,
		filepath.Join(exe, "compdata.res"):                        "data",
		filepath.Join(exe, "Support", "Support.res"):              "support",
		filepath.Join(lib, "libvision_w.so"):                      "library",
		filepath.Join(repo, "CompSrc", "Demo", "Demo.prj"):        "#component Demo",
		filepath.Join(repo, "box-res", "L_Common.res"):            "resource",
		filepath.Join(repo, "CompSrc", "Demo", "FR3", "form.fr3"): "form",
	}
	for path, value := range files {
		mode := os.FileMode(0644)
		if strings.HasSuffix(path, "/vip") || strings.HasSuffix(path, "/frres") {
			mode = 0755
		}
		if err := os.WriteFile(path, []byte(value), mode); err != nil {
			t.Fatal(err)
		}
	}
	cfg := project.DefaultConfig(repo)
	cfg.SourceRoot = src
	cfg.ResourcesDir = filepath.Join(repo, "box-res")
	cfg.Project = filepath.Join(repo, "CompSrc", "Demo", "Demo.prj")
	cfg.Output = filepath.Join(repo, "result.res")
	cfg.FRSource = filepath.Join(repo, "CompSrc", "Demo", "FR3")
	cfg.IncludeRoots = []string{filepath.Join(repo, "CompSrc")}
	cfg.OpenResources = []string{filepath.Join(repo, "box-res", "L_Common.res")}
	return cfg
}

func saveProjectFixture(t *testing.T, path string, cfg project.Config) {
	t.Helper()
	if err := project.SaveWorkspace(path, project.Workspace{
		Active: "test", Projects: map[string]project.Config{"test": cfg},
	}); err != nil {
		t.Fatal(err)
	}
}
