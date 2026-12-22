//go:build !windows

package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConfigPermissionsAndRedaction(t *testing.T) {
	cfg := fixture(t, "#!/bin/sh\nexit 0\n")
	cfg.Database.Password = "secret"
	path := filepath.Join(cfg.RepoRoot, ".vii", "config.json")
	saveProjectFixture(t, path, cfg)
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("mode = %o", info.Mode().Perm())
	}
	var output bytes.Buffer
	if err := Run([]string{"show", "-config", path}, &output); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(output.String(), "secret") {
		t.Fatal("password leaked by show")
	}
}

func TestCLIOutputAndFR3Override(t *testing.T) {
	cfg := fixture(t, `#!/bin/sh
for arg do case "$arg" in /r:*) target=${arg#/r:};; esac; done
printf 'VIP' > "$target"
`)
	cfg.PackFR = true
	path := filepath.Join(cfg.RepoRoot, ".vii", "config.json")
	saveProjectFixture(t, path, cfg)
	result := filepath.Join(cfg.RepoRoot, "custom.res")
	var output bytes.Buffer
	if err := Run([]string{"build", "-config", path, "-fr3", "off", "-output", result}, &output); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(result)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "VIP" {
		t.Fatalf("FR3 override failed: %q", got)
	}
}
