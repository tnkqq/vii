package compiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/text/encoding/charmap"

	"github.com/tnkqq/vii/internal/project"
)

func TestWindowsToolchainAndPreparation(t *testing.T) {
	root := t.TempDir()
	exe := filepath.Join(root, "SRC", "Atlantis", "exe")
	for _, dir := range []string{exe, filepath.Join(exe, "Support")} {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	for _, path := range []string{
		filepath.Join(exe, "vip.exe"), filepath.Join(exe, "frres.exe"),
		filepath.Join(exe, "compdata.res"), filepath.Join(exe, "Support", "Support.res"),
		filepath.Join(exe, "vision_w.dll"),
	} {
		if err := os.WriteFile(path, []byte(filepath.Base(path)), 0644); err != nil {
			t.Fatal(err)
		}
	}
	cfg := project.Config{SourceRoot: filepath.Join(root, "SRC")}
	chain := toolchainForOS(cfg, "windows")
	if chain.VIP != filepath.Join(exe, "vip.exe") || chain.FRRes != filepath.Join(exe, "frres.exe") {
		t.Fatalf("wrong Windows compilers: %+v", chain)
	}
	if !chain.ready() {
		t.Fatal("standard Atlantis layout must run directly")
	}
	work := filepath.Join(root, "tmp", "vii-test")
	if err := os.MkdirAll(work, 0755); err != nil {
		t.Fatal(err)
	}
	vip, fr, err := chain.prepare(work, true)
	if err != nil || vip != chain.VIP || fr != chain.FRRes {
		t.Fatalf("direct preparation: vip=%s fr=%s err=%v", vip, fr, err)
	}
	entries, err := os.ReadDir(work)
	if err != nil || len(entries) != 0 {
		t.Fatalf("standard layout created temporary files: %v, %v", entries, err)
	}
	custom := filepath.Join(root, "custom-vip.exe")
	if err := os.WriteFile(custom, []byte("custom"), 0644); err != nil {
		t.Fatal(err)
	}
	cfg.Compiler = custom
	chain = toolchainForOS(cfg, "windows")
	vip, fr, err = chain.prepare(work, true)
	if err != nil {
		t.Fatal(err)
	}
	if vip != filepath.Join(work, "vip.exe") || fr != filepath.Join(work, "frres.exe") {
		t.Fatalf("custom compilers were not staged: %s, %s", vip, fr)
	}
	for _, path := range []string{vip, fr, filepath.Join(work, "compdata.res"),
		filepath.Join(work, "Support", "Support.res"), filepath.Join(work, "vision_w.dll")} {
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() {
			t.Fatalf("expected copied file %s: %v", path, err)
		}
	}
}

func TestCP866CompilerDiagnostics(t *testing.T) {
	encoded, err := charmap.CodePage866.NewEncoder().Bytes([]byte("demo.vip(7) Ошибка: Нет интерфейса\n"))
	if err != nil {
		t.Fatal(err)
	}
	var output strings.Builder
	report := newReporter(&output, false)
	writer := newDiagnosticWriter(report)
	if _, err := writer.Write(encoded); err != nil {
		t.Fatal(err)
	}
	writer.Flush()
	if report.errors != 1 || !strings.Contains(output.String(), "Нет интерфейса") {
		t.Fatalf("CP866 diagnostic not decoded: %s", output.String())
	}
}
