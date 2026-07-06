package harvester

import (
	"strings"
	"testing"
)

func TestFilterLogsKeepsMatchingLines(t *testing.T) {
	raw := "INFO starting\nERROR connection refused\nWARN retry\nFATAL shutdown"
	out := filterLogs(raw, `(?i)(error|exception|fatal|panic)`)
	if out == "" {
		t.Fatal("expected filtered output")
	}
	if !strings.Contains(out, "ERROR") || !strings.Contains(out, "FATAL") {
		t.Fatalf("unexpected output: %q", out)
	}
}

func TestFilterLogsFallbackToTail(t *testing.T) {
	lines := make([]string, 30)
	for i := range lines {
		lines[i] = "info line"
	}
	raw := strings.Join(lines, "\n")
	out := filterLogs(raw, `(?i)error`)
	if out == "" {
		t.Fatal("expected fallback tail")
	}
}
