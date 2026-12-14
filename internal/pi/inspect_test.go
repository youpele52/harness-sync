package pi

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInspectExtensionSettings(t *testing.T) {
	for _, tc := range []struct{ name, settings, status, message, version string }{
		{"stock", `{}`, "not_found_in_checked_locations", "other locations not checked", ""},
		{"unrelated", `{"packages":["npm:other"]}`, "not_found_in_checked_locations", "other locations not checked", ""},
		{"extension", `{"packages":["npm:pi-subagents@0.65.0"]}`, "unverified", "native recognition not verified", "0.65.0"},
		{"unversioned", `{"packages":["npm:pi-subagents"]}`, "unverified", "not verified", ""},
		{"unknown-version", `{"packages":["npm:pi-subagents@999.0.0"]}`, "unverified", "compatibility and native recognition not verified", "999.0.0"},
		{"unparsed-version", `{"packages":["npm:pi-subagents@>=1"]}`, "unverified", "not verified", ""},
		{"other-form", `{"packages":[{"source":"npm:pi-subagents"}]}`, "not_checked", "not inspected", ""},
		{"malformed", `{`, "not_checked", "not a JSON object", ""},
		{"null-array", `{"packages":null}`, "not_checked", "not a supported array", ""},
		{"duplicate-keys", `{"packages":["npm:pi-subagents"],"packages":[]}`, "not_checked", "duplicate keys", ""},
		{"nested-duplicate", `{"packages":[],"other":{"x":1,"x":2}}`, "not_checked", "duplicate keys", ""},
		{"unpaired-surrogate", `{"packages":[],"other":"\ud800"}`, "not_checked", "invalid encoding", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			settings := filepath.Join(root, "settings.json")
			if err := os.WriteFile(settings, []byte(tc.settings), 0600); err != nil {
				t.Fatal(err)
			}
			got := InspectExtension(root)
			if got.Status != tc.status || got.Version != tc.version || got.CheckedScope != settings || !strings.Contains(got.Message, tc.message) {
				t.Fatalf("evidence: %+v", got)
			}
			data, err := os.ReadFile(settings)
			if err != nil || string(data) != tc.settings {
				t.Fatalf("settings changed: %v", err)
			}
		})
	}
}

func TestInspectExtensionDoesNotClaimAbsenceThroughDanglingParent(t *testing.T) {
	root := t.TempDir()
	alias := filepath.Join(root, "alias")
	if err := os.Symlink(filepath.Join(root, "missing"), alias); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	got := InspectExtension(filepath.Join(alias, "pi"))
	if got.Status != "not_checked" || !strings.Contains(got.Message, "cannot be resolved") {
		t.Fatalf("evidence: %+v", got)
	}
}

func TestInspectExtensionDoesNotFollowSettingsLink(t *testing.T) {
	root := t.TempDir()
	other := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(other, []byte(`{"packages":[]}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, filepath.Join(root, "settings.json")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	got := InspectExtension(root)
	if got.Status != "not_checked" || !strings.Contains(got.Message, "not a real file") {
		t.Fatalf("evidence: %+v", got)
	}
}
