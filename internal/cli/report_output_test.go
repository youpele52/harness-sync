package cli

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"harness-sync/internal/inspection"
	"harness-sync/internal/syncer"
)

func TestTerminalCleanupRequiresScopedAdvice(t *testing.T) {
	base, _ := oldCursor(t)
	t.Setenv("PATH", filepath.Join(base, "empty"))
	f := syncFlags{dry: true, workers: 1, targets: targetNames{"grok"}, targetRoot: filepath.Join(base, "my folder"), cleanup: &cleanupScope{}}
	r, err := f.run()
	if err != nil {
		t.Fatal(err)
	}
	command, _ := suggested(t, r.Warnings, "Cursor is no longer supported")
	for _, rich := range []bool{false, true} {
		o := &output{width: 32, tty: true, rich: rich, home: base}
		o.reportNotes(r, f)
		if !strings.Contains(o.String(), "\n    "+command+"\n") {
			t.Fatalf("lost the scoped command: %q", o.String())
		}
		// Neither an unrelated message nor a different scope is advice.
		other := "hs --prune --target-root-for grok=" + filepath.Join(base, "other")
		o.Reset()
		o.reportNotes(syncer.Report{Warnings: []string{
			"source warning" + syncer.CleanUp + command,
			"grok still loads review until you clean up." + syncer.CleanUp + other,
			"source warning" + syncer.CleanUp + "bad\x1b[2J\u202e",
		}}, f)
		text := o.String()
		if strings.Contains(text, command) || strings.Contains(text, other) || strings.ContainsAny(text, "\x1b\u202e") || !strings.Contains(text, "bad") {
			t.Fatalf("warning promoted, lost or unsafe: %q", text)
		}
	}
}

func TestTerminalCleanupSeparatorInPathAndUnsafeFallback(t *testing.T) {
	root := filepath.Join(t.TempDir(), "folder"+syncer.CleanUp+"not a command")
	targets := []inspection.Target{{Name: "grok", Root: root}}
	command := (syncFlags{}).pruneTargets("opencode", false, targets)
	f := syncFlags{cleanup: &cleanupScope{own: command, targets: targets}}
	const head = "grok still loads review until you clean up."
	o := &output{width: 24, tty: true, rich: true}
	o.reportNotes(syncer.Report{Warnings: []string{head + syncer.CleanUp + command}}, f)
	if !strings.Contains(o.String(), "\n    "+command+"\n") {
		t.Fatal(o.String())
	}
	for _, unsafe := range []string{unsafePrune, command + "\u202e"} {
		f.cleanup.own = unsafe
		o.Reset()
		o.reportNotes(syncer.Report{Warnings: []string{head + syncer.CleanUp + unsafe}}, f)
		text := o.String()
		if strings.Contains(text, "\u202e") || strings.Contains(text, "hs --prune --target-root-for") || !strings.Contains(strings.Join(strings.Fields(text), " "), "same options as this run") {
			t.Fatalf("expected prose, not a pasteable command: %q", text)
		}
	}
}

func TestTerminalStateAdviceAppliesOnlyToStatefulCommands(t *testing.T) {
	for _, tc := range []struct{ code, operation, scoped string }{
		{"scope", "sync", ""},
		{"no_source", "sync", "hs source show"},
		{"failed", "update", "hs skill status"},
		{"conflict", "sync", "hs diff"},
	} {
		a := describe(syncer.AssistRecord{Code: tc.code, Operation: tc.operation})
		o := &output{width: 100, tty: true, rich: true}
		o.nextStep(a, "custom-state", false)
		got := o.String()
		if !strings.Contains(got, a.Next) || strings.Contains(got, "--state-dir") != (tc.scoped != "") ||
			tc.scoped != "" && !strings.Contains(got, "--state-dir with "+tc.scoped+".") {
			t.Fatalf("%s: wrong command scope: %s", tc.code, got)
		}
	}
}

func TestTerminalRecoveryPreservesStateDirectory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "private state")
	for _, r := range []syncer.Report{
		{Mode: "sync", Status: "recovery_required"},
		{Mode: "dry-run", Status: "error", FailureCode: "recovery_required"},
	} {
		o := &output{width: 24, rich: true, tty: true}
		o.summary(r, syncFlags{state: dir})
		var commands []string
		for line := range strings.SplitSeq(o.String(), "\n") {
			if strings.HasPrefix(line, "    hs ") {
				commands = append(commands, strings.TrimSpace(line))
			}
		}
		if len(commands) != 1 || !slices.Equal(shellWords(commands[0]), []string{"hs", "rollback", "--recover", "--dry-run", "--state-dir", dir}) {
			t.Fatalf("recovery preview changed scope: %q", o.String())
		}
	}
}

func TestTerminalSourceRecoveryIncludesCleanStatePath(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "private state")
	o := &output{width: 32, rich: true, tty: true}
	a := incident("source", "recovery_required", syncer.Report{Exit: 3}, nil)
	o.nextStep(a, dir+string(filepath.Separator), false)
	_, command, found := strings.Cut(o.String(), "    hs ")
	if !found || !slices.Equal(shellWords("hs "+strings.TrimSpace(command)), []string{"hs", "rollback", "--recover", "--dry-run", "--state-dir", dir}) {
		t.Fatalf("missing or misquoted recovery command: %q", o.String())
	}
}

func TestTerminalFullDiffKeepsLiteralLines(t *testing.T) {
	o := &output{width: 24, tty: true, rich: true, color: true}
	line := "+**not bold** [link](https://example.test/)  "
	o.diffText(line + "\n-\x1b[2J\u202eold")
	if got := o.String(); got != line+"\n-\\u001b[2J\\u202eold\n" {
		t.Fatalf("diff wrapped, styled or unsafe: %q", got)
	}
}
