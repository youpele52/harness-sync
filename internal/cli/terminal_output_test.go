package cli

import (
	"regexp"
	"strings"
	"testing"

	"github.com/clipperhouse/displaywidth"
)

func TestTerminalMuseGrouping(t *testing.T) {
	const suffix = " Your Muse settings still apply. Helpers inherit this agent's tool and MCP limits."
	const no = ": Muse Code cannot disable delegation through the agent file, even with no tools." + suffix
	const other = "muse: agent `other`: Muse Code cannot limit delegation to unknown"
	notes := []string{
		"muse: agent `reader`" + no, "muse: agent `worker`" + no,
		"muse: agent `lead`: Muse Code cannot limit delegation to `scout`, `reviewer` through the agent file." + suffix,
		other, "keep [literal](link)\x1b",
	}
	o := &output{width: 100, rich: true, tty: true}
	o.warningNotes(notes, false, nil, nil)
	got := o.String()
	for _, want := range []string{"Delegation ban not carried over", "reader, worker", "Allowed helpers: guidance only", "lead: scout, reviewer", other, `keep [literal](link)\u001b`} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q: %s", want, got)
		}
	}
	if strings.Count(got, "Helpers inherit") != 1 {
		t.Fatalf("repeated or missing explanation: %s", got)
	}
	for _, verbose := range []bool{false, true} {
		o.Reset()
		o.rich, o.tty = verbose, verbose
		o.warningNotes(notes, verbose, nil, nil)
		if strings.Count(o.String(), "Helpers inherit") != 3 {
			t.Fatalf("lost original warnings: %s", o.String())
		}
	}
}

func TestTerminalMargins(t *testing.T) {
	for width, left := range map[int]int{16: 0, 24: 1, 32: 1, 40: 2, 64: 2, 80: 3, 100: 3} {
		o := &output{width: width, tty: true, rich: true}
		o.setMargins()
		o.title(1, bold, "Guide")
		o.block(bold, "Details")
		o.literal("--- old\n+++ new\n@@ -1 +1 @@\n")
		margin := strings.Repeat(" ", left)
		want := "\n" + margin + "Guide\n" + margin + "=====\n\n" + margin + "Details\n" + margin + "-------\n--- old\n+++ new\n@@ -1 +1 @@\n"
		if o.String() != want {
			t.Fatalf("width %d: unexpected spacing %q", width, o.String())
		}
		o.Reset()
		o.line("%s", strings.Repeat("界", 100))
		for line := range strings.Lines(o.String()) {
			if !strings.HasPrefix(line, margin) || displaywidth.String(strings.TrimSuffix(line, "\n")) > width-left {
				t.Fatalf("width %d: missing gutter or overflow %q", width, line)
			}
		}
	}
}

func TestTerminalLayoutPreservesGraphemes(t *testing.T) {
	sgr := regexp.MustCompile(`\x1b\[[0-9;]*m`)
	for _, width := range []int{16, 24, 32, 40, 64, 80, 100} {
		for _, cluster := range []string{"界", "e\u0301", "\U0001f469\u200d\U0001f4bb"} {
			o := &output{width: width, tty: true, rich: true, color: true}
			text := strings.Repeat(cluster, 117)
			o.styled(warning, "%s", text)
			var joined strings.Builder
			for line := range strings.Lines(sgr.ReplaceAllString(o.String(), "")) {
				line = strings.TrimSuffix(line, "\n")
				if displaywidth.String(line) > width || strings.Trim(strings.ReplaceAll(line, cluster, ""), " ") != "" {
					t.Fatalf("width %d: split or overflowing cluster: %q", width, line)
				}
				joined.WriteString(strings.TrimSpace(line))
			}
			if joined.String() != text {
				t.Fatalf("width %d: lost text", width)
			}
		}
	}
}

func TestTerminalRecoveryAdviceDoesNotRepeatUnscopedCommand(t *testing.T) {
	o := &output{width: 32, tty: true, rich: true}
	a := &assistance{Next: "Inspect hs rollback --recover --dry-run --json."}
	a.Code = "recovery_required"
	o.recovery("custom-state")
	o.nextStep(a, "custom-state", true)
	if strings.Count(o.String(), "hs rollback") != 1 || !strings.Contains(o.String(), "--state-dir custom-state") {
		t.Fatalf("ambiguous recovery instructions: %q", o.String())
	}
}

func TestTerminalInvalidPathBytes(t *testing.T) {
	const path = "valid\ufffd/\x9b2J\xff.txt"
	o := &output{width: 80, tty: true, rich: true}
	o.literal(path)
	if o.String() != "valid\ufffd/"+`\x9b2J\xff.txt` {
		t.Fatalf("unsafe or corrupted name %q", o.String())
	}
	var pipe output
	pipe.literal(path)
	if pipe.String() != path {
		t.Fatalf("pipe lost bytes: %q", pipe.String())
	}
}

func TestTerminalMonochromeLayoutAndLiterals(t *testing.T) {
	o := &output{width: 24, tty: true, rich: true}
	o.heading("sync", "Blocked by conflicts", failure)
	o.row("Destination", "Antigravity")
	o.command("hs rollback --recover --dry-run")
	o.literal("# [name](url)\n\x1b]52;c;x\a\r\u202e\u009b")
	want := "\nSYNC\n====\nBlocked by conflicts\n  Destination\n    Antigravity\n    hs rollback --recover --dry-run\n# [name](url)\n" + `\u001b]52;c;x\u0007\u000d\u202e\u009b`
	if o.String() != want {
		t.Fatalf("unsafe or unclear terminal output: %q", o.String())
	}
}

func TestPrimaryHeadingHierarchy(t *testing.T) {
	o := &output{width: 80, rich: true, tty: true, color: true}
	o.title(1, bold, "harness-sync dev")
	o.title(2, info, "Skill bundle SHA256")
	want := "\n\x1b[1;7m harness-sync dev \x1b[0m\n\n\x1b[1;36mSkill bundle SHA256\x1b[0m\n"
	if !strings.HasPrefix(o.String(), want) {
		t.Fatalf("unexpected guide hierarchy: %q", o.String())
	}
	o.Reset()
	o.heading("Harnesses", "9 automatic / 12 checked", info)
	if o.String() != "\n\x1b[1;7m HARNESSES \x1b[0m\n\x1b[36m9 automatic / 12 checked\x1b[0m\n" {
		t.Fatalf("heading emphasis leaked into counts: %q", o.String())
	}
}

func TestPrimaryHeadingFitsTerminal(t *testing.T) {
	o := &output{width: 8, rich: true, tty: true, color: true}
	o.heading("界界", "1", success)
	if o.String() != "\n\x1b[1;7m 界界 \x1b[0m\n\x1b[1;32m1\x1b[0m\n" {
		t.Fatalf("exact-fit title or status changed: %q", o.String())
	}
	o.Reset()
	o.title(1, bold, "123456789")
	if o.String() != "\n\x1b[1;7m12345678\x1b[0m\n\x1b[1;7m 9 \x1b[0m\n\n" {
		t.Fatalf("wrapped title overflow: %q", o.String())
	}
}

func TestHeadingKeepsOneTopMargin(t *testing.T) {
	for _, prefix := range []string{"Previous\n", "Previous\n\n"} {
		o := &output{width: 100, rich: true, tty: true}
		o.WriteString(prefix)
		o.heading("Harnesses", "9 automatic / 12 checked", info)
		if o.String() != "Previous\n\nHARNESSES\n=========\n9 automatic / 12 checked\n" {
			t.Fatalf("unexpected spacing: %q", o.String())
		}
	}
	plain := output{width: 80}
	plain.heading("Harnesses", "9 automatic / 12 checked", info)
	if plain.String() != "Harnesses   9 automatic / 12 checked\n" {
		t.Fatalf("redirected output changed: %q", plain.String())
	}
}
