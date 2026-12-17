//go:build !windows

package handoff

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"golang.org/x/term"
)

var isTerminal = func(file *os.File) bool { return term.IsTerminal(int(file.Fd())) }
var runLauncher = func(path, home string, args ...string) (bool, error) {
	cmd := exec.Command(path, args...)
	cmd.Dir, cmd.Env = home, launcherEnvironment(home)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return false, err
	}
	return true, nil
}

var copyText = copyUnix

func clipboardLabel() string {
	if os.Getenv("SSH_CONNECTION") != "" || os.Getenv("SSH_TTY") != "" || os.Getenv("TMUX") != "" {
		return ""
	}
	switch runtime.GOOS {
	case "darwin":
		if hasTrusted("pbcopy") {
			return "macOS pasteboard (pbcopy; local write acknowledgement)"
		}
	case "linux":
		if os.Getenv("WAYLAND_DISPLAY") != "" && hasTrusted("wl-copy") {
			return "Wayland clipboard (wl-copy; local write acknowledgement)"
		}
		if os.Getenv("DISPLAY") != "" {
			if hasTrusted("xclip") {
				return "X11 clipboard (xclip; local write acknowledgement)"
			}
			if hasTrusted("xsel") {
				return "X11 clipboard (xsel; local write acknowledgement)"
			}
		}
	}
	return ""
}

func copyUnix(label, text string) (bool, error) {
	var name string
	var args []string
	switch {
	case strings.HasPrefix(label, "macOS"):
		name = "pbcopy"
	case strings.HasPrefix(label, "Wayland"):
		name, args = "wl-copy", []string{"--type", "text/plain"}
	case strings.Contains(label, "xclip"):
		name, args = "xclip", []string{"-selection", "clipboard", "-in"}
	case strings.Contains(label, "xsel"):
		name, args = "xsel", []string{"--clipboard", "--input"}
	default:
		return false, errors.New("unsupported clipboard provider")
	}
	path, err := trustedLauncher(name)
	if err != nil {
		return false, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Env = append(os.Environ(), "HS_ASSIST_ACTIVE=1")
	cmd.Stdin = strings.NewReader(text)
	if err := cmd.Run(); err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return false, errors.New("clipboard helper exceeded the 5 second limit")
		}
		return false, err
	}
	return true, nil
}

func hasTrusted(name string) bool { _, err := trustedLauncher(name); return err == nil }
