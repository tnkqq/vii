package project

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Workspace keeps separate project profiles in the existing vii config file.
type Workspace struct {
	Active   string            `json:"activeProject"`
	Projects map[string]Config `json:"projects"`
}

func LoadWorkspace(path string) (Workspace, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) && filepath.Base(path) == "projects.json" {
			return importLegacyProfiles(filepath.Dir(path))
		}
		return Workspace{}, err
	}
	var probe map[string]json.RawMessage
	if err := json.Unmarshal(data, &probe); err != nil {
		return Workspace{}, err
	}
	if _, ok := probe["projects"]; !ok {
		var cfg Config
		if err := json.Unmarshal(data, &cfg); err != nil {
			return Workspace{}, err
		}
		if err := cfg.Normalize(); err != nil {
			return Workspace{}, err
		}
		name := InferredProjectName(cfg.RepoRoot)
		return Workspace{Active: name, Projects: map[string]Config{name: cfg}}, nil
	}
	var workspace Workspace
	if err := json.Unmarshal(data, &workspace); err != nil {
		return Workspace{}, err
	}
	if workspace.Projects == nil {
		workspace.Projects = make(map[string]Config)
	}
	for name, cfg := range workspace.Projects {
		if err := cfg.Normalize(); err != nil {
			return Workspace{}, fmt.Errorf("проект %s: %w", name, err)
		}
		workspace.Projects[name] = cfg
	}
	if workspace.Active != "" {
		if _, ok := workspace.Projects[workspace.Active]; !ok {
			return Workspace{}, fmt.Errorf("активный проект %q не найден", workspace.Active)
		}
	}
	return workspace, nil
}

func importLegacyProfiles(dir string) (Workspace, error) {
	workspace := Workspace{Projects: make(map[string]Config)}
	paths, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		return workspace, err
	}
	for _, path := range paths {
		if filepath.Base(path) == "projects.json" {
			continue
		}
		cfg, err := loadConfig(path)
		if err != nil {
			continue
		}
		name := InferredProjectName(cfg.RepoRoot)
		if _, exists := workspace.Projects[name]; exists {
			continue
		}
		workspace.Projects[name] = cfg
		if workspace.Active == "" {
			workspace.Active = name
		}
	}
	return workspace, nil
}

func SaveWorkspace(path string, workspace Workspace) error {
	if workspace.Projects == nil {
		return errors.New("нет проектов для сохранения")
	}
	for name, cfg := range workspace.Projects {
		if err := cfg.Normalize(); err != nil {
			return fmt.Errorf("проект %s: %w", name, err)
		}
		workspace.Projects[name] = cfg
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(workspace, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		return err
	}
	if err := file.Chmod(0600); err != nil {
		file.Close()
		return err
	}
	_, err = file.Write(data)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	return err
}

func InferredProjectName(root string) string {
	name := filepath.Base(root)
	if strings.EqualFold(name, "components") {
		name = filepath.Base(filepath.Dir(root))
	}
	if name == "." || name == "" {
		name = "project"
	}
	return strings.ToUpper(name)
}

func (w Workspace) Names() []string {
	names := make([]string, 0, len(w.Projects))
	for name := range w.Projects {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func (w Workspace) CheckUniqueRoot(name, root string) error {
	for other, cfg := range w.Projects {
		if other != name && cfg.RepoRoot == root {
			return fmt.Errorf("корень %s уже настроен как проект %s", root, other)
		}
	}
	return nil
}

func (w Workspace) SelectProject(name string) (string, Config, error) {
	if name == "" {
		name = w.Active
	}
	if name == "" {
		return "", Config{}, errors.New("нет активного проекта; запустите vii configure")
	}
	for key, cfg := range w.Projects {
		if strings.EqualFold(key, name) {
			return key, cfg, nil
		}
	}
	return "", Config{}, fmt.Errorf("проект %q не найден; используйте vii projects", name)
}

func (w Workspace) ProjectForDirectory(name, cwd string) (string, Config, error) {
	if name != "" {
		return w.SelectProject(name)
	}
	best := ""
	for key, cfg := range w.Projects {
		rel, err := filepath.Rel(cfg.RepoRoot, cwd)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
			continue
		}
		if len(cfg.RepoRoot) > len(best) {
			best = cfg.RepoRoot
			name = key
		}
	}
	return w.SelectProject(name)
}

type Component struct {
	Name string
	Key  string // path to .prj relative to RepoRoot
	Path string
}

func DiscoverComponents(root string) ([]Component, error) {
	var result []Component
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if path != root {
				switch entry.Name() {
				case ".git", ".vii", "tmp", "out", "node_modules", ".venv":
					return filepath.SkipDir
				}
			}
			return nil
		}
		if !strings.EqualFold(filepath.Ext(entry.Name()), ".prj") {
			return nil
		}
		key, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		result = append(result, Component{strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name())), filepath.ToSlash(key), path})
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Key < result[j].Key })
	return result, nil
}

func chooseComponent(cfg Config, query string) (Config, Component, error) {
	components, err := DiscoverComponents(cfg.RepoRoot)
	if err != nil {
		return Config{}, Component{}, err
	}
	if len(components) == 0 {
		return Config{}, Component{}, errors.New("в Git-проекте не найдены .prj")
	}
	if query == "" {
		query = cfg.Project
	}
	if query == "" && len(components) == 1 {
		query = components[0].Key
	}
	var matches []Component
	for _, component := range components {
		if strings.EqualFold(query, component.Name) || strings.EqualFold(filepath.ToSlash(query), component.Key) || query == component.Path {
			matches = append(matches, component)
		}
	}
	if len(matches) == 0 {
		return Config{}, Component{}, fmt.Errorf("компонент %q не найден", query)
	}
	if len(matches) > 1 {
		return Config{}, Component{}, fmt.Errorf("имя %q неоднозначно; укажите относительный путь к .prj", query)
	}
	selected := matches[0]
	defaultComponent := selected.Path == cfg.Project
	cfg.Project = selected.Path
	if !defaultComponent || cfg.FRSource == "" || !directoryExists(cfg.FRSource) {
		cfg.FRSource = filepath.Join(filepath.Dir(selected.Path), "FR3")
	}
	return cfg, selected, nil
}

func directoryExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func ComponentForDirectory(cfg Config, query, cwd string) (Config, Component, error) {
	if query != "" {
		return chooseComponent(cfg, query)
	}
	rel, err := filepath.Rel(cfg.RepoRoot, cwd)
	if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		entries, err := os.ReadDir(cwd)
		if err != nil {
			return Config{}, Component{}, err
		}
		var found []string
		for _, entry := range entries {
			if !entry.IsDir() && strings.EqualFold(filepath.Ext(entry.Name()), ".prj") {
				found = append(found, filepath.Join(cwd, entry.Name()))
			}
		}
		if len(found) == 1 {
			return chooseComponent(cfg, found[0])
		}
		if len(found) > 1 {
			return Config{}, Component{}, errors.New("в текущем каталоге несколько .prj; укажите -component")
		}
	}
	return chooseComponent(cfg, "")
}
