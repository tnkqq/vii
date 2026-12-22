//go:build !windows

package compiler

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/text/encoding/charmap"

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

func TestBuildVIPAndFR3AndCleanup(t *testing.T) {
	cfg := fixture(t, `#!/bin/sh
for arg do case "$arg" in /r:*) target=${arg#/r:};; esac; done
printf 'VIP' > "$target"
`)
	cfg.PackFR = true
	var log bytes.Buffer
	if err := Build(context.Background(), cfg, BuildOptions{}, &log); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(cfg.Output)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "VIP+FR3" {
		t.Fatalf("resource = %q", got)
	}
	for _, heading := range []string{"Подготовка", "Компиляция VIP", "Упаковка FR3", "Результат", "ошибок: 0", "предупреждений: 0"} {
		if !strings.Contains(log.String(), heading) {
			t.Fatalf("output missing %q: %s", heading, log.String())
		}
	}
	entries, err := os.ReadDir(filepath.Join(cfg.RepoRoot, "tmp"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("temporary files remain: %v", entries)
	}
}

func TestCompilerDiagnosticErrorKeepsOldResource(t *testing.T) {
	cfg := fixture(t, `#!/bin/sh
for arg do case "$arg" in /r:*) target=${arg#/r:};; esac; done
printf 'new' > "$target"
printf '/src/demo.vip(7) Ошибка: Нет интерфейса\n'
`)
	if err := os.WriteFile(cfg.Output, []byte("old"), 0644); err != nil {
		t.Fatal(err)
	}
	var log bytes.Buffer
	if err := Build(context.Background(), cfg, BuildOptions{}, &log); err == nil {
		t.Fatal("expected diagnostic failure")
	}
	got, err := os.ReadFile(cfg.Output)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "old" {
		t.Fatalf("old resource changed: %q", got)
	}
	if !strings.Contains(log.String(), "ошибок: 1") {
		t.Fatalf("wrong summary: %s", log.String())
	}
}

func TestFailedBuildKeepsOldResourceAndCleansUp(t *testing.T) {
	cfg := fixture(t, "#!/bin/sh\nexit 7\n")
	if err := os.WriteFile(cfg.Output, []byte("old"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := Build(context.Background(), cfg, BuildOptions{}, &bytes.Buffer{}); err == nil {
		t.Fatal("expected compile error")
	}
	got, err := os.ReadFile(cfg.Output)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "old" {
		t.Fatalf("old resource changed: %q", got)
	}
	entries, err := os.ReadDir(filepath.Join(cfg.RepoRoot, "tmp"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("temporary files remain: %v", entries)
	}
}

func TestCFGEncodingAndIncludes(t *testing.T) {
	cfg := fixture(t, "#!/bin/sh\nexit 0\n")
	cfg.Database.Connection = "База"
	cfg.Database.Password = "секрет"
	root := cfg.IncludeRoots[0]
	if err := os.MkdirAll(filepath.Join(root, ".git", "objects"), 0755); err != nil {
		t.Fatal(err)
	}
	includes, err := includeDirs(cfg.IncludeRoots, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range includes {
		if strings.Contains(path, ".git") {
			t.Fatalf("included .git: %s", path)
		}
	}
	data, err := renderCFG(cfg, filepath.Join(cfg.RepoRoot, "tmp", "run"), includes)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := charmap.CodePage866.NewDecoder().Bytes(data)
	if err != nil {
		t.Fatal(err)
	}
	text := string(decoded)
	for _, want := range []string{"Login.Password=секрет\r\n", "DataBaseName=База\r\n",
		"System.OpenResources=" + cfg.OpenResources[0], "Files.TmpFilesDirectory="} {
		if !strings.Contains(text, want) {
			t.Fatalf("cfg missing %q", want)
		}
	}
}
