// Package handoff provides fail-closed local clipboard and harness launch actions.
package handoff

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"harness-sync/internal/model"
)

// Capability describes a discovered local handoff surface. Discovery never acts.
type Capability struct {
	Harness          string `json:"harness"`
	Clipboard        string `json:"clipboard"`
	Launcher         string `json:"launcher"`
	Reason           string `json:"reason"`
	CanCopy          bool   `json:"can_copy"`
	CanLaunch        bool   `json:"can_launch"`
	CanPrefill       bool   `json:"can_prefill"`
	Remote           bool   `json:"remote"`
	Forward          bool   `json:"forward"`
	home             string
	approvedLauncher string
	approvedHome     string
	approvedHarness  string
	launcherInfo     os.FileInfo
	homeInfo         os.FileInfo
	desktop          *Capability
}

// Inspect returns passive local candidates for a supported harness name.
func Inspect(harness string) Capability {
	return inspect(harness, trustedTerminal)
}

func inspect(harness string, terminal func(string) (string, error)) Capability {
	name := canonicalHarness(harness)
	c := Capability{Harness: name, Reason: "unsupported harness; display or copy the reviewed prompt", Remote: isRemote()}
	c.Clipboard = clipboardLabel()
	c.CanCopy = c.Clipboard != ""
	if name == "" {
		return c
	}
	if model.OfflineAdapter(name) {
		c.Reason = "launcher identity and session behavior unverified; display or copy only"
		return c
	}
	c.Reason = "native draft is unverified; launch an empty local session or display/copy the prompt"
	var homeErr error
	c.home, homeErr = verifiedEffectiveHome()
	if homeErr != nil {
		c.Reason = homeErr.Error() + "; display or copy only"
		return c
	}
	info, e := os.Stat(c.home)
	if e != nil || !info.IsDir() {
		c.Reason = "home unavailable; display or copy only"
		return c
	}
	c.homeInfo = info
	c.approvedHome = c.home
	if !c.Remote {
		desktop := c
		inspectDesktop(&desktop)
		if desktop.CanPrefill {
			c.desktop, c.CanPrefill, c.Reason = &desktop, true, desktop.Reason
		}
	}
	candidate := launcherName(name)
	if candidate == "" {
		c.Reason = "no unambiguous supported local launcher; display or copy the prompt"
		return c
	}
	path, err := terminal(candidate)
	if err != nil {
		if c.CanPrefill {
			return c
		}
		c.Reason = "no trusted absolute local launcher found; display or copy the prompt"
		return c
	}
	c.launcherInfo, err = os.Lstat(path)
	if err != nil || !c.launcherInfo.Mode().IsRegular() {
		return c
	}
	c.Launcher = path
	c.approvedLauncher, c.approvedHome, c.approvedHarness = path, c.home, name
	c.CanLaunch = true
	if c.Remote {
		c.Reason = "Verified terminal launcher on this host; no desktop handoff over SSH"
	}
	return c
}

// Copy requests a clipboard write. false,nil is reserved for an emitted remote
// OSC 52 request whose client delivery cannot be acknowledged.
func (c Capability) Copy(text string) (confirmed bool, err error) {
	if strings.ContainsRune(text, '\x00') {
		return false, errors.New("clipboard text contains a NUL byte")
	}
	if c.Forward {
		if !c.Remote || !c.CanCopy || os.Getenv("SSH_TTY") == "" || os.Getenv("TMUX") != "" || !isTerminal(os.Stdout) {
			return false, errors.New("client forwarding was not verified")
		}
		if err := writeOSC52(os.Stdout, text); err != nil {
			return false, err
		}
		return false, nil
	}
	if !c.CanCopy || c.Clipboard == "" {
		return false, errors.New("no verified clipboard provider; display the prompt instead")
	}
	return copyText(c.Clipboard, text)
}

// EnableClientForwarding explicitly opts into an SSH terminal OSC 52 request.
// A request cannot confirm that the terminal client delivered the clipboard.
func (c Capability) EnableClientForwarding() (Capability, error) {
	if !c.Remote || os.Getenv("SSH_TTY") == "" || os.Getenv("TMUX") != "" || !isTerminal(os.Stdout) {
		return c, errors.New("no unambiguous directly attached SSH terminal for clipboard forwarding")
	}
	c.Forward = true
	c.CanCopy = true
	c.Clipboard = "SSH client clipboard (OSC 52)"
	return c, nil
}

// Only a verified desktop adapter can receive draft text.
func (c Capability) Launch(draft string) (foreground bool, err error) {
	if draft != "" && c.CanPrefill && c.desktop != nil && c.Harness == c.desktop.Harness && !isRemote() {
		c = *c.desktop
		currentHome, homeErr := verifiedEffectiveHome()
		current, err := os.Stat(c.home)
		if homeErr != nil || currentHome != c.approvedHome || err != nil || c.homeInfo == nil || !os.SameFile(c.homeInfo, current) {
			return false, errors.New("home changed or could not be verified since selection")
		}
		return launchDesktop(c, draft)
	}
	if draft != "" {
		return false, errors.New("verified unsent-draft launch is unavailable; prompt was not passed to a launcher")
	}
	currentHome, homeErr := verifiedEffectiveHome()
	if !c.CanLaunch || !filepath.IsAbs(c.Launcher) || c.home == "" || c.Launcher != c.approvedLauncher || c.home != c.approvedHome || c.Harness != c.approvedHarness || homeErr != nil || currentHome != c.approvedHome {
		return false, errors.New("no verified local launcher and effective home")
	}
	if !isTerminal(os.Stdin) || !isTerminal(os.Stdout) || !isTerminal(os.Stderr) {
		return false, errors.New("interactive launch requires a real terminal on stdin, stdout and stderr")
	}
	info, e := os.Lstat(c.Launcher)
	home, herr := os.Stat(c.home)
	if e != nil || herr != nil || c.launcherInfo == nil || c.homeInfo == nil || !os.SameFile(info, c.launcherInfo) || !os.SameFile(home, c.homeInfo) || info.Size() != c.launcherInfo.Size() || info.ModTime() != c.launcherInfo.ModTime() {
		return false, errors.New("launcher or home changed after selection")
	}
	if !trustedPath(c.Launcher) {
		return false, errors.New("approved launcher is no longer trusted")
	}
	return runLauncher(c.Launcher, c.home)
}

func canonicalHarness(harness string) string {
	switch strings.ToLower(strings.TrimSpace(harness)) {
	case "opencode":
		return "opencode"
	case "claude", "claude-code":
		return "claude-code"
	case "codex":
		return "codex"
	case "pi":
		return "pi"
	case "grok", "grok-build":
		return "grok"
	case "antigravity", "agy":
		return "antigravity"
	case "muse", "muse-code":
		return "muse"
	case "copilot", "github-copilot", "github-copilot-cli":
		return "copilot"
	case "devin", "devin-local":
		return "devin-local"
	case "omp", "oh-my-pi":
		return "omp"
	case "droid":
		return "droid"
	case "kiro":
		return "kiro"
	default:
		return ""
	}
}

func launcherName(harness string) string {
	switch harness {
	case "opencode":
		return "opencode"
	case "claude-code":
		return "claude"
	case "codex":
		return "codex"
	case "pi":
		return "pi"
	case "antigravity":
		return "agy"
	case "muse":
		return "muse"
	case "copilot":
		return "copilot"
	case "grok":
		return "grok"
	case "devin-local":
		return "devin"
	case "omp":
		return "omp"
	default:
		return ""
	}
}

func isRemote() bool {
	return os.Getenv("SSH_CONNECTION") != "" || os.Getenv("SSH_TTY") != "" || os.Getenv("TMUX") != ""
}
