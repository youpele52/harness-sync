//go:build !windows

package handoff

import (
	"testing"
)

func TestUnixClipboardDoesNotUseSSHClipboardImplicitly(t *testing.T) {
	t.Setenv("SSH_CONNECTION", "fixture")
	t.Setenv("SSH_TTY", "")
	t.Setenv("TMUX", "")
	if got := clipboardLabel(); got != "" {
		t.Fatalf("implicit SSH clipboard provider = %q", got)
	}
}

func TestUnixClipboardRejectsUnknownProviderWithoutLaunching(t *testing.T) {
	confirmed, err := copyUnix("unknown fixture provider", "synthetic clipboard text")
	if err == nil || confirmed {
		t.Fatalf("unknown clipboard provider = %v, %v", confirmed, err)
	}
}
