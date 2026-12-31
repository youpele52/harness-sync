package handoff

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestInspectNamesAndFailClosedFeatures(t *testing.T) {
	for _, name := range []string{"opencode", "claude-code", "codex", "pi", "grok", "antigravity", "muse", "copilot", "devin-local", "omp"} {
		c := Inspect(name)
		if c.Harness != name {
			t.Errorf("Inspect(%q).Harness = %q", name, c.Harness)
		}
		if c.CanPrefill || c.Forward {
			t.Errorf("%s enabled unverified feature: %+v", name, c)
		}
	}
	if got := Inspect("not-a-harness"); got.Harness != "" || got.CanLaunch || got.CanCopy != (clipboardLabel() != "") {
		t.Fatalf("unsupported harness not denied: %+v", got)
	}
}

func TestOfflineAdaptersNeverResolveLaunchers(t *testing.T) {
	t.Setenv("SSH_TTY", "")
	t.Setenv("TMUX", "")
	for _, ssh := range []string{"", "fixture"} {
		t.Setenv("SSH_CONNECTION", ssh)
		for _, name := range []string{"droid", "kiro"} {
			c := inspect(name, func(string) (string, error) {
				t.Fatal("looked up a launcher for", name)
				return "", nil
			})
			if c.Harness != name || c.Remote != (ssh != "") || c.CanPrefill || c.CanLaunch || c.Launcher != "" || c.CanCopy != (clipboardLabel() != "") {
				t.Fatalf("unexpected handoff: %+v", c)
			}
			for _, draft := range []string{"", "review this"} {
				if _, err := c.Launch(draft); err == nil {
					t.Fatalf("%s allowed launch", name)
				}
			}
		}
	}
}

func TestCapabilityJSONAPI(t *testing.T) {
	data, err := json.Marshal(Capability{Harness: "pi", Clipboard: "label", Launcher: "/bin/pi", Reason: "safe", CanCopy: true, CanLaunch: true, CanPrefill: false, Remote: true, Forward: false})
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{`"harness"`, `"clipboard"`, `"launcher"`, `"reason"`, `"can_copy"`, `"can_launch"`, `"can_prefill"`, `"remote"`, `"forward"`} {
		if !strings.Contains(string(data), key) {
			t.Errorf("missing JSON key %s", key)
		}
	}
}

func TestCopyUsesInjectedTransportOnly(t *testing.T) {
	oldCopy := copyText
	t.Cleanup(func() { copyText = oldCopy })
	called := false
	copyText = func(label, text string) (bool, error) {
		called = true
		if label != "fixture" || text != "synthetic" {
			t.Fatalf("unexpected transport input %q %q", label, text)
		}
		return true, nil
	}
	c := Capability{Clipboard: "fixture", CanCopy: true}
	ok, err := c.Copy("synthetic")
	if err != nil || !ok || !called {
		t.Fatalf("Copy = %v, %v; called=%v", ok, err, called)
	}
	called = false
	ok, err = (Capability{}).Copy("synthetic")
	if err == nil || ok || called {
		t.Fatalf("disabled Copy = %v, %v; called=%v", ok, err, called)
	}
}

func TestLaunchRejectsDraftAndUnverifiedPath(t *testing.T) {
	oldRun, oldTTY := runLauncher, isTerminal
	t.Cleanup(func() { runLauncher, isTerminal = oldRun, oldTTY })
	called := false
	runLauncher = func(string, string, ...string) (bool, error) { called = true; return true, nil }
	isTerminal = func(*os.File) bool { return true }
	home := t.TempDir()
	c := Capability{CanLaunch: true, CanPrefill: false, Launcher: "/untrusted/project/opencode", home: home, approvedLauncher: "/untrusted/project/opencode", approvedHome: home, approvedHarness: "opencode", Harness: "opencode"}
	ok, err := c.Launch("reviewed draft")
	if err == nil || ok || called {
		t.Fatalf("draft launch = %v, %v; called=%v", ok, err, called)
	}
	ok, err = c.Launch("")
	if err == nil || ok || called {
		t.Fatalf("untrusted launch = %v, %v; called=%v", ok, err, called)
	}
}

func TestTrustedPathRejectsRelativeAndWritableLocations(t *testing.T) {
	if trustedPath("relative/executable") {
		t.Fatal("relative path trusted")
	}
	root := t.TempDir()
	binary := filepath.Join(root, "tool")
	if err := os.WriteFile(binary, []byte("fixture"), 0700); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(root, 0777); err != nil {
			t.Fatal(err)
		}
	}
	if trustedPath(binary) {
		t.Fatal("executable with a writable or untrusted ancestor accepted")
	}
}

func TestRemoteDetectionDoesNotEnableForwarding(t *testing.T) {
	t.Setenv("SSH_CONNECTION", "fixture")
	if !isRemote() {
		t.Fatal("SSH not detected")
	}
	if Inspect("pi").Forward {
		t.Fatal("forwarding enabled without explicit acknowledged transport")
	}
}

func TestDraftLaunchNeverExecutesWithoutVerifiedNativeEvidence(t *testing.T) {
	oldRun, oldTTY := runLauncher, isTerminal
	t.Cleanup(func() { runLauncher, isTerminal = oldRun, oldTTY })
	called := false
	runLauncher = func(string, string, ...string) (bool, error) { called = true; return true, nil }
	isTerminal = func(*os.File) bool { return true }
	c := Capability{CanLaunch: true, CanPrefill: false, Launcher: "/bin/true", home: "/", approvedLauncher: "/bin/true", approvedHome: "/", approvedHarness: "pi", Harness: "pi"}
	ok, err := c.Launch("unsent synthetic draft")
	if err == nil || ok || called {
		t.Fatalf("unverified draft action = %v, %v; launched=%v", ok, err, called)
	}
}

func TestOSC52IsExplicitAndUnconfirmed(t *testing.T) {
	oldTTY := isTerminal
	t.Cleanup(func() { isTerminal = oldTTY })
	t.Setenv("SSH_TTY", "/dev/pts/fixture")
	t.Setenv("SSH_CONNECTION", "fixture")
	t.Setenv("TMUX", "")
	isTerminal = func(*os.File) bool { return true }
	c, err := (Capability{Remote: true, Reason: "launcher unavailable"}).EnableClientForwarding()
	if c.Reason != "launcher unavailable" {
		t.Fatal("clipboard forwarding masked the launch reason")
	}
	if err != nil || !c.Forward || !c.CanCopy {
		t.Fatalf("explicit forwarding capability = %+v, %v", c, err)
	}
	oldWrite := writeOSC52
	defer func() { writeOSC52 = oldWrite }()
	var request string
	writeOSC52 = func(_ io.Writer, text string) error { request = text; return nil }
	confirmed, err := c.Copy("synthetic clipboard fixture")
	if err != nil || confirmed || request != "synthetic clipboard fixture" {
		t.Fatalf("forward copy = %v, %v, request=%q", confirmed, err, request)
	}
	t.Setenv("TMUX", "1")
	if _, err := (Capability{Remote: true}).EnableClientForwarding(); err == nil {
		t.Fatal("ambiguous tmux client forwarding allowed")
	}
}

func TestOSC52FrameContainsOnlyBase64ClipboardSet(t *testing.T) {
	var frame bytes.Buffer
	if err := writeOSC52(&frame, "synthetic text"); err != nil {
		t.Fatal(err)
	}
	want := "\x1b]52;c;" + base64.StdEncoding.EncodeToString([]byte("synthetic text")) + "\x07"
	if frame.String() != want {
		t.Fatalf("OSC 52 frame = %q, want %q", frame.String(), want)
	}
}

func TestInspectFailsClosedWhenHomeEnvironmentIsRedirected(t *testing.T) {
	accountHome, redirected := t.TempDir(), t.TempDir()
	oldLookup := effectiveHomeLookup
	t.Cleanup(func() { effectiveHomeLookup = oldLookup })
	effectiveHomeLookup = func() (string, error) { return accountHome, nil }
	setHomeEnvironment(t, redirected)
	c := Inspect("opencode")
	if c.CanLaunch || c.CanPrefill || c.home != "" {
		t.Fatalf("redirected environment enabled launch: %+v", c)
	}
}

func TestLaunchUsesVerifiedAccountHomeAndFreshChildEnvironment(t *testing.T) {
	home := t.TempDir()
	setHomeEnvironment(t, home)
	oldLookup, oldRun, oldTTY := effectiveHomeLookup, runLauncher, isTerminal
	t.Cleanup(func() { effectiveHomeLookup, runLauncher, isTerminal = oldLookup, oldRun, oldTTY })
	effectiveHomeLookup = func() (string, error) { return home, nil }
	isTerminal = func(*os.File) bool { return true }
	launcher, err := filepath.EvalSymlinks("/bin/true")
	if err != nil {
		t.Skipf("trusted system launcher unavailable: %v", err)
	}
	info, err := os.Lstat(launcher)
	if err != nil {
		t.Skipf("trusted system launcher unavailable: %v", err)
	}
	homeInfo, err := os.Stat(home)
	if err != nil {
		t.Fatal(err)
	}
	called := false
	runLauncher = func(path, cwd string, args ...string) (bool, error) {
		called = true
		if path != launcher || cwd != home || len(args) != 0 {
			t.Fatalf("launcher received path=%q cwd=%q args=%q", path, cwd, args)
		}
		env := launcherEnvironment(cwd)
		if !containsEnv(env, "PWD", home) || !containsEnv(env, "HS_ASSIST_ACTIVE", "1") {
			t.Fatal("child environment lacks home PWD or active marker")
		}
		for _, entry := range env {
			if entry == "PWD=/old/project" {
				t.Fatal("stale project PWD inherited")
			}
		}
		return true, nil
	}
	// The injected launch boundary confirms the launcher receives no draft arguments.
	c := Capability{Harness: "pi", CanLaunch: true, Launcher: launcher, home: home,
		approvedLauncher: launcher, approvedHome: home, approvedHarness: "pi",
		launcherInfo: info, homeInfo: homeInfo}
	t.Setenv("PWD", "/old/project")
	ok, err := c.Launch("")
	if err != nil || !ok || !called {
		t.Fatalf("Launch = %v, %v; called=%v", ok, err, called)
	}
}

func setHomeEnvironment(t *testing.T, home string) {
	t.Helper()
	name := "HOME"
	if runtime.GOOS == "windows" {
		name = "USERPROFILE"
	}
	t.Setenv(name, home)
}

func containsEnv(env []string, name, value string) bool {
	want := name + "=" + value
	for _, entry := range env {
		if entry == want {
			return true
		}
	}
	return false
}

func TestTerminalNames(t *testing.T) {
	for harness, want := range map[string]string{"opencode": "opencode", "claude-code": "claude", "codex": "codex", "pi": "pi", "grok": "grok", "cursor": "", "cursor-agent": "", "antigravity": "agy", "agy": "", "muse": "muse", "muse-code": "", "gemini": "", "copilot": "copilot", "devin-local": "devin", "omp": "omp", "agent": ""} {
		if got := launcherName(harness); got != want {
			t.Errorf("%s: %q, want %q", harness, got, want)
		}
	}
}
