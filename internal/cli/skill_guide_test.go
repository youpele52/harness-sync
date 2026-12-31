package cli

import (
	"bytes"
	"io"
	"regexp"
	"strings"
	"testing"

	"github.com/clipperhouse/displaywidth"

	harnessskill "harness-sync/skills/harness-sync"
)

func TestSkillGuidePlainBundleBytes(t *testing.T) {
	syntheticHome(t)
	t.Setenv("COLUMNS", "32")
	digest, err := harnessskill.Digest()
	if err != nil {
		t.Fatal(err)
	}
	var want bytes.Buffer
	want.WriteString("harness-sync " + Version + " | skill bundle sha256 " + digest + "\n\n")
	for _, full := range []bool{false, true} {
		paths := []string{"SKILL.md"}
		if full {
			paths = []string{"references/commands.md", "references/recovery.md"}
		}
		for _, name := range paths {
			data, err := harnessskill.Read(name)
			if err != nil {
				t.Fatal(err)
			}
			if full {
				want.WriteString("\n\n--- " + name + " ---\n\n")
			}
			want.Write(data)
		}
		var got bytes.Buffer
		if code := printSkillBundle(&got, full); code != 0 || !bytes.Equal(got.Bytes(), want.Bytes()) {
			t.Fatalf("full=%t: exit %d, redirected guide differs from bundle", full, code)
		}
	}
}

func TestSkillGuideEmbeddedRendering(t *testing.T) {
	files, err := readSkillGuide(true)
	if err != nil {
		t.Fatal(err)
	}
	digest, err := harnessskill.Digest()
	if err != nil {
		t.Fatal(err)
	}
	for _, color := range []bool{false, true} {
		o := &output{width: 32, tty: true, rich: true, color: color}
		var out bytes.Buffer
		if err := writeSkillGuide(&out, o, digest, files); err != nil {
			t.Fatal(err)
		}
		s := out.String()
		shell := "\n    " + o.paint(codeTone, "hs --source claude-code --target droid --dry-run") + "\n"
		for _, part := range []string{digest, "Skill metadata", "name: harness-sync", "references/commands.md", "references/recovery.md", shell} {
			if !strings.Contains(s, part) {
				t.Fatalf("color=%t: missing %q in rendered guide", color, part)
			}
		}
		if strings.Contains(s, "```sh") || strings.Contains(s, "\x1b") != color {
			t.Fatalf("color=%t: raw Markdown or unexpected color mode", color)
		}
		if color && (!strings.Contains(s, o.paint(headingTone, " Operating harness-sync ")) || !strings.Contains(s, o.paint(codeTone, "hs skill --full"))) {
			t.Fatal("heading and command must be styled as distinct units")
		}
	}
}

func TestSkillGuideWindowsLineEndings(t *testing.T) {
	const doc = "---\nname: example\ndescription: Test\n---\n# Guide\n\n```sh\nhs diff\n```\n"
	render := func(s string) string {
		o := &output{width: 40, rich: true, tty: true}
		if !renderGuideDocument(o, s) {
			t.Fatal("guide rejected")
		}
		return o.String()
	}
	if got := render(strings.ReplaceAll(doc, "\n", "\r\n")); got != render(doc) {
		t.Fatalf("Windows line endings changed metadata or command layout: %q", got)
	}
}

func TestSkillGuideTitleSpacing(t *testing.T) {
	o := &output{width: 32, tty: true, rich: true, color: true}
	if !renderGuideDocument(o, "# Guide\n\nBody\n") || o.String() != "\n\x1b[1;7m Guide \x1b[0m\n\nBody\n" {
		t.Fatalf("unexpected guide title spacing: %q", o.String())
	}
}

func TestSkillGuideHeadingDepth(t *testing.T) {
	for _, color := range []bool{false, true} {
		seen := map[string]bool{}
		for depth := 1; depth <= 6; depth++ {
			o := &output{width: 24, rich: true, tty: true, color: color}
			mark := strings.Repeat("#", depth)
			if !renderGuideDocument(o, mark+" Harness Assist\n"+mark+" Stop conditions\n") {
				t.Fatal("heading rejected")
			}
			s := o.String()
			if strings.Contains(s, "#") || seen[s] || !strings.Contains(s, "Harness Assist") || !strings.Contains(s, "Stop conditions") {
				t.Fatalf("unrendered or indistinct heading at depth %d: %q", depth, s)
			}
			seen[s] = true
		}
	}
	o := &output{width: 16, rich: true, tty: true}
	if !renderGuideDocument(o, "###### Wide 界面 heading\n") || o.String() != "     Wide 界面\n     heading\n" {
		t.Fatalf("misaligned heading: %q", o.String())
	}
}

func TestSkillGuideNarrowMonochrome(t *testing.T) {
	const command = "hs --source claude-code --target droid --dry-run"
	const doc = "## Before applying\n\n12. Check **every** destination using `" + command + "`.\n\n" +
		"See [examples](references/commands.md) first.\n\n```sh\n" + command + "\n```\n"
	longWord := strings.Repeat("界e\u0301", 20)
	o := &output{width: 24, tty: true, rich: true}
	if !renderGuideDocument(o, doc+"\n"+longWord+"\n") {
		t.Fatal("unsupported guide markup")
	}
	s := o.String()
	for _, part := range []string{"12. Check *every*\n    destination", "`" + command + "`.", "examples\n(references/commands.md)", "\n    " + command + "\n"} {
		if !strings.Contains(s, part) {
			t.Fatalf("missing %q in %q", part, s)
		}
	}
	for line := range strings.SplitSeq(s, "\n") {
		if !strings.Contains(line, command) && displaywidth.String(line) > o.width {
			t.Fatalf("wide prose: %q", line)
		}
		if strings.HasPrefix(line, "\u0301") || strings.Contains(line, "\x1b") {
			t.Fatalf("broken cluster or unexpected color: %q", line)
		}
	}
	if !strings.HasSuffix(strings.ReplaceAll(s, "\n", ""), longWord) {
		t.Fatalf("wide word lost content: %q", s)
	}
}

func TestSkillGuideWrapsStyledWords(t *testing.T) {
	for _, color := range []bool{false, true} {
		o := &output{width: 10, tty: true, rich: true, color: color}
		if !renderGuideDocument(o, "**computer**.\n\n- **界界界界界**.\n\n`hs skill --full`.\n") {
			t.Fatal("guide rejected")
		}
		got := o.String()
		if !strings.Contains(got, "hs skill --full") {
			t.Fatalf("command split: %q", got)
		}
		if color && !strings.Contains(got, o.paint(bold, "界界界界")+"\n  "+o.paint(bold, "界")+".") {
			t.Fatalf("wrapped emphasis lost its style: %q", got)
		}
		if !color && !strings.HasPrefix(got, "*computer*\n.\n") {
			t.Fatalf("expected punctuation to wrap: %q", got)
		}
		visible := regexp.MustCompile(`\x1b\[[0-9;]*m`).ReplaceAllString(got, "")
		for line := range strings.SplitSeq(visible, "\n") {
			if !strings.Contains(line, "hs skill --full") && displaywidth.String(line) > o.width {
				t.Fatalf("overflow: %q", line)
			}
		}
	}
}

func TestSkillGuideGraphemeAcrossStyles(t *testing.T) {
	for _, width := range []int{10, 20} {
		o := &output{width: width, tty: true, rich: true, color: true}
		if !renderGuideDocument(o, "**1234567890**\ufe0f!\n") {
			t.Fatal("guide rejected")
		}
		want := o.paint(bold, "1234567890\ufe0f") + "!\n"
		if width == 10 {
			want = o.paint(bold, "123456789") + "\n" + o.paint(bold, "0\ufe0f") + "!\n"
		}
		if o.String() != want {
			t.Fatalf("width %d: unexpected style or line break in grapheme: %q", width, o.String())
		}
	}
}

func TestSkillGuideNestedLists(t *testing.T) {
	o := &output{width: 20, rich: true, tty: true}
	if !renderGuideDocument(o, "1. Parent\n   - Child with several words\n2. Sibling\n") {
		t.Fatal("nested list rejected")
	}
	if !strings.Contains(o.String(), "   - Child with\n     several words\n2. Sibling\n") {
		t.Fatalf("lost list hierarchy: %q", o.String())
	}
}

func TestSkillGuideBlockFirstItem(t *testing.T) {
	o := &output{width: 40, rich: true, tty: true}
	if !renderGuideDocument(o, "1. ```sh\n   hs diff\n   ```\n2. Review\n") ||
		!strings.Contains(o.String(), "1.\n       hs diff\n2. Review\n") {
		t.Fatalf("lost ordered command: %q", o.String())
	}
}

func TestSkillGuideCommonMark(t *testing.T) {
	o := &output{width: 64, tty: true, rich: true, color: true}
	doc := "Review\n======\n\n> Keep __local edits__ and ``a ` b``.\n\n- Check\n  the [guide](https://example.org/a(b)).\n"
	if !renderGuideDocument(o, doc) {
		t.Fatal("valid Markdown was not rendered")
	}
	for _, part := range []string{"Review", "│", o.paint(bold, "local"), o.paint(codeTone, "a ` b"), "https://example.org/a(b)", "Check the"} {
		if !strings.Contains(o.String(), part) {
			t.Fatalf("missing %q in %q", part, o.String())
		}
	}
}

func TestSkillGuideUnsupportedReferenceFallsBackOnce(t *testing.T) {
	const main = "# Guide\n\nUse `hs`.\n"
	const first = "# Commands\n\n```sh\nhs --help\n```\n"
	for _, last := range []string{"<div>html</div>", "![image](local)", "## **![image](local)**", "---\nname: hs\n"} {
		files := []guideFile{{"SKILL.md", []byte(main)}, {"references/a.md", []byte(first)}, {"references/b.md", []byte(last)}}
		o := &output{width: 32, tty: true, rich: true, color: true}
		var out bytes.Buffer
		if err := writeSkillGuide(&out, o, "digest", files); err != nil {
			t.Fatal(err)
		}
		want := "harness-sync " + Version + " | skill bundle sha256 digest\n\n" + main +
			"\n\n--- references/a.md ---\n\n" + first + "\n\n--- references/b.md ---\n\n" + last
		if out.String() != want {
			t.Fatalf("expected the entire original bundle once, got %q", out.String())
		}
	}
}

type failedGuideWrite struct{ calls int }

func (w *failedGuideWrite) Write([]byte) (int, error) {
	w.calls++
	return 0, io.ErrClosedPipe
}

func TestSkillGuideWriteFailureDoesNotRetry(t *testing.T) {
	for _, rich := range []bool{true, false} {
		o := &output{width: 32, tty: rich, rich: rich}
		var out failedGuideWrite
		err := writeSkillGuide(&out, o, "digest", []guideFile{{"SKILL.md", []byte("# Guide\n")}})
		if err != io.ErrClosedPipe || out.calls != 1 {
			t.Fatalf("rich=%t: got %d writes and error %v", rich, out.calls, err)
		}
	}
}
