package cli

import (
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// moves lists what the README says to use after each retired default.
var moves = map[string]struct{ harness, to, firstLine string }{
	"gemini": {"antigravity", ".gemini/config", "from=~/.gemini to=~/.gemini/config"},
	"cursor": {"grok", ".grok", "from=~/.cursor to=~/.grok"},
}

// readmeMove runs the README's own commands, so they cannot drift from this.
func readmeMove(t *testing.T, old string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the README's PowerShell commands are not tested")
	}
	// The commands are inside a numbered list, so they are indented.
	text := strings.ReplaceAll(readFile(t, filepath.Join("..", "..", "README.md")), "\n   ", "\n")
	first := moves["gemini"].firstLine
	_, block, ok := strings.Cut(text, "```sh\n"+first)
	block, _, end := strings.Cut(block, "```")
	if !ok || !end || !strings.Contains(text, "`"+moves["cursor"].firstLine+"`") {
		t.Fatal("the README lost its move commands")
	}
	cmd := exec.Command("/bin/sh", "-eu", "-c", moves[old].firstLine+block)
	cmd.Env = []string{"HOME=" + os.Getenv("HOME"), "PATH=/usr/bin:/bin"}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v %s", err, out)
	}
	return string(out)
}

func TestSyncMovesARetiredDefault(t *testing.T) {
	eachRetired(t, func(t *testing.T, old retiredCase) {
		move := moves[old.name]
		base, left, _ := upgraded(t, old)
		from, to := filepath.Join(base, old.dir), filepath.Join(base, move.to)
		writeFile(t, filepath.Join(from, "settings.json"), "mine")
		writeFile(t, filepath.Join(from, "history", "log"), "mine")
		skill := readFile(t, filepath.Join(from, "skills", "notes", "SKILL.md"))

		if out := readmeMove(t, old.name); out != "" {
			t.Fatal(out)
		}
		if readFile(t, filepath.Join(to, "skills", "notes", "SKILL.md")) != skill || readFile(t, filepath.Join(from, "settings.json")) != "mine" || readFile(t, filepath.Join(from, "history", "log")) != "mine" {
			t.Fatal("moved the wrong files")
		}
		if len(cursorFiles(t, from)) != 0 {
			t.Fatal(cursorFiles(t, from))
		}
		// A second run must not nest one folder in the other.
		writeFile(t, filepath.Join(from, "skills", "late", "SKILL.md"), "mine")
		if out := readmeMove(t, old.name); !strings.Contains(out, "Already there, not moved: "+filepath.Join(to, "skills")) {
			t.Fatal(out)
		}
		if _, err := os.Lstat(filepath.Join(to, "skills", "skills")); !os.IsNotExist(err) {
			t.Fatal(err)
		}
		if err := os.RemoveAll(filepath.Join(from, "skills")); err != nil {
			t.Fatal(err)
		}

		runText(t, 0, "source", "set", move.harness)
		if got := runSync(t, 0, "--dry-run", "--switch-source"); got.Status != "planned" || len(got.Conflicts) != 0 {
			t.Fatalf("%+v", got)
		}
		if got := runSync(t, 0, "--switch-source"); got.Status != "synced" || !got.SourceChanged {
			t.Fatalf("%+v", got)
		}
		link := filepath.Join(base, ".agents", "skills", "notes")
		if target, err := os.Readlink(link); err == nil && target != filepath.Join(to, "skills", "notes") {
			t.Fatal(target)
		}
		if readFile(t, filepath.Join(link, "SKILL.md")) != skill || !strings.Contains(readFile(t, filepath.Join(base, ".codex", "agents", "lead.toml")), "Text") {
			t.Fatal("Codex lost an item")
		}
		// Nothing selects Claude Code here, so its link is broken until it is named.
		link = filepath.Join(base, ".claude", "skills", "notes", "SKILL.md")
		if runtime.GOOS != "windows" {
			if _, err := os.Stat(link); !os.IsNotExist(err) {
				t.Fatal(err)
			}
		}
		runSync(t, 0, "--switch-source", "--target", "claude-code")
		if readFile(t, link) != skill {
			t.Fatal("Claude Code lost a skill")
		}
		runSync(t, 0, "--dry-run", "--prune")
		if got := runSync(t, 0, "--prune"); got.Status != "synced" || len(cursorFiles(t, left)) != 0 || len(got.Kept) != 0 {
			t.Fatalf("%+v", got)
		}
		if got := runSync(t, 0, "--status"); got.Status != "clean" || mentions(got.Warnings, "no longer supported") {
			t.Fatalf("%+v", got)
		}
	})
}

const moveSteps = "If Cursor or Gemini CLI was your default source"

func TestSyncPointsToTheMove(t *testing.T) {
	eachRetired(t, func(t *testing.T, old retiredCase) {
		move := moves[old.name]
		base, _, _ := upgraded(t, old)
		from, to := filepath.Join(base, old.dir), filepath.Join(base, move.to)
		// The hint is a line of its own, and the error keeps its text.
		expect := func(problem, exists string, args ...string) {
			t.Helper()
			got := runSync(t, 3, args...)
			want := []string{"Your own skills and agents are still in " + from + ".", "`skills` and `agents`", to, moveSteps}
			if len(got.Errors) != 2 || !strings.HasSuffix(got.Errors[0], problem) || !mentions(got.Errors[1:], want...) || strings.Contains(got.Errors[1], "one by one") != (exists != "") || !strings.Contains(got.Errors[1], exists) {
				t.Fatalf("%v: %q", args, got.Errors)
			}
		}
		const only = "claude-code contains only managed or linked definitions; select an independent source"
		setSource(t, "claude-code")
		before := tree(t, from)
		for _, args := range [][]string{{"--switch-source"}, {"--prune"}, {"--status"}} {
			expect(only, "", args...)
		}
		for _, command := range []string{"diff", "validate", "doctor"} {
			if d := readDiagnostic(t, 3, command); !slices.ContainsFunc(d.Issues, func(f finding) bool {
				return strings.Contains(f.Message, only) && strings.Contains(f.Message, moveSteps)
			}) {
				t.Fatalf("%s %+v", command, d)
			}
		}
		managed := "cannot import over managed output " + filepath.Join(base, ".claude", "skills", "notes")
		expect(managed, "", "--import-from", move.harness, "--source-root", from)

		// The replacement itself is the default, before anything was moved.
		setSource(t, move.harness)
		expect("", "", "--switch-source")
		expect("import needs a different saved default; use hs source set", "", "--import-from", move.harness, "--source-root", from)
		writeFile(t, filepath.Join(to, "skills", "own", "SKILL.md"), "---\nname: own\ndescription: Mine\n---\nText\n")
		reader := map[string]string{"antigravity": "grok", "grok": "antigravity"}[move.harness]
		if old.name == "gemini" { // ~/.grok is not inside ~/.cursor
			got := runSync(t, 3, "--import-from", reader, "--source-root", from)
			if len(got.Errors) != 2 || !strings.Contains(got.Errors[0], "overlapping paths: ") || !mentions(got.Errors[1:], to+" already has `skills`", "one by one") {
				t.Fatalf("%q", got.Errors)
			}
		}
		if !maps.Equal(before, func() map[string]string {
			files := tree(t, from)
			maps.DeleteFunc(files, func(path, _ string) bool { return strings.HasPrefix(path, to+string(filepath.Separator)) })
			return files
		}()) {
			t.Fatal("hs changed the old folder")
		}
	})
}

func TestSyncDoesNotPointToTheMoveOtherwise(t *testing.T) {
	const only = "claude-code contains only managed or linked definitions; select an independent source"
	single := func(t *testing.T, problem string, args ...string) {
		t.Helper()
		if got := runSync(t, 3, args...); len(got.Errors) != 1 || !strings.Contains(got.Errors[0], problem) || strings.Contains(got.Errors[0], moveSteps) {
			t.Fatalf("%q", got.Errors)
		}
	}
	t.Run("another last source", func(t *testing.T) {
		base := syntheticHome(t)
		setSource(t, "opencode")
		runSync(t, 0, "--target", "claude-code")
		writeFile(t, filepath.Join(base, ".gemini", "skills", "notes", "SKILL.md"), "---\nname: notes\ndescription: Mine\n---\nText\n")
		setSource(t, "claude-code")
		single(t, only, "--target", "codex")
		single(t, "cannot import over managed output", "--import-from", "opencode")
		setSource(t, "antigravity")
		folder := filepath.Join(base, ".gemini", "config")
		_, missing := os.Lstat(folder) // each system has its own words
		if !errors.Is(missing, os.ErrNotExist) {
			t.Fatal(missing)
		}
		single(t, folder+": "+errors.Unwrap(missing).Error(), "--target", "codex")
	})
	eachRetired(t, func(t *testing.T, old retiredCase) {
		base, _, _ := upgraded(t, old)
		from := filepath.Join(base, old.dir)
		setSource(t, "claude-code")
		// An import from another folder has nothing to do with the old one.
		other := filepath.Join(base, "other")
		writeFile(t, filepath.Join(other, "skills", "notes", "SKILL.md"), "---\nname: notes\ndescription: Mine\n---\nText\n")
		single(t, "cannot import over managed output", "--import-from", "copilot", "--source-root", other)
		// Nothing of the user's own is left: only what hs wrote, or nothing.
		for _, name := range []string{"skills", "agents"} {
			if err := os.RemoveAll(filepath.Join(from, name)); err != nil {
				t.Fatal(err)
			}
		}
		single(t, only, "--switch-source")
		writeFile(t, filepath.Join(from, "agents", "lead.md"), readFile(t, filepath.Join(base, ".claude", "agents", "lead.md")))
		single(t, only, "--switch-source")
	})
}

// ownItems gives a harness that hs already synced to its own skill and agent.
func ownItems(t *testing.T, base string) {
	t.Helper()
	newItem(t, base, "claude-code")
	claudeAgent(t, base, "mine", "Text")
}

// The new default may have items of its own. The move still comes first, and
// then an import brings those items over.
func TestSyncMovesARetiredDefaultAndImportsTheRest(t *testing.T) {
	eachRetired(t, func(t *testing.T, old retiredCase) {
		move := moves[old.name]
		base, left, _ := upgraded(t, old)
		from, to := filepath.Join(base, old.dir), filepath.Join(base, move.to)
		ownItems(t, base)
		setSource(t, "claude-code")
		got := runSync(t, 3, "--import-from", move.harness, "--source-root", from)
		if len(got.Errors) != 2 || !strings.Contains(got.Errors[0], "cannot import over managed output") || !mentions(got.Errors[1:], from, to, moveSteps) {
			t.Fatalf("%q", got.Errors)
		}
		readmeMove(t, old.name)
		setSource(t, move.harness)
		runSync(t, 0, "--switch-source")
		runSync(t, 0, "--switch-source", "--target", "claude-code")
		mine := []string{filepath.Join(base, ".claude", "agents", "mine.md"), filepath.Join(base, ".claude", "skills", "own", "SKILL.md")}
		before := []string{readFile(t, mine[0]), readFile(t, mine[1])}
		if got := runSync(t, 0, "--import-from", "claude-code", "--dry-run"); len(got.Operations) != 2 {
			t.Fatalf("%+v", got)
		}
		if got := runSync(t, 0, "--import-from", "claude-code"); len(got.Completed) != 2 {
			t.Fatalf("%+v", got)
		}
		readFile(t, filepath.Join(to, "agents", "mine.md"))
		readFile(t, filepath.Join(to, "skills", "own", "SKILL.md"))
		runSync(t, 0)
		readFile(t, filepath.Join(base, ".codex", "agents", "mine.toml"))
		readFile(t, filepath.Join(base, ".agents", "skills", "own", "SKILL.md"))
		if got := runSync(t, 0, "--target", "claude-code"); got.Status != "clean" {
			t.Fatalf("%+v", got)
		}
		if readFile(t, mine[0]) != before[0] || readFile(t, mine[1]) != before[1] {
			t.Fatal("changed the originals in Claude Code")
		}
		runSync(t, 0, "--prune")
		if got := runSync(t, 0, "--status"); got.Status != "clean" || len(cursorFiles(t, left)) != 0 {
			t.Fatalf("%+v", got)
		}
	})
}

// Importing works where hs never wrote copies into the new default.
func TestSyncImportsARetiredDefaultWithoutCopies(t *testing.T) {
	eachRetired(t, func(t *testing.T, old retiredCase) {
		move := moves[old.name]
		base, left, _ := upgraded(t, old)
		from := filepath.Join(base, old.dir)
		other := filepath.Join(base, "fresh")
		t.Setenv("CLAUDE_CONFIG_DIR", other)
		writeFile(t, filepath.Join(other, "skills", "own", "SKILL.md"), "---\nname: own\ndescription: Mine\n---\nText\n")
		setSource(t, "claude-code")
		before := tree(t, filepath.Join(from, "skills"))
		if got := runSync(t, 0, "--import-from", move.harness, "--source-root", from); len(got.Completed) != 2 {
			t.Fatalf("%+v", got)
		}
		readFile(t, filepath.Join(other, "agents", "lead.md"))
		readFile(t, filepath.Join(other, "skills", "notes", "SKILL.md"))
		runSync(t, 0, "--switch-source")
		runSync(t, 0, "--prune")
		if got := runSync(t, 0, "--status"); got.Status != "clean" || len(cursorFiles(t, left)) != 0 || !maps.Equal(before, tree(t, filepath.Join(from, "skills"))) {
			t.Fatalf("%+v", got)
		}
	})
}
