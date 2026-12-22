package project

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Config contains project settings. Paths are absolute after normalize.
type Config struct {
	RepoRoot      string        `json:"repoRoot"`
	SourceRoot    string        `json:"sourceRoot"`
	ResourcesDir  string        `json:"resourcesDir"`
	Project       string        `json:"project"`
	Output        string        `json:"output"`
	Compiler      string        `json:"compiler,omitempty"`
	FRCompiler    string        `json:"frCompiler,omitempty"`
	CompatLibDir  string        `json:"compatLibDir,omitempty"`
	IncludeRoots  []string      `json:"includeRoots"`
	OpenResources []string      `json:"openResources"`
	RecursiveInc  bool          `json:"recursiveIncludes"`
	PackFR        bool          `json:"packFR"`
	FRSource      string        `json:"frSource,omitempty"`
	CompilerFlags CompilerFlags `json:"compilerFlags"`
	Database      Database      `json:"database"`
	License       License       `json:"license"`
}

type CompilerFlags struct {
	ErrorLevel          int    `json:"errorLevel"`
	Full                bool   `json:"full"`
	Make                bool   `json:"make"`
	Build               bool   `json:"build"`
	ClearResource       bool   `json:"clearResource"`
	WriteToResource     bool   `json:"writeToResource"`
	SubservientResource string `json:"subservientResource"`
	Debug               bool   `json:"debug"`
	LocalDebug          bool   `json:"localDebug"`
	StrictVIP           bool   `json:"strictVIP"`
	WarnNoTables        bool   `json:"warnNoTables"`
	WarnUninitialized   bool   `json:"warnUninitialized"`
}

type Database struct {
	DriverType string `json:"driverType"`
	Connection string `json:"connection"`
	SQLServer  string `json:"sqlServer"`
	ODBCDSN    string `json:"odbcDsn,omitempty"`
	NTSecurity bool   `json:"ntSecurity"`
	UserOffice string `json:"userOffice"`
	UserName   string `json:"userName"`
	Password   string `json:"password"`
}

type License struct {
	TransportType string `json:"transportType"`
	SharedPath    string `json:"sharedPath,omitempty"`
	LicenseFile   string `json:"licenseFile,omitempty"`
	KeyFile       string `json:"keyFile,omitempty"`
}

func DefaultConfig(repo string) Config {
	repo = nearestGitRoot(repo)
	return Config{
		RepoRoot:     repo,
		RecursiveInc: true,
		CompilerFlags: CompilerFlags{ErrorLevel: 3, Full: true, Make: true,
			WriteToResource: true,
			Debug:           true, LocalDebug: true, StrictVIP: true, WarnNoTables: true, WarnUninitialized: true},
		Database: Database{DriverType: "PG90DRV.DLL"},
	}
}

func nearestGitRoot(start string) string {
	output, err := exec.Command("git", "-C", start, "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return start
	}
	return strings.TrimSpace(string(output))
}

func ConfigPath() string {
	if value := os.Getenv("VII_CONFIG"); value != "" {
		return value
	}
	base, err := os.UserConfigDir()
	if err != nil {
		base = ".vii"
	}
	return filepath.Join(base, "vii", "projects.json")
}

func loadConfig(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, err
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("конфигурация %s: %w", path, err)
	}
	if err := cfg.Normalize(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func (c *Config) Normalize() error {
	var err error
	if c.RepoRoot, err = absolute(c.RepoRoot, ""); err != nil {
		return err
	}
	if c.RepoRoot == "" {
		return fmt.Errorf("не задан путь к Git-проекту")
	}
	for _, item := range []struct {
		field *string
		name  string
	}{
		{&c.SourceRoot, "sourceRoot"}, {&c.ResourcesDir, "resourcesDir"},
		{&c.Project, "project"}, {&c.Output, "output"},
		{&c.Compiler, "compiler"}, {&c.FRCompiler, "frCompiler"},
		{&c.CompatLibDir, "compatLibDir"}, {&c.FRSource, "frSource"},
		{&c.License.LicenseFile, "licenseFile"}, {&c.License.KeyFile, "keyFile"},
	} {
		*item.field, err = absolute(*item.field, c.RepoRoot)
		if err != nil {
			return fmt.Errorf("%s: %w", item.name, err)
		}
	}
	for i := range c.IncludeRoots {
		c.IncludeRoots[i], err = absolute(c.IncludeRoots[i], c.RepoRoot)
		if err != nil {
			return err
		}
	}
	for i := range c.OpenResources {
		c.OpenResources[i], err = absolute(c.OpenResources[i], c.ResourcesDir)
		if err != nil {
			return err
		}
	}
	return nil
}

func absolute(value, base string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", nil
	}
	if !filepath.IsAbs(value) {
		value = filepath.Join(base, value)
	}
	return filepath.Abs(value)
}

func Lines(value string) []string {
	var result []string
	for _, line := range strings.Split(strings.ReplaceAll(value, "\r", ""), "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			result = append(result, line)
		}
	}
	return result
}

func JoinLines(values []string) string { return strings.Join(values, "\n") }
