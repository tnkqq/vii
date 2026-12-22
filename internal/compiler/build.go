package compiler

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/tnkqq/vii/internal/project"
)

type BuildOptions struct {
	Output  string
	FR3     *bool
	Verbose bool
}

func runProgram(ctx context.Context, path string, args []string, dir string, env []string, output io.Writer) error {
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Dir, cmd.Env, cmd.Stdout, cmd.Stderr = dir, env, output, output
	cmd.Stdin = os.Stdin
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	return nil
}

func Build(ctx context.Context, c project.Config, opts BuildOptions, output io.Writer) (resultErr error) {
	report := newReporter(output, opts.Verbose)
	defer report.finalize(&resultErr)
	report.section("Подготовка")
	if opts.Output != "" {
		c.Output = opts.Output
	}
	if err := c.Normalize(); err != nil {
		return err
	}
	packFR := c.PackFR
	if opts.FR3 != nil {
		packFR = *opts.FR3
	}
	if err := validate(c, packFR); err != nil {
		return err
	}
	report.detail("Проект", c.Project)
	report.detail("Каталог запуска", filepath.Dir(c.Project))
	report.detail("Результат", c.Output)
	report.detail("FR3", onOff(packFR))
	includes, err := includeDirs(c.IncludeRoots, c.RecursiveInc)
	if err != nil {
		return err
	}
	tmpRoot := filepath.Join(c.RepoRoot, "tmp")
	if info, err := os.Lstat(tmpRoot); err == nil && info.Mode()&os.ModeSymlink != 0 {
		return errors.New("каталог repo/tmp не должен быть символической ссылкой")
	}
	if err := os.MkdirAll(tmpRoot, 0700); err != nil {
		return err
	}
	workDir, err := os.MkdirTemp(tmpRoot, "vii-")
	if err != nil {
		return err
	}
	defer func() {
		if err := os.RemoveAll(workDir); err != nil {
			resultErr = errors.Join(resultErr, fmt.Errorf("не удалось очистить %s: %w", workDir, err))
		}
	}()
	if rel, err := filepath.Rel(workDir, c.Output); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return errors.New("итоговый ресурс не может находиться во временном каталоге")
	}
	data, err := renderCFG(c, workDir, includes)
	if err != nil {
		return err
	}
	cfgPath := filepath.Join(workDir, "compile.cfg")
	if err := os.WriteFile(cfgPath, data, 0600); err != nil {
		return err
	}
	t := toolchainFor(c)
	vip, fr, err := t.prepare(workDir, packFR)
	if err != nil {
		return err
	}
	if vip == t.VIP {
		report.ok("Компилятор готов к запуску")
	} else {
		report.ok("Компилятор подготовлен в repo/tmp")
	}
	resource := filepath.Join(workDir, "result.res")
	outputMode := fs.FileMode(0644)
	if info, err := os.Stat(c.Output); err == nil {
		outputMode = info.Mode().Perm()
	}
	if !c.CompilerFlags.ClearResource && regular(c.Output) {
		if err := copyFile(c.Output, resource, 0600); err != nil {
			return err
		}
	}
	var beforeModTime int64
	if info, err := os.Stat(resource); err == nil {
		beforeModTime = info.ModTime().UnixNano()
	}
	env := libraryEnv(c, t, workDir)
	report.section("Компиляция VIP")
	vipOutput := newDiagnosticWriter(report)
	started := time.Now()
	err = runProgram(ctx, vip, []string{c.Project, "/c:" + cfgPath, "/r:" + resource}, filepath.Dir(c.Project), env, vipOutput)
	vipOutput.Flush()
	report.detail("Время VIP", time.Since(started).Round(time.Millisecond).String())
	if err != nil {
		if report.errors == 0 && !opts.Verbose {
			for _, line := range vipOutput.LastLines() {
				report.note(line)
			}
		}
		return err
	}
	if report.errors > 0 {
		return fmt.Errorf("VIP сообщил об ошибках компиляции")
	}
	if !regular(resource) {
		return errors.New("VIP завершился успешно, но не создал .res")
	}
	if info, err := os.Stat(resource); err == nil && beforeModTime != 0 && info.ModTime().UnixNano() == beforeModTime {
		return errors.New("VIP завершился успешно, но не обновил .res")
	}
	if packFR {
		report.section("Упаковка FR3")
		report.detail("Шаблоны", c.FRSource)
		before, err := os.Stat(resource)
		if err != nil {
			return err
		}
		frOutput := newDiagnosticWriter(report)
		started = time.Now()
		err = runProgram(ctx, fr, []string{"/to", "/r:" + resource, "/source:" + c.FRSource}, workDir, env, frOutput)
		frOutput.Flush()
		report.detail("Время FR3", time.Since(started).Round(time.Millisecond).String())
		if err != nil {
			if report.errors == 0 && !opts.Verbose {
				for _, line := range frOutput.LastLines() {
					report.note(line)
				}
			}
			return err
		}
		if report.errors > 0 {
			return fmt.Errorf("frres сообщил об ошибках")
		}
		after, err := os.Stat(resource)
		if err != nil {
			return err
		}
		if after.ModTime().Equal(before.ModTime()) && after.Size() == before.Size() {
			return errors.New("frres завершился успешно, но не обновил .res")
		}
	}
	info, err := os.Stat(resource)
	if err != nil {
		return err
	}
	if info.Size() == 0 {
		return errors.New("итоговый .res пуст")
	}
	if err := os.Chmod(resource, outputMode); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(c.Output), 0755); err != nil {
		return err
	}
	if err := os.Rename(resource, c.Output); err != nil {
		// Cross-filesystem output paths cannot be renamed from repo/tmp.
		if !isCrossDevice(err) {
			return err
		}
		backup := filepath.Join(workDir, "previous.res")
		hadOld := regular(c.Output)
		if hadOld {
			if err := copyFile(c.Output, backup, outputMode); err != nil {
				return fmt.Errorf("не удалось сохранить прежний ресурс: %w", err)
			}
		}
		if err := copyFile(resource, c.Output, outputMode); err != nil {
			if hadOld {
				if restoreErr := copyFile(backup, c.Output, outputMode); restoreErr != nil {
					return errors.Join(err, fmt.Errorf("не удалось восстановить прежний ресурс: %w", restoreErr))
				}
			} else {
				_ = os.Remove(c.Output)
			}
			return err
		}
	}
	report.section("Результат")
	report.ok(fmt.Sprintf("%s (%d байт)", c.Output, info.Size()))
	return nil
}
