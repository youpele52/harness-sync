package cli

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"testing"
)

func TestSourceShowReportsInvalidPreferenceAsJSON(t *testing.T) {
	dir := savedSourceDir(t, t.TempDir(), "codex")
	replaceIn(t, filepath.Join(dir, "preference.json"), "codex", "unknown")
	var out, stderr bytes.Buffer
	if code := Run([]string{"source", "show", "--json", "--state-dir", dir}, &out, &stderr); code != 3 {
		t.Fatalf("exit %d: %s", code, &stderr)
	}
	var result struct {
		Source   string   `json:"source"`
		Errors   []string `json:"errors"`
		ExitCode int      `json:"exit_code"`
	}
	if err := json.Unmarshal(out.Bytes(), &result); err != nil || result.Source != "" || len(result.Errors) != 1 || result.ExitCode != 3 {
		t.Fatalf("report %+v: %v", result, err)
	}
}
