package compiler

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"sort"
	"strings"

	"golang.org/x/text/encoding/charmap"
	"github.com/tnkqq/vii/internal/project"
)

func includeDirs(roots []string, recursive bool) ([]string, error) {
	seen := make(map[string]bool)
	var dirs []string
	add := func(path string) {
		if !seen[path] {
			seen[path] = true
			dirs = append(dirs, path)
		}
	}
	for _, root := range roots {
		if !recursive {
			add(root)
			continue
		}
		err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !entry.IsDir() {
				return nil
			}
			if path != root {
				switch entry.Name() {
				case ".git", ".vii", "tmp", "node_modules", ".venv":
					return filepath.SkipDir
				}
			}
			add(path)
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	sort.Strings(dirs)
	return dirs, nil
}

func onOff(v bool) string {
	if v {
		return "On"
	}
	return "Off"
}
func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}
func trueFalse(v bool) string {
	if v {
		return "true"
	}
	return "false"
}

func configLine(key, value string) (string, error) {
	if strings.ContainsAny(key+value, "\r\n\x00") {
		return "", fmt.Errorf("перенос строки в параметре %s", key)
	}
	return key + "=" + value, nil
}

// renderCFG mirrors the Atlantis 12.19 settings used in the SPBM Linux workflow.
func renderCFG(c project.Config, workDir string, includes []string) ([]byte, error) {
	f := c.CompilerFlags
	var out []string
	add := func(key, value string) error {
		line, err := configLine(key, value)
		if err == nil {
			out = append(out, line)
		}
		return err
	}
	for _, item := range []struct{ key, value string }{
		{"Compilers.ErrorLevel", fmt.Sprint(f.ErrorLevel)},
		{"Compilers.Full", onOff(f.Full)}, {"Compilers.Make", onOff(f.Make)},
		{"Compilers.Build", onOff(f.Build)}, {"Compilers.ClearResource", onOff(f.ClearResource)},
		{"Compilers.WriteToResource", onOff(f.WriteToResource)},
		{"Vip.Debug", fmt.Sprint(boolInt(f.Debug))}, {"Vip.LocalDebug", fmt.Sprint(boolInt(f.LocalDebug))},
		{"Vip.StrictVip", trueFalse(f.StrictVIP)},
		{"Vip.NoTablesInComponent", onOff(!f.WarnNoTables)},
		{"Vip.InitVarWarnings", trueFalse(f.WarnUninitialized)},
		{"Files.TmpFilesDirectory", workDir}, {"Files.LogFilesDirectory", workDir},
		{"Files.OutputFilesDirectory", workDir},
	} {
		if err := add(item.key, item.value); err != nil {
			return nil, err
		}
	}
	if f.SubservientResource != "" {
		if err := add("Compilers.SubServientResource", "'"+f.SubservientResource+"'"); err != nil {
			return nil, err
		}
	}
	if c.License.TransportType != "" {
		if err := add("HardwareKey.TransportType", c.License.TransportType); err != nil {
			return nil, err
		}
	}
	for _, item := range []struct{ key, value string }{
		{"HardwareKey.SharedPath", c.License.SharedPath},
		{"LicParam.LicFileName", c.License.LicenseFile}, {"LicParam.KeyFileName", c.License.KeyFile},
	} {
		if item.value != "" {
			if err := add(item.key, `"`+item.value+`"`); err != nil {
				return nil, err
			}
		}
	}
	for _, dir := range includes {
		if strings.ContainsAny(dir, "\r\n\x00\"") {
			return nil, fmt.Errorf("недопустимый include-путь: %q", dir)
		}
		out = append(out, `/i:"`+dir+`";`)
	}
	for _, resource := range c.OpenResources {
		if err := add("System.OpenResources", resource); err != nil {
			return nil, err
		}
	}
	if c.Database.Connection != "" {
		db := c.Database
		if db.DriverType == "" {
			return nil, errors.New("не задан драйвер БД")
		}
		for _, item := range []struct{ key, value string }{
			{"Login.NTSecurity", fmt.Sprint(boolInt(db.NTSecurity))},
			{"Login.UserOffice", db.UserOffice}, {"Login.UserName", db.UserName},
			{"Login.Password", db.Password},
		} {
			if err := add(item.key, item.value); err != nil {
				return nil, err
			}
		}
		out = append(out, "[DataBase]")
		for _, item := range []struct{ key, value string }{
			{"DataBaseDriver", db.DriverType}, {"DataBaseName", db.Connection},
			{"InstanceName", db.Connection},
		} {
			if err := add(item.key, item.value); err != nil {
				return nil, err
			}
		}
		out = append(out, "[SQLDriver]")
		if err := add("SQLServer", db.SQLServer); err != nil {
			return nil, err
		}
		dsn := db.ODBCDSN
		if dsn == "" {
			dsn = db.SQLServer
		}
		if err := add("ODBC_DSN", dsn); err != nil {
			return nil, err
		}
	}
	encoded, err := charmap.CodePage866.NewEncoder().Bytes([]byte(strings.Join(out, "\r\n") + "\r\n"))
	if err != nil {
		return nil, fmt.Errorf("cfg нельзя записать в CP866: %w", err)
	}
	return encoded, nil
}
