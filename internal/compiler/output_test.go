package compiler

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
)

func TestDiagnosticWriterIgnoresProgressAndCountsMessages(t *testing.T) {
	var output bytes.Buffer
	report := newReporter(&output, false)
	writer := newDiagnosticWriter(report)
	raw := "Подключаемся к базе ███\rИспользую ресурс: /box/L_Common.res\r" +
		"/src/report.vip(15) Предупреждение: Неявная таблица (стр.15, поз.2 в /src/report.vip)\r\n" +
		"/src/report.vip(22) Ошибка: Нет интерфейса (стр.22, поз.1 в /src/report.vip)\n"
	for _, part := range []string{raw[:31], raw[31:83], raw[83:]} {
		if _, err := writer.Write([]byte(part)); err != nil {
			t.Fatal(err)
		}
	}
	writer.Flush()
	if report.errors != 1 || report.warnings != 1 {
		t.Fatalf("counts: %d errors, %d warnings", report.errors, report.warnings)
	}
	if strings.Contains(output.String(), "Использую ресурс") || strings.Contains(output.String(), "Подключаемся") {
		t.Fatalf("progress leaked: %s", output.String())
	}
	if !strings.Contains(output.String(), "Нет интерфейса") || !strings.Contains(output.String(), "Неявная таблица") {
		t.Fatalf("diagnostics missing: %s", output.String())
	}
}

func TestWarningLimitAndSummary(t *testing.T) {
	var output bytes.Buffer
	report := newReporter(&output, false)
	for index := 0; index < warningLimit+3; index++ {
		report.warning(fmt.Sprintf("предупреждение %d", index))
	}
	var result error
	report.finalize(&result)
	text := output.String()
	if strings.Contains(text, fmt.Sprintf("предупреждение %d", warningLimit)) {
		t.Fatal("warning limit ignored")
	}
	if !strings.Contains(text, "предупреждений: 23") || !strings.Contains(text, "Скрыто предупреждений: 3") {
		t.Fatalf("summary missing: %s", text)
	}
}
