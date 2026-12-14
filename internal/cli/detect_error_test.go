package cli

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestDetectReportsMissingHomeInJSON(t *testing.T) {
	t.Setenv("HOME", "")
	t.Setenv("USERPROFILE", "")
	var out, stderr bytes.Buffer
	if code := Run([]string{"detect", "--json"}, &out, &stderr); code != 3 {
		t.Fatalf("exit %d: %s %s", code, &out, &stderr)
	}
	var report detectionReport
	if err := json.Unmarshal(out.Bytes(), &report); err != nil || report.FormatVersion != 1 || report.ExitCode != 3 || len(report.Errors) != 1 || len(report.Harnesses) != 0 {
		t.Fatalf("report %+v: %v", report, err)
	}
}
