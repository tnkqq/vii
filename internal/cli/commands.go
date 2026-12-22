package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/tnkqq/vii/internal/compiler"
	"github.com/tnkqq/vii/internal/project"
)

func usage(w io.Writer) {
	fmt.Fprintln(w, `vii — сборка VIP на Linux и Windows

Использование:
  vii                     интерактивное меню
  vii configure           настройка выбранного проекта в TUI
  vii projects            список проектов (-add NAME, -use NAME)
  vii components          список компонентов выбранного проекта
  vii build               сборка .prj из текущего каталога
  vii doctor              проверка настроек и зависимостей
  vii show                показать настройки без пароля

У каждой команды есть -config <путь>. Для выбора можно указать:
  -project <имя>          проект из vii projects
  -component <имя|путь>   компонент из vii components
У build также есть:
  -output <путь>          переопределить путь итогового .res
  -fr3 default|on|off     переопределить упаковку FR3
  -verbose                показать информационные сообщения и все предупреждения

По умолчанию проекты хранятся в каталоге настроек пользователя (vii/projects.json).
Путь можно задать через VII_CONFIG.`)
}

// Execute runs the CLI and returns the process exit code.
func Execute(args []string, out, errOut io.Writer) int {
	if err := Run(args, out); err != nil {
		if !compiler.AlreadyReported(err) {
			fmt.Fprintln(errOut, "Ошибка:", err)
		}
		return 1
	}
	return 0
}

// Run executes a CLI command or opens the interactive menu.
func Run(args []string, out io.Writer) error {
	if len(args) == 0 {
		return menu(project.ConfigPath(), out)
	}
	command := args[0]
	if command == "help" || command == "-h" || command == "--help" {
		usage(out)
		return nil
	}
	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	flags.SetOutput(out)
	path := flags.String("config", project.ConfigPath(), "путь к конфигурации")
	var projectName, component *string
	var output, fr3 *string
	var verbose *bool
	if command == "configure" || command == "config" || command == "build" || command == "doctor" || command == "show" || command == "components" {
		projectName = flags.String("project", "", "имя проекта")
	}
	if command == "build" || command == "doctor" {
		component = flags.String("component", "", "имя компонента или путь к .prj")
	}
	var addProject, useProject *string
	if command == "projects" {
		addProject = flags.String("add", "", "добавить проект в TUI")
		useProject = flags.String("use", "", "выбрать проект по умолчанию")
	}
	if command == "build" {
		output = flags.String("output", "", "путь итогового .res")
		fr3 = flags.String("fr3", "default", "default, on, off")
		verbose = flags.Bool("verbose", false, "расширенный вывод компилятора")
	}
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("лишние аргументы: %s", strings.Join(flags.Args(), " "))
	}
	workspace, err := project.LoadWorkspace(*path)
	if err != nil {
		return err
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	switch command {
	case "configure", "config":
		if len(workspace.Projects) == 0 {
			cfg, err := editProject(project.DefaultConfig(cwd))
			if err != nil {
				return err
			}
			name := project.InferredProjectName(cfg.RepoRoot)
			workspace.Projects[name], workspace.Active = cfg, name
			if err := project.SaveWorkspace(*path, workspace); err != nil {
				return err
			}
			fmt.Fprintf(out, "Сохранён проект %s: %s\n", name, *path)
			return nil
		}
		name, cfg, err := workspace.ProjectForDirectory(*projectName, cwd)
		if err != nil {
			return err
		}
		cfg, err = editProject(cfg)
		if err != nil {
			return err
		}
		if err := cfg.Normalize(); err != nil {
			return err
		}
		if err := workspace.CheckUniqueRoot(name, cfg.RepoRoot); err != nil {
			return err
		}
		workspace.Projects[name] = cfg
		if err := project.SaveWorkspace(*path, workspace); err != nil {
			return err
		}
		fmt.Fprintf(out, "Сохранён проект %s: %s\n", name, *path)
		return nil
	case "projects":
		if *addProject != "" && *useProject != "" {
			return errors.New("используйте только один из -add или -use")
		}
		if *addProject != "" {
			name := strings.TrimSpace(*addProject)
			if name == "" {
				return errors.New("задайте имя проекта")
			}
			for existing := range workspace.Projects {
				if strings.EqualFold(existing, name) {
					return fmt.Errorf("проект %s уже существует", existing)
				}
			}
			cfg, err := editProject(project.DefaultConfig(cwd))
			if err != nil {
				return err
			}
			if err := cfg.Normalize(); err != nil {
				return err
			}
			if err := workspace.CheckUniqueRoot(name, cfg.RepoRoot); err != nil {
				return err
			}
			workspace.Projects[name], workspace.Active = cfg, name
			if err := project.SaveWorkspace(*path, workspace); err != nil {
				return err
			}
		}
		if *useProject != "" {
			name, _, err := workspace.SelectProject(*useProject)
			if err != nil {
				return err
			}
			workspace.Active = name
			if err := project.SaveWorkspace(*path, workspace); err != nil {
				return err
			}
		}
		for _, name := range workspace.Names() {
			mark := " "
			if name == workspace.Active {
				mark = "*"
			}
			fmt.Fprintf(out, "%s %-16s %s\n", mark, name, workspace.Projects[name].RepoRoot)
		}
		return nil
	case "components":
		_, cfg, err := workspace.ProjectForDirectory(*projectName, cwd)
		if err != nil {
			return err
		}
		components, err := project.DiscoverComponents(cfg.RepoRoot)
		if err != nil {
			return err
		}
		for _, item := range components {
			fmt.Fprintf(out, "%-22s %s\n", item.Name, item.Key)
		}
		return nil
	case "build":
		_, cfg, err := workspace.ProjectForDirectory(*projectName, cwd)
		if err != nil {
			return err
		}
		cfg, _, err = project.ComponentForDirectory(cfg, *component, cwd)
		if err != nil {
			return err
		}
		var override *bool
		switch *fr3 {
		case "default":
		case "on":
			v := true
			override = &v
		case "off":
			v := false
			override = &v
		default:
			return errors.New("-fr3 принимает default, on или off")
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		return compiler.Build(ctx, cfg, compiler.BuildOptions{Output: *output, FR3: override, Verbose: *verbose}, out)
	case "doctor":
		_, cfg, err := workspace.ProjectForDirectory(*projectName, cwd)
		if err != nil {
			return err
		}
		cfg, _, err = project.ComponentForDirectory(cfg, *component, cwd)
		if err != nil {
			return err
		}
		return compiler.Doctor(cfg, out)
	case "show":
		_, cfg, err := workspace.ProjectForDirectory(*projectName, cwd)
		if err != nil {
			return err
		}
		if cfg.Database.Password != "" {
			cfg.Database.Password = "********"
		}
		data, err := json.MarshalIndent(cfg, "", "  ")
		if err != nil {
			return err
		}
		fmt.Fprintln(out, string(data))
		return nil
	default:
		usage(out)
		return fmt.Errorf("неизвестная команда %q", command)
	}
}
