package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestDetectPiReportsExtensionEvidenceWithoutVerification(t *testing.T) {
	root := t.TempDir()
	settings := filepath.Join(root, "settings.json")
	if err := os.WriteFile(settings, []byte(`{"packages":["npm:pi-subagents@0.65.0"],"unrelated":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, root)
	var out, stderr bytes.Buffer
	if code := Run([]string{"detect", "--json", "--root", "pi=" + root}, &out, &stderr); code != 0 {
		t.Fatalf("exit %d: %s", code, &stderr)
	}
	var report detectionReport
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	agents := report.Harnesses[3].Capabilities[1]
	if agents.Status != "not_checked" || agents.Extension == nil || agents.Extension.Status != "unverified" || agents.Extension.Version != "0.65.0" || !strings.Contains(agents.Extension.Message, "native recognition not verified") {
		t.Fatalf("agents: %+v", agents)
	}
	if !reflect.DeepEqual(before, snapshot(t, root)) {
		t.Fatal("settings changed")
	}
}
