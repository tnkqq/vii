package compiler

import (
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/mattn/go-isatty"
	"golang.org/x/text/encoding/charmap"
)

const warningLimit = 20

var ansiEscape = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]`)

type reportedError struct{ error }

// AlreadyReported reports whether a diagnostic has already been printed.
func AlreadyReported(err error) bool {
	var reported reportedError
	return errors.As(err, &reported)
}

type reporter struct {
	out           io.Writer
	color         bool
	verbose       bool
	errors        int
	warnings      int
	warningsShown int
}

func newReporter(out io.Writer, verbose bool) *reporter {
	color := false
	if file, ok := out.(*os.File); ok && os.Getenv("NO_COLOR") == "" && os.Getenv("TERM") != "dumb" {
		color = isatty.IsTerminal(file.Fd())
	}
	return &reporter{out: out, color: color, verbose: verbose}
}

func (r *reporter) paint(code, value string) string {
	if !r.color {
		return value
	}
	return "\x1b[" + code + "m" + value + "\x1b[0m"
}

func (r *reporter) section(title string) {
	fmt.Fprintf(r.out, "\n%s\n", r.paint("1;36", "◆ "+title))
}

func (r *reporter) detail(label, value string) {
	fmt.Fprintf(r.out, "  %s %s\n", r.paint("2", label+":"), value)
}

func (r *reporter) ok(message string) {
	fmt.Fprintf(r.out, "  %s %s\n", r.paint("32", "✓"), message)
}

func (r *reporter) warning(message string) {
	r.warnings++
	if r.verbose || r.warningsShown < warningLimit {
		fmt.Fprintf(r.out, "  %s %s\n", r.paint("33", "⚠"), message)
		r.warningsShown++
	}
}

func (r *reporter) problem(message string) {
	r.errors++
	fmt.Fprintf(r.out, "  %s %s\n", r.paint("31", "✗"), message)
}

func (r *reporter) note(message string) {
	fmt.Fprintf(r.out, "  %s %s\n", r.paint("2", "·"), message)
}

func (r *reporter) finalize(result *error) {
	if *result != nil {
		if r.errors == 0 {
			r.problem((*result).Error())
		} else {
			r.note("Операция остановлена: " + (*result).Error())
		}
	}
	if omitted := r.warnings - r.warningsShown; omitted > 0 {
		r.note(fmt.Sprintf("Скрыто предупреждений: %d; для полного вывода используйте -verbose", omitted))
	}
	errorColor, warningColor := "31", "33"
	if r.errors == 0 {
		errorColor = "32"
	}
	if r.warnings == 0 {
		warningColor = "32"
	}
	fmt.Fprintf(r.out, "\n%s  %s  %s\n",
		r.paint("1", "Итог:"),
		r.paint(errorColor, fmt.Sprintf("ошибок: %d", r.errors)),
		r.paint(warningColor, fmt.Sprintf("предупреждений: %d", r.warnings)))
	if *result != nil {
		*result = reportedError{*result}
	}
}

// diagnosticWriter drops progress frames while retaining every diagnostic.
// Atlantis updates its progress line with carriage returns and backspaces.
type diagnosticWriter struct {
	report  *reporter
	pending []byte
	tail    []string
}

func newDiagnosticWriter(report *reporter) *diagnosticWriter {
	return &diagnosticWriter{report: report}
}

func (d *diagnosticWriter) Write(data []byte) (int, error) {
	for _, ch := range data {
		switch ch {
		case '\r', '\n':
			d.flushLine()
		case '\b':
			if len(d.pending) > 0 {
				d.pending = d.pending[:len(d.pending)-1]
			}
		default:
			if ch >= 32 || ch == '\t' || ch == 0x1b {
				d.pending = append(d.pending, ch)
			}
		}
	}
	return len(data), nil
}

func (d *diagnosticWriter) Flush() { d.flushLine() }

func (d *diagnosticWriter) LastLines() []string { return d.tail }

func (d *diagnosticWriter) flushLine() {
	if len(d.pending) == 0 {
		return
	}
	line := decodeCompilerOutput(d.pending)
	line = strings.TrimSpace(ansiEscape.ReplaceAllString(line, ""))
	d.pending = d.pending[:0]
	if line == "" {
		return
	}
	lower := strings.ToLower(line)
	switch {
	case strings.Contains(lower, "предупреждение:"):
		d.report.warning(diagnosticText(line, "Предупреждение:"))
	case strings.Contains(lower, "warning:"):
		d.report.warning(diagnosticText(line, "warning:"))
	case strings.Contains(lower, "ошибка:"):
		d.report.problem(diagnosticText(line, "Ошибка:"))
	case strings.Contains(lower, "error:"):
		d.report.problem(diagnosticText(line, "error:"))
	case strings.HasPrefix(lower, "ошибка "), strings.HasPrefix(lower, "error "):
		d.report.problem(line)
	default:
		if !progressLine(line) {
			if len(d.tail) == 5 {
				d.tail = d.tail[1:]
			}
			d.tail = append(d.tail, line)
			if d.report.verbose {
				d.report.note(line)
			}
		}
	}
}

func decodeCompilerOutput(data []byte) string {
	if utf8.Valid(data) {
		return string(data)
	}
	decoded, err := charmap.CodePage866.NewDecoder().Bytes(data)
	if err != nil {
		return strings.ToValidUTF8(string(data), "")
	}
	return string(decoded)
}

func diagnosticText(line, marker string) string {
	index := strings.Index(strings.ToLower(line), strings.ToLower(marker))
	if index < 0 {
		return line
	}
	message := strings.TrimSpace(line[index+len(marker):])
	prefix := strings.TrimSpace(line[:index])
	if prefix != "" && (strings.Contains(prefix, ".vip(") || strings.Contains(prefix, ".vpp(") || strings.Contains(prefix, ".vih(") || strings.Contains(strings.ToLower(prefix), ".inc(")) {
		return prefix + " — " + message
	}
	return message
}

func progressLine(line string) bool {
	if strings.HasPrefix(line, "Использую ресурс:") || strings.HasPrefix(line, "Подключаемся к базе") {
		return true
	}
	if strings.HasPrefix(line, "Идет загрузка таблицы") || strings.HasPrefix(line, "Ідет загрузка таблицы") {
		return true
	}
	if strings.HasPrefix(line, "████") || strings.HasPrefix(line, "▒▒▒▒") {
		return true
	}
	return false
}
