package compiler

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/tnkqq/vii/internal/project"
)

func checkFile(path, label string) error {
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("%s: %w", label, err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s: не обычный файл: %s", label, path)
	}
	return nil
}

func checkDir(path, label string) error {
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("%s: %w", label, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("%s: не каталог: %s", label, path)
	}
	return nil
}

func validate(c project.Config, packFR bool) error {
	if runtime.GOOS != "linux" && runtime.GOOS != "windows" {
		return fmt.Errorf("неподдерживаемая ОС: %s", runtime.GOOS)
	}
	for _, item := range []struct{ path, label string }{
		{c.RepoRoot, "Git-проект"}, {c.SourceRoot, "каталог SRC"},
		{c.ResourcesDir, "каталог ресурсов"},
	} {
		if item.path == "" {
			return fmt.Errorf("не задан: %s", item.label)
		}
		if err := checkDir(item.path, item.label); err != nil {
			return err
		}
	}
	if c.Project == "" || c.Output == "" {
		return errors.New("задайте .prj и путь итогового .res")
	}
	if err := checkFile(c.Project, "проект .prj"); err != nil {
		return err
	}
	if !strings.EqualFold(filepath.Ext(c.Project), ".prj") {
		return fmt.Errorf("проект должен иметь расширение .prj")
	}
	if !strings.EqualFold(filepath.Ext(c.Output), ".res") {
		return fmt.Errorf("результат должен иметь расширение .res")
	}
	if c.CompilerFlags.ErrorLevel < 0 || c.CompilerFlags.ErrorLevel > 9 {
		return errors.New("errorLevel должен быть от 0 до 9")
	}
	t := toolchainFor(c)
	if err := checkFile(t.VIP, "компилятор VIP"); err != nil {
		return err
	}
	if packFR {
		if err := checkFile(t.FRRes, "компилятор FR3"); err != nil {
			return err
		}
		if c.FRSource == "" {
			return errors.New("для FR3 задайте каталог шаблонов")
		}
		if err := checkDir(c.FRSource, "каталог FR3"); err != nil {
			return err
		}
		entries, err := os.ReadDir(c.FRSource)
		if err != nil {
			return err
		}
		found := false
		for _, entry := range entries {
			if !entry.IsDir() && strings.EqualFold(filepath.Ext(entry.Name()), ".fr3") {
				found = true
				break
			}
		}
		if !found {
			return errors.New("в каталоге FR3 нет файлов .fr3")
		}
	}
	for _, root := range c.IncludeRoots {
		if err := checkDir(root, "include-каталог"); err != nil {
			return err
		}
	}
	for _, resource := range c.OpenResources {
		if err := checkFile(resource, "ресурс коробки"); err != nil {
			return err
		}
	}
	for _, item := range []struct{ path, label string }{{c.License.LicenseFile, "файл лицензии"}, {c.License.KeyFile, "файл ключа"}} {
		if item.path != "" {
			if err := checkFile(item.path, item.label); err != nil {
				return err
			}
		}
	}
	if runtime.GOOS == "linux" && c.CompatLibDir != "" {
		if err := checkDir(c.CompatLibDir, "compat lib"); err != nil {
			return err
		}
	}
	return nil
}
