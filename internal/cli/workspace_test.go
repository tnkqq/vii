//go:build !windows

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tnkqq/vii/internal/compiler"
	"github.com/tnkqq/vii/internal/project"
)

func TestLegacyProfileMigration(t *testing.T) {
	cfg := fixture(t, "#!/bin/sh\nexit 0\n")
	path := filepath.Join(t.TempDir(), "legacy.json")
	data, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	workspace, err := project.LoadWorkspace(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(workspace.Projects) != 1 || workspace.Active == "" {
		t.Fatalf("migration: %+v", workspace)
	}
	workspace.Projects["SECOND"] = project.DefaultConfig(t.TempDir())
	newPath := filepath.Join(t.TempDir(), "projects.json")
	if err := project.SaveWorkspace(newPath, workspace); err != nil {
		t.Fatal(err)
	}
	loaded, err := project.LoadWorkspace(newPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Projects) != 2 {
		t.Fatalf("projects: %+v", loaded.Projects)
	}
	if err := Run([]string{"projects", "-config", newPath, "-use", "SECOND"}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	loaded, err = project.LoadWorkspace(newPath)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Active != "SECOND" {
		t.Fatalf("active project: %s", loaded.Active)
	}
}

func TestComponentFromCurrentDirectoryKeepsProjectResource(t *testing.T) {
	cfg := fixture(t, `#!/bin/sh
for arg do case "$arg" in /r:*) target=${arg#/r:};; esac; done
printf '%s' "$PWD" > "$target"
`)
	componentDir := filepath.Join(cfg.RepoRoot, "CompSrc", "Other")
	if err := os.MkdirAll(componentDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(componentDir, "Other.prj"), []byte("#component Other"), 0644); err != nil {
		t.Fatal(err)
	}
	workspace := project.Workspace{Active: "SECOND", Projects: map[string]project.Config{"FIRST": cfg, "SECOND": project.DefaultConfig(t.TempDir())}}
	name, selected, err := workspace.ProjectForDirectory("", componentDir)
	if err != nil || name != "FIRST" {
		t.Fatalf("project: %q, %v", name, err)
	}
	selected, component, err := project.ComponentForDirectory(selected, "", componentDir)
	if err != nil {
		t.Fatal(err)
	}
	if component.Name != "Other" || selected.Project != filepath.Join(componentDir, "Other.prj") {
		t.Fatalf("component: %+v", component)
	}
	if selected.Output != cfg.Output {
		t.Fatalf("output changed: %s", selected.Output)
	}
	if selected.FRSource != filepath.Join(componentDir, "FR3") {
		t.Fatalf("FR3 source: %s", selected.FRSource)
	}
	if err := compiler.Build(context.Background(), selected, compiler.BuildOptions{}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(cfg.Output)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != componentDir {
		t.Fatalf("compiler cwd: %q", data)
	}
	configFile := filepath.Join(t.TempDir(), "projects.json")
	if err := project.SaveWorkspace(configFile, workspace); err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if err := Run([]string{"build", "-config", configFile, "-project", "FIRST", "-component", "Other"}, &output); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "Результат: "+cfg.Output) {
		t.Fatalf("resource path changed: %s", output.String())
	}
}
