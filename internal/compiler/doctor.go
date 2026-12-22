package compiler

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/tnkqq/vii/internal/project"
)

// Doctor validates the configured Atlantis paths without running a compilation.
func Doctor(cfg project.Config, out io.Writer) (resultErr error) {
	report := newReporter(out, false)
	defer report.finalize(&resultErr)
	report.section("Проверка окружения")
	if err := validate(cfg, cfg.PackFR); err != nil {
		return err
	}
	t := toolchainFor(cfg)
	report.ok("Проект, компилятор и ресурсы найдены")
	if _, err := os.Stat(filepath.Join(cfg.RepoRoot, ".git")); err != nil {
		report.warning("В указанном каталоге проекта нет .git")
	}
	needsStage := !t.ready() || (cfg.PackFR && filepath.Dir(t.FRRes) != filepath.Dir(t.VIP))
	if needsStage {
		visionName := "libvision_w.so"
		if runtime.GOOS == "windows" {
			visionName = "vision_w.dll"
		}
		for _, item := range []struct{ path, label string }{{t.Compdata, "compdata.res"}, {t.Support, "Support.res"}, {t.Vision, visionName}} {
			if err := checkFile(item.path, item.label); err != nil {
				return err
			}
		}
		report.note("При сборке компилятор будет временно подготовлен в repo/tmp")
	}
	if runtime.GOOS == "linux" {
		paths := []string{t.AtlantisLib, t.AtlantisExe, cfg.ResourcesDir}
		if cfg.CompatLibDir != "" {
			paths = append(paths, cfg.CompatLibDir)
		}
		missing, err := CheckDependencies(t.VIP, paths)
		if err != nil {
			return err
		}
		if len(missing) > 0 {
			return fmt.Errorf("не найдены библиотеки VIP: %s", strings.Join(missing, ", "))
		}
		if cfg.PackFR {
			missing, err = CheckDependencies(t.FRRes, paths)
			if err != nil {
				return err
			}
			if len(missing) > 0 {
				return fmt.Errorf("не найдены библиотеки FR3: %s", strings.Join(missing, ", "))
			}
		}
		report.ok("Динамические библиотеки найдены")
	} else {
		report.note("DLL Windows будут загружены при запуске компилятора")
	}
	report.note("Компиляция не запускалась")
	return nil
}
