package handoff

import (
	"net/url"
	"os"
	"runtime"
	"strings"
	"testing"
)

func TestDesktopAdapterRequiresPinnedIdentityAndHandler(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macOS desktop adapter")
	}
	oldProbe, oldHome := inspectDesktopEvidence, effectiveHomeLookup
	t.Cleanup(func() { inspectDesktopEvidence, effectiveHomeLookup = oldProbe, oldHome })
	home := t.TempDir()
	t.Setenv("HOME", home)
	effectiveHomeLookup = func() (string, error) { return home, nil }
	c := Capability{Harness: "opencode", home: home, approvedHome: home}
	inspectDesktopEvidence = func() (desktopEvidence, error) {
		return desktopEvidence{path: opencodeDesktopPath, bundleID: opencodeDesktopID, version: opencodeDesktopVer, handlesOpenCode: true}, nil
	}
	inspectDesktop(&c)
	if !isDesktop(c) || !c.CanPrefill || !c.CanLaunch {
		t.Fatalf("verified route denied: %+v", c)
	}
	for _, altered := range []desktopEvidence{
		{path: opencodeDesktopPath, bundleID: opencodeDesktopID, version: "2.6.1", handlesOpenCode: true},
		{path: opencodeDesktopPath, bundleID: "unrelated.app", version: opencodeDesktopVer, handlesOpenCode: true},
		{path: opencodeDesktopPath, bundleID: opencodeDesktopID, version: opencodeDesktopVer},
	} {
		inspectDesktopEvidence = func() (desktopEvidence, error) { return altered, nil }
		if isDesktop(c) {
			t.Fatalf("unverified evidence accepted: %+v", altered)
		}
	}
}

func TestLaunchDesktopUsesOnlyPinnedLocalDraftLink(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macOS desktop adapter")
	}
	oldProbe, oldOpen, oldHome := inspectDesktopEvidence, openDesktopApp, effectiveHomeLookup
	t.Cleanup(func() { inspectDesktopEvidence, openDesktopApp, effectiveHomeLookup = oldProbe, oldOpen, oldHome })
	home := t.TempDir()
	t.Setenv("HOME", home)
	effectiveHomeLookup = func() (string, error) { return home, nil }
	inspectDesktopEvidence = func() (desktopEvidence, error) {
		return desktopEvidence{path: opencodeDesktopPath, bundleID: opencodeDesktopID, version: opencodeDesktopVer, handlesOpenCode: true}, nil
	}
	homeInfo, err := os.Stat(home)
	if err != nil {
		t.Fatal(err)
	}
	c := Capability{Harness: "opencode", home: home, approvedHome: home, homeInfo: homeInfo}
	inspectDesktop(&c)
	called := false
	openDesktopApp = func(appPath, link string) error {
		called = true
		if appPath != opencodeDesktopPath {
			t.Fatalf("app path = %q", appPath)
		}
		u, err := url.Parse(link)
		if err != nil {
			t.Fatal(err)
		}
		if u.Scheme != "opencode" || u.Host != "new-session" || u.Query().Get("directory") != home || u.Query().Get("prompt") != "synthetic draft & stay unsent" || strings.Contains(u.RawQuery, "+") || !strings.Contains(u.RawQuery, "%20") {
			t.Fatalf("unsafe or unexpected link: %q", link)
		}
		return nil
	}
	for _, key := range []string{"SSH_CONNECTION", "SSH_TTY", "TMUX"} {
		t.Setenv(key, "")
	}
	desktopOnly := inspect("opencode", func(string) (string, error) { return "", os.ErrNotExist })
	if !desktopOnly.CanPrefill || desktopOnly.CanLaunch || desktopOnly.Launcher != "" {
		t.Fatalf("desktop-only capability: %+v", desktopOnly)
	}
	if _, err := desktopOnly.Launch(""); err == nil || called {
		t.Fatal("an empty terminal launch used the desktop route")
	}
	ok, err := desktopOnly.Launch("synthetic draft & stay unsent")
	if err != nil || ok || !called {
		t.Fatalf("launch = %v, %v, called=%v", ok, err, called)
	}
	called = false
	for _, text := range []string{"bad\ntext", "\u202econtrol", "\x00"} {
		if ok, err := launchDesktop(c, text); err == nil || ok || called {
			t.Fatalf("unsafe draft was launched: %q", text)
		}
	}
	t.Setenv("HOME", t.TempDir())
	if ok, err := launchDesktop(c, "synthetic draft"); err == nil || ok || called {
		t.Fatal("desktop launch accepted a redirected home")
	}
}

func TestDesktopHandlerEvidenceDoesNotMixRegistrations(t *testing.T) {
	input := `({ LSHandlerURLScheme = opencode; LSHandlerRoleAll = "other.app"; }, { LSHandlerURLScheme = http; LSHandlerRoleAll = "ai.opencode.desktop"; })`
	if handlerEntry(input, opencodeDesktopID, "opencode") {
		t.Fatal("scheme and bundle from different entries accepted")
	}
	input = strings.Replace(input, `LSHandlerRoleAll = "other.app"`, `LSHandlerRoleAll = "ai.opencode.desktop"`, 1)
	if !handlerEntry(input, opencodeDesktopID, "opencode") {
		t.Fatal("matching registered handler rejected")
	}
}

func TestDesktopTextRejectsBidiAndControl(t *testing.T) {
	for _, text := range []string{"ok", "line\nfeed", "rtl ⁦ text"} {
		if got := hasUnsafeDesktopText(text); got != (text != "ok") {
			t.Errorf("unsafe(%q) = %v", text, got)
		}
	}
}
