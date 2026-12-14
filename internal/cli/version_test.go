package cli

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestVersionModes(t *testing.T) {
	var out, stderr bytes.Buffer
	if code := Run([]string{"--version"}, &out, &stderr); code != 0 || out.String() != Version+"\n" {
		t.Fatalf("exit %d: %s %s", code, &out, &stderr)
	}
	out.Reset()
	stderr.Reset()
	if code := Run([]string{"version", "--json"}, &out, &stderr); code != 0 {
		t.Fatalf("exit %d: %s", code, &stderr)
	}
	var report struct {
		FormatVersion int    `json:"format_version"`
		Version       string `json:"version"`
		GoVersion     string `json:"go_version"`
	}
	if err := json.Unmarshal(out.Bytes(), &report); err != nil || report.FormatVersion != 1 || report.Version != Version || report.GoVersion == "" {
		t.Fatalf("report %+v: %v", report, err)
	}
}
