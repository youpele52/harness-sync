package handoff

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"unicode"
)

const (
	opencodeDesktopPath = "/Applications/OpenCode.app"
	opencodeDesktopID   = "ai.opencode.desktop"
	opencodeDesktopVer  = "2.6.0"
)

type desktopEvidence struct {
	path, bundleID, version string
	handlesOpenCode         bool
}

// Tests may replace passive evidence collection and the direct local app opener.
var inspectDesktopEvidence = systemDesktopEvidence
var openDesktopApp = func(appPath, link string) error {
	return exec.Command("/usr/bin/open", "-a", appPath, link).Run()
}

// inspectDesktop adds a separately verified macOS desktop-draft route. CLI launch
// remains a distinct fallback; desktop links are never sent through a web browser.
func inspectDesktop(c *Capability) {
	if c == nil || runtime.GOOS != "darwin" || c.Harness != "opencode" || !approvedDesktopHome(*c) {
		return
	}
	e, err := inspectDesktopEvidence()
	if err != nil || !validDesktopEvidence(e) {
		return
	}
	c.Launcher = e.path
	c.approvedLauncher, c.approvedHome, c.approvedHarness = e.path, c.home, "opencode-desktop"
	c.CanLaunch, c.CanPrefill = true, true
	c.Reason = "verified OpenCode Desktop 2.6.0; folder confirmation appears before an unsent composer draft"
}

// isDesktop reports whether this capability still matches the pinned local app
// identity and registered URL handler; it performs no launch or other action.
func isDesktop(c Capability) bool {
	if runtime.GOOS != "darwin" || c.Harness != "opencode" || !c.CanLaunch || !c.CanPrefill ||
		c.approvedHarness != "opencode-desktop" || c.Launcher != opencodeDesktopPath ||
		c.approvedLauncher != c.Launcher || !approvedDesktopHome(c) {
		return false
	}
	e, err := inspectDesktopEvidence()
	return err == nil && validDesktopEvidence(e) && e.path == c.approvedLauncher
}

// launchDesktop creates a native OpenCode folder-confirmation link with text in
// the composer only. The 2.6.0 contract explicitly does not send it:
// https://github.com/anomalyco/opencode/blob/v2.6.0/packages/desktop/apps/desktop/src/workspace/system/deep_links/mod.rs
func launchDesktop(c Capability, text string) (bool, error) {
	if !isDesktop(c) {
		return false, errors.New("no currently verified OpenCode Desktop 2.6.0 route")
	}
	homeInfo, err := os.Stat(c.home)
	if err != nil || c.homeInfo == nil || !os.SameFile(c.homeInfo, homeInfo) {
		return false, errors.New("verified desktop home changed since selection")
	}
	if len(text) > 2000 || hasUnsafeDesktopText(text) {
		return false, errors.New("desktop draft contains a control or bidirectional character")
	}
	query := url.Values{"directory": {c.approvedHome}, "prompt": {text}}.Encode()
	query = strings.ReplaceAll(query, "+", "%20")
	link := (&url.URL{Scheme: "opencode", Host: "new-session", RawQuery: query}).String()
	if err := openDesktopApp(opencodeDesktopPath, link); err != nil {
		return false, err
	}
	return false, nil
}

func approvedDesktopHome(c Capability) bool {
	current, err := verifiedEffectiveHome()
	if err != nil || current == "" || !filepath.IsAbs(current) ||
		c.home == "" || !filepath.IsAbs(c.home) || c.home != c.approvedHome || current != c.approvedHome {
		return false
	}
	clean := filepath.Clean(c.approvedHome)
	return clean == c.approvedHome && filepath.IsAbs(clean) && !hasUnsafeDesktopText(clean)
}

func hasUnsafeDesktopText(text string) bool {
	for _, r := range text {
		if unicode.IsControl(r) || (r >= 0x202a && r <= 0x202e) || (r >= 0x2066 && r <= 0x2069) || r == 0x061c || r == 0x200e || r == 0x200f {
			return true
		}
	}
	return false
}

func validDesktopEvidence(e desktopEvidence) bool {
	return e.path == opencodeDesktopPath && e.bundleID == opencodeDesktopID &&
		e.version == opencodeDesktopVer && e.handlesOpenCode
}

func systemDesktopEvidence() (desktopEvidence, error) {
	if runtime.GOOS != "darwin" {
		return desktopEvidence{}, errors.New("macOS desktop evidence is unavailable")
	}
	info := filepath.Join(opencodeDesktopPath, "Contents", "Info.plist")
	executable := filepath.Join(opencodeDesktopPath, "Contents", "MacOS", "OpenCode")
	if !trustedPath(executable) {
		return desktopEvidence{}, errors.New("desktop app executable is not a trusted local file")
	}
	bundleID, version, schemes, err := readDesktopPlist(info)
	if err != nil {
		return desktopEvidence{}, err
	}
	if !schemes["opencode"] {
		return desktopEvidence{}, errors.New("desktop bundle does not declare opencode URL scheme")
	}
	handlers, err := exec.Command("/usr/bin/defaults", "read", "com.apple.LaunchServices/com.apple.launchservices.secure", "LSHandlers").Output()
	if err != nil || !handlerEntry(string(handlers), opencodeDesktopID, "opencode") {
		return desktopEvidence{}, errors.New("OpenCode URL scheme handler is not registered to the pinned app")
	}
	return desktopEvidence{path: opencodeDesktopPath, bundleID: bundleID, version: version, handlesOpenCode: true}, nil
}

func readDesktopPlist(path string) (string, string, map[string]bool, error) {
	out, err := exec.Command("/usr/bin/plutil", "-convert", "json", "-o", "-", path).Output()
	if err != nil {
		return "", "", nil, fmt.Errorf("read app metadata: %w", err)
	}
	var info struct {
		BundleID string `json:"CFBundleIdentifier"`
		Version  string `json:"CFBundleShortVersionString"`
		URLTypes []struct {
			Schemes []string `json:"CFBundleURLSchemes"`
		} `json:"CFBundleURLTypes"`
	}
	if err := json.Unmarshal(out, &info); err != nil {
		return "", "", nil, err
	}
	schemes := make(map[string]bool)
	for _, group := range info.URLTypes {
		for _, scheme := range group.Schemes {
			schemes[scheme] = true
		}
	}
	return info.BundleID, info.Version, schemes, nil
}

// defaults renders LSHandlers as dictionaries; require scheme and bundle id in
// the same dictionary so unrelated registrations cannot satisfy the probe.
func handlerEntry(raw, bundleID, scheme string) bool {
	for _, entry := range strings.Split(raw, "{") {
		if strings.Contains(entry, "LSHandlerURLScheme = "+scheme+";") &&
			strings.Contains(entry, "LSHandlerRoleAll = \""+bundleID+"\"") {
			return true
		}
	}
	return false
}
