package compiler

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
)

func CheckDependencies(
	compilerPath string,
	libraryPath []string,
) ([]string, error) {
	var missing []string

	paths := strings.Join(libraryPath, ":")

	current := os.Getenv("LD_LIBRARY_PATH")

	if current != "" {
		if paths != "" {
			paths += ":"
		}
		paths += current
	}

	cmd := exec.Command("ldd", compilerPath)

	cmd.Env = append(
		os.Environ(),
		"LD_LIBRARY_PATH="+paths,
	)

	output, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf(
			"ошибка выполнения ldd: %w: %s",
			err,
			output,
		)
	}
	text := string(output)

	for _, line := range strings.Split(text, "\n") {
		fields := strings.Fields(line)

		if len(fields) >= 4 &&
			fields[1] == "=>" &&
			fields[2] == "not" &&
			fields[3] == "found" {
			missing = append(missing, fields[0])
		}
	}

	return missing, nil
}
