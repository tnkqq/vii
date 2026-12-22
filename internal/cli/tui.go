package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"

	"github.com/charmbracelet/huh"

	"github.com/tnkqq/vii/internal/compiler"
	"github.com/tnkqq/vii/internal/project"
)

func editProject(cfg project.Config) (project.Config, error) {
	compilerHint := "SRC/Atlantis/exe/linux/lib/vip"
	if runtime.GOOS == "windows" {
		compilerHint = `SRC\Atlantis\exe\vip.exe`
	}
	if cfg.SourceRoot != "" && len(cfg.IncludeRoots) == 0 {
		cfg.IncludeRoots = []string{filepath.Join(cfg.RepoRoot, "CompSrc"),
			filepath.Join(cfg.SourceRoot, "Inc"), filepath.Join(cfg.SourceRoot, "CompSrc"),
			filepath.Join(cfg.SourceRoot, "Components"), filepath.Join(cfg.SourceRoot, "Atlantis")}
	}
	includeText := project.JoinLines(cfg.IncludeRoots)
	resourcesText := project.JoinLines(cfg.OpenResources)
	errorLevel := strconv.Itoa(cfg.CompilerFlags.ErrorLevel)
	f := cfg.CompilerFlags
	db := cfg.Database
	lic := cfg.License
	form := huh.NewForm(
		huh.NewGroup(
			huh.NewInput().Title("Git-проект: корень репозитория").Value(&cfg.RepoRoot),
			huh.NewInput().Title("Коробка: каталог SRC (CompSrc и Atlantis)").Value(&cfg.SourceRoot),
			huh.NewInput().Title("Каталог готовых ERP .res").Value(&cfg.ResourcesDir),
			huh.NewInput().Title("Компонент по умолчанию: путь к .prj").Value(&cfg.Project),
			huh.NewInput().Title("Итоговый .res для всего проекта").Value(&cfg.Output),
		).Title("Проект и коробка"),
		huh.NewGroup(
			huh.NewInput().Title("Путь к vip (пусто = "+compilerHint+")").Value(&cfg.Compiler),
			huh.NewInput().Title("Путь к frres (пусто = из Atlantis)").Value(&cfg.FRCompiler),
			huh.NewInput().Title("Каталог compat lib (только Linux, если нужен)").Value(&cfg.CompatLibDir),
			huh.NewText().Title("Корни include, по одному пути в строке").Value(&includeText),
			huh.NewConfirm().Title("Включать подкаталоги include?").Value(&cfg.RecursiveInc),
			huh.NewText().Title("Готовые .res для System.OpenResources, по одному пути").Value(&resourcesText),
		).Title("Пути компилятора и зависимости"),
		huh.NewGroup(
			huh.NewInput().Title("ErrorLevel (0–9)").Value(&errorLevel).Validate(func(s string) error {
				n, err := strconv.Atoi(s)
				if err != nil || n < 0 || n > 9 {
					return fmt.Errorf("введите число от 0 до 9")
				}
				return nil
			}),
			huh.NewConfirm().Title("Полная компиляция (Full)").Value(&f.Full),
			huh.NewConfirm().Title("Обрабатывать #make (Make)").Value(&f.Make),
			huh.NewConfirm().Title("Build: использовать все файлы").Value(&f.Build),
			huh.NewConfirm().Title("Очищать ресурс перед компиляцией").Value(&f.ClearResource),
			huh.NewConfirm().Title("Записывать в ресурс").Value(&f.WriteToResource),
			huh.NewInput().Title("SubServientResource (необязательно)").Value(&f.SubservientResource),
		).Title("Режим сборки"),
		huh.NewGroup(
			huh.NewConfirm().Title("Отладочная информация").Value(&f.Debug),
			huh.NewConfirm().Title("Локальная отладочная информация").Value(&f.LocalDebug),
			huh.NewConfirm().Title("Строгий VIP").Value(&f.StrictVIP),
			huh.NewConfirm().Title("Предупреждать об отсутствии таблиц").Value(&f.WarnNoTables),
			huh.NewConfirm().Title("Предупреждать о неинициализированных переменных").Value(&f.WarnUninitialized),
			huh.NewConfirm().Title("Компилировать FR3 (fr.packFR)").Value(&cfg.PackFR),
			huh.NewInput().Title("FR3 для компонента по умолчанию (прочие: <компонент>/FR3)").Value(&cfg.FRSource),
		).Title("VIP и FR3"),
		huh.NewGroup(
			huh.NewInput().Title("Транспорт лицензии").Value(&lic.TransportType),
			huh.NewInput().Title("Общий путь лицензии").Value(&lic.SharedPath),
			huh.NewInput().Title("Файл лицензии").Value(&lic.LicenseFile),
			huh.NewInput().Title("Файл ключа").Value(&lic.KeyFile),
		).Title("Лицензия"),
		huh.NewGroup(
			huh.NewInput().Title("Драйвер БД").Value(&db.DriverType),
			huh.NewInput().Title("Идентификатор подключения (пусто = без БД)").Value(&db.Connection),
			huh.NewInput().Title("SQLServer").Value(&db.SQLServer),
			huh.NewInput().Title("ODBC DSN (пусто = SQLServer)").Value(&db.ODBCDSN),
			huh.NewConfirm().Title("NTSecurity").Value(&db.NTSecurity),
			huh.NewInput().Title("Офис пользователя").Value(&db.UserOffice),
			huh.NewInput().Title("Имя пользователя").Value(&db.UserName),
			huh.NewInput().Title("Пароль БД (хранится в настройках пользователя)").EchoMode(huh.EchoModePassword).Value(&db.Password),
		).Title("База данных"),
	)
	if err := form.Run(); err != nil {
		return project.Config{}, err
	}
	cfg.IncludeRoots = project.Lines(includeText)
	if len(cfg.IncludeRoots) == 0 {
		for _, candidate := range []string{
			filepath.Join(cfg.RepoRoot, "CompSrc"),
			filepath.Join(cfg.SourceRoot, "Inc"),
			filepath.Join(cfg.SourceRoot, "CompSrc"),
			filepath.Join(cfg.SourceRoot, "Components"),
			filepath.Join(cfg.SourceRoot, "Atlantis"),
		} {
			if info, err := os.Stat(candidate); err == nil && info.IsDir() {
				cfg.IncludeRoots = append(cfg.IncludeRoots, candidate)
			}
		}
	}
	cfg.OpenResources = project.Lines(resourcesText)
	if cfg.PackFR && cfg.FRSource == "" {
		cfg.FRSource = filepath.Join(filepath.Dir(cfg.Project), "FR3")
	}
	cfg.CompilerFlags = f
	cfg.Database = db
	cfg.License = lic
	cfg.CompilerFlags.ErrorLevel, _ = strconv.Atoi(errorLevel)
	return cfg, nil
}

func menu(path string, out io.Writer) error {
	for {
		workspace, err := project.LoadWorkspace(path)
		if err != nil {
			return err
		}
		cwd, err := os.Getwd()
		if err != nil {
			return err
		}
		effectiveName, _, _ := workspace.ProjectForDirectory("", cwd)
		var choice string
		err = huh.NewSelect[string]().Title("vii — проект: "+effectiveName).Options(
			huh.NewOption("Компилировать", "build"),
			huh.NewOption("Выбрать компонент", "component"),
			huh.NewOption("Выбрать проект", "project"),
			huh.NewOption("Добавить проект", "add"),
			huh.NewOption("Настроить проект", "configure"),
			huh.NewOption("Проверить окружение", "doctor"),
			huh.NewOption("Выход", "exit"),
		).Value(&choice).Run()
		if err != nil {
			return err
		}
		switch choice {
		case "exit":
			return nil
		case "configure", "doctor", "build":
			err = Run([]string{choice, "-config", path}, out)
		case "project":
			var selected string
			var options []huh.Option[string]
			for _, name := range workspace.Names() {
				options = append(options, huh.NewOption(name+" — "+workspace.Projects[name].RepoRoot, name))
			}
			if len(options) == 0 {
				err = errors.New("сначала добавьте проект")
				break
			}
			err = huh.NewSelect[string]().Title("Выберите проект").Options(options...).Value(&selected).Run()
			if err == nil {
				workspace.Active = selected
				err = project.SaveWorkspace(path, workspace)
			}
		case "component":
			name, cfg, selectErr := workspace.ProjectForDirectory("", cwd)
			if selectErr != nil {
				err = selectErr
				break
			}
			components, selectErr := project.DiscoverComponents(cfg.RepoRoot)
			if selectErr != nil {
				err = selectErr
				break
			}
			var options []huh.Option[string]
			for _, item := range components {
				options = append(options, huh.NewOption(item.Name+" — "+item.Key, item.Path))
			}
			if len(options) == 0 {
				err = errors.New("в проекте нет .prj")
				break
			}
			var selected string
			err = huh.NewSelect[string]().Title("Выберите компонент").Options(options...).Value(&selected).Run()
			if err == nil {
				cfg.Project = selected
				cfg.FRSource = filepath.Join(filepath.Dir(selected), "FR3")
				workspace.Projects[name] = cfg
				workspace.Active = name
				err = project.SaveWorkspace(path, workspace)
			}
		case "add":
			var name string
			err = huh.NewInput().Title("Имя нового проекта").Value(&name).Run()
			if err == nil {
				err = Run([]string{"projects", "-config", path, "-add", name}, out)
			}
		}
		if err != nil && !compiler.AlreadyReported(err) {
			fmt.Fprintln(out, "Ошибка:", err)
		}
	}
}
