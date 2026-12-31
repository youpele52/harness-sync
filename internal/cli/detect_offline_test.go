package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"harness-sync/internal/prompt"
)

func offlineDetection(t *testing.T, name string, overrides rootOverrides) detection {
	t.Helper()
	report := discover(overrides, func(string) []string { return nil })
	for _, d := range report.Harnesses {
		if d.Name == name {
			if d.AutoTarget || d.Version != "unknown" || d.Capabilities[1].TargetStatus != "not_checked" {
				t.Fatalf("claimed native support or selected automatically: %+v", d)
			}
			return d
		}
	}
	t.Fatalf("missing %s: %+v", name, report.Errors)
	return detection{}
}

func TestDetectOfflineOnlyByExplicitSelection(t *testing.T) {
	home := syntheticHome(t)
	mockLauncher(t, home, "kiro") // IDE executable, not the CLI.
	if d := offlineDetection(t, "kiro", nil); d.State != "not_found_in_checked_locations" {
		t.Fatal(d)
	}
	for _, tc := range []struct{ id, dir, agents, launcher string }{
		{"droid", ".factory", "droids", "droid"}, {"kiro", ".kiro", "agents", "kiro-cli"},
	} {
		root := filepath.Join(home, tc.dir)
		if err := os.Mkdir(root, 0700); err != nil {
			t.Fatal(err)
		}
		d := offlineDetection(t, tc.id, nil)
		if d.State != "unverified" || d.Root != root || d.Capabilities[0].CandidateRoot != filepath.Join(root, "skills") || d.Capabilities[1].CandidateRoot != filepath.Join(root, tc.agents) {
			t.Fatal(d)
		}
		if d.launcherFound {
			t.Fatalf("config folder alone marked %s installed", tc.id)
		}
		mockLauncher(t, home, tc.launcher)
		d = offlineDetection(t, tc.id, nil)
		if !d.launcherFound || !strings.Contains(strings.Join(d.Evidence, " "), "PATH candidate:") {
			t.Fatal(d)
		}
		var r harnessReport
		text := assistanceJSON(t, 0, "harness", "set", tc.id)
		if json.Unmarshal([]byte(text), &r) != nil || r.Harness != tc.id || r.Available != "copy only" && r.Available != "display only" {
			t.Fatal(text)
		}
	}
	mockLauncher(t, home, "claude")
	targets, _, err := (syncFlags{}).selectTargets("opencode")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, target := range targets {
		if target.Name == "droid" || target.Name == "kiro" {
			t.Fatal("automatic selection", target)
		}
		found = found || target.Name == "claude-code"
	}
	if !found {
		t.Fatal("existing automatic selection lost", targets)
	}
}

func TestDetectOfflineLauncherSwapsNeverExecute(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix shim fixture")
	}
	home := syntheticHome(t)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(home, "ran")
	for name, launcher := range map[string]string{"kiro": "kiro-cli", "droid": "droid"} {
		file := filepath.Join(home, "bin", launcher)
		if err := os.Symlink(exe, file); err != nil {
			t.Skip(err)
		}
		if d := offlineDetection(t, name, nil); d.State != "unverified" {
			t.Fatal(d)
		}
		if err := os.Remove(file); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte("#!/bin/sh\n: > \""+marker+"\"\n# node_modules/.bin/"+launcher+"\n"), 0700); err != nil {
			t.Fatal(err)
		}
		if d := offlineDetection(t, name, nil); d.State != "unverified" || assistCapability(name).CanLaunch {
			t.Fatal(d)
		}
		if _, err := os.Lstat(marker); !os.IsNotExist(err) {
			t.Fatal("shim executed", err)
		}
	}
}

func TestDetectKiroRootPrecedenceAndAliases(t *testing.T) {
	home := syntheticHome(t)
	custom := filepath.Join(home, "custom")
	t.Setenv("KIRO_HOME", custom)
	if d := offlineDetection(t, "kiro", nil); d.Root != custom || !strings.Contains(d.RootResolution, "KIRO_HOME") {
		t.Fatal(d)
	}
	if root, err := resolveNativeRoot("kiro", ""); err != nil || root != custom {
		t.Fatal(root, err)
	}
	for _, root := range []string{"relative", home, filepath.Dir(home), filepath.VolumeName(home) + string(filepath.Separator)} {
		t.Setenv("KIRO_HOME", root)
		if _, err := resolveNativeRoot("kiro", ""); err == nil {
			t.Fatal("accepted", root)
		}
		if d := offlineDetection(t, "kiro", nil); d.State != "unknown" || !strings.HasPrefix(d.RootResolution, "invalid") {
			t.Fatal(d)
		}
	}
	t.Setenv("KIRO_AGENT_CONFIG_DIR", "private-value")
	if _, err := resolveNativeRoot("kiro", ""); err == nil || !strings.Contains(err.Error(), "KIRO_AGENT_CONFIG_DIR") || strings.Contains(err.Error(), "private-value") {
		t.Fatal(err)
	}
	if d := offlineDetection(t, "kiro", rootOverrides{"kiro": custom}); d.Root != custom || d.RootResolution != "explicit override" {
		t.Fatal(d)
	}
	if root, err := resolveNativeRoot("kiro", custom); err != nil || root != custom {
		t.Fatal(root, err)
	}
	t.Setenv("KIRO_AGENT_CONFIG_DIR", "")
	alias := filepath.Join(home, "alias")
	if err := os.Symlink(home, alias); err != nil {
		t.Skip(err)
	}
	t.Setenv("KIRO_HOME", alias)
	if _, err := resolveNativeRoot("kiro", ""); err == nil {
		t.Fatal("accepted home alias")
	}
}

func TestSyncPickerOfflineRequiresChoice(t *testing.T) {
	home := syntheticHome(t)
	for _, name := range []string{"one", "two", "three"} {
		writeFile(t, filepath.Join(home, ".factory", "droids", name+".md"), "---\nname: "+name+"\ndescription: Check\n---\nBody\n")
	}
	ui := &answers{t: t, keys: []string{"enter", "enter", "Factory Droid"}}
	dir := filepath.Join(home, "state")
	var out bytes.Buffer
	if got, err := pickSource(ui, &out, dir, "", false); err != nil || got != "opencode" || !slices.ContainsFunc(ui.labels, func(label string) bool { return strings.HasPrefix(label, "Factory Droid") }) {
		t.Fatal(got, err, ui.labels)
	}
	if _, err := pickSource(ui, &out, dir, "opencode", true); !errors.Is(err, prompt.ErrCanceled) {
		t.Fatal("import implicitly selected Droid", err)
	}
	if got, err := pickSource(ui, &out, dir, "opencode", true); err != nil || got != "droid" {
		t.Fatal(got, err)
	}
}
