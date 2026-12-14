package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestSourceShowReportsInvalidPreferenceAsJSON(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "preference.json"), []byte(`{"version":1,"source":"unknown"}`), 0600); err != nil {
		t.Fatal(err)
	}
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
