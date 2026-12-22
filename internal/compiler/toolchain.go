package compiler

import (
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/tnkqq/vii/internal/project"
)

type toolchain struct {
	OS                                   string
	VIP, FRRes, AtlantisExe, AtlantisLib string
	Compdata, Support, Vision            string
}

func toolchainFor(c project.Config) toolchain {
	return toolchainForOS(c, runtime.GOOS)
}

func toolchainForOS(c project.Config, goos string) toolchain {
	exe := filepath.Join(c.SourceRoot, "Atlantis", "exe")
	lib := filepath.Join(exe, "linux", "lib")
	vip, fr := c.Compiler, c.FRCompiler
	if goos == "windows" {
		if vip == "" {
			vip = filepath.Join(exe, "vip.exe")
		}
		if fr == "" {
			fr = filepath.Join(exe, "frres.exe")
		}
		return toolchain{goos, vip, fr, exe, exe,
			filepath.Join(exe, "compdata.res"),
			filepath.Join(exe, "Support", "Support.res"),
			filepath.Join(exe, "vision_w.dll")}
	}
	if vip == "" {
		vip = filepath.Join(lib, "vip")
	}
	if fr == "" {
		fr = filepath.Join(lib, "frres")
	}
	return toolchain{goos, vip, fr, exe, lib,
		filepath.Join(exe, "compdata.res"),
		filepath.Join(exe, "Support", "Support.res"),
		filepath.Join(lib, "libvision_w.so")}
}

func copyFile(src, dst string, mode fs.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	return err
}

func (t toolchain) prepare(workDir string, packFR bool) (string, string, error) {
	if t.OS == "windows" {
		return t.prepareWindows(workDir, packFR)
	}
	return t.prepareLinux(workDir, packFR)
}

func (t toolchain) prepareLinux(workDir string, packFR bool) (string, string, error) {
	// An already prepared compiler can be used without copying it.
	base := filepath.Dir(t.VIP)
	if regular(filepath.Join(base, "compdata.res")) && regular(filepath.Join(base, "support.res")) && regular(filepath.Join(base, "libvision_w.so")) {
		if !packFR || filepath.Dir(t.FRRes) == base {
			return t.VIP, t.FRRes, nil
		}
	}
	for _, item := range []struct{ src, dst string }{
		{t.Compdata, "compdata.res"}, {t.Support, "support.res"}, {t.Vision, "libvision_w.so"},
	} {
		if err := checkFile(item.src, item.dst); err != nil {
			return "", "", err
		}
		if err := os.Symlink(item.src, filepath.Join(workDir, item.dst)); err != nil {
			return "", "", err
		}
	}
	vip := filepath.Join(workDir, "vip")
	if err := copyFile(t.VIP, vip, 0700); err != nil {
		return "", "", err
	}
	fr := t.FRRes
	if packFR {
		fr = filepath.Join(workDir, "frres")
		if err := copyFile(t.FRRes, fr, 0700); err != nil {
			return "", "", err
		}
	}
	return vip, fr, nil
}

func (t toolchain) ready() bool {
	base := filepath.Dir(t.VIP)
	if t.OS == "windows" {
		return regular(filepath.Join(base, "compdata.res")) &&
			(regular(filepath.Join(base, "Support", "Support.res")) || regular(filepath.Join(base, "support.res"))) &&
			regular(filepath.Join(base, "vision_w.dll"))
	}
	return regular(filepath.Join(base, "compdata.res")) &&
		regular(filepath.Join(base, "support.res")) && regular(filepath.Join(base, "libvision_w.so"))
}

func (t toolchain) prepareWindows(workDir string, packFR bool) (string, string, error) {
	if t.ready() && (!packFR || filepath.Dir(t.FRRes) == filepath.Dir(t.VIP)) {
		return t.VIP, t.FRRes, nil
	}
	for _, item := range []struct{ src, dst string }{
		{t.Compdata, filepath.Join(workDir, "compdata.res")},
		{t.Support, filepath.Join(workDir, "Support", "Support.res")},
		{t.Vision, filepath.Join(workDir, "vision_w.dll")},
	} {
		if err := checkFile(item.src, filepath.Base(item.dst)); err != nil {
			return "", "", err
		}
		if err := os.MkdirAll(filepath.Dir(item.dst), 0700); err != nil {
			return "", "", err
		}
		if err := copyFile(item.src, item.dst, 0600); err != nil {
			return "", "", err
		}
	}
	vip := filepath.Join(workDir, "vip.exe")
	if err := copyFile(t.VIP, vip, 0700); err != nil {
		return "", "", err
	}
	fr := t.FRRes
	if packFR {
		fr = filepath.Join(workDir, "frres.exe")
		if err := copyFile(t.FRRes, fr, 0700); err != nil {
			return "", "", err
		}
	}
	return vip, fr, nil
}

func regular(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func libraryEnv(c project.Config, t toolchain, workDir string) []string {
	if t.OS == "windows" {
		paths := []string{workDir, filepath.Dir(t.VIP), filepath.Dir(t.FRRes), t.AtlantisExe, c.ResourcesDir}
		if current := os.Getenv("PATH"); current != "" {
			paths = append(paths, current)
		}
		return replaceEnv(os.Environ(), "PATH", strings.Join(paths, string(os.PathListSeparator)), true,
			"TMP="+workDir, "TEMP="+workDir)
	}
	paths := []string{workDir, t.AtlantisLib, t.AtlantisExe, c.ResourcesDir}
	if c.CompatLibDir != "" {
		paths = append(paths, c.CompatLibDir)
	}
	if current := os.Getenv("LD_LIBRARY_PATH"); current != "" {
		paths = append(paths, current)
	}
	return replaceEnv(os.Environ(), "LD_LIBRARY_PATH", strings.Join(paths, string(os.PathListSeparator)), false, "TMPDIR="+workDir)
}

func replaceEnv(env []string, key, value string, fold bool, extra ...string) []string {
	var result []string
	for _, item := range env {
		name, _, _ := strings.Cut(item, "=")
		if (fold && strings.EqualFold(name, key)) || (!fold && name == key) {
			continue
		}
		if fold && (strings.EqualFold(name, "TMP") || strings.EqualFold(name, "TEMP")) {
			continue
		}
		result = append(result, item)
	}
	return append(result, append([]string{key + "=" + value}, extra...)...)
}
