package cli

import (
	"regexp"
	"strings"
	"testing"

	"github.com/clipperhouse/displaywidth"
)

func TestTerminalNarrowHistoryKeepsIDsCopyable(t *testing.T) {
	const id = "0123456789abcdef0123456789abcdef"
	for _, color := range []bool{false, true} {
		o := &output{width: 32, tty: true, rich: true, color: color}
		o.setMargins()
		history := o.historyTable("Run ID", tableColumn{"Outcome", 12}, tableColumn{"Eligibility", 12})
		history.row(id, "2026-12-31 00:00:00Z", "committed", "eligible")
		if !strings.Contains(o.String(), id) || !strings.Contains(o.String(), "Eligibility: eligible") {
			t.Fatal(o.String())
		}
	}
}

func TestTerminalCompactDetectionColumns(t *testing.T) {
	o := &output{width: 48, tty: true, rich: true}
	o.setMargins()
	table := o.table(tableColumn{"Harness", 18}, tableColumn{"Installed", 9}, tableColumn{"Selection", 12})
	table.row("GitHub Copilot CLI", "Unknown", "Check failed")
	lines := strings.Split(strings.TrimSpace(o.String()), "\n")
	if len(lines) != 2 || strings.Join(strings.Fields(lines[1]), " ") != "GitHub Copilot CLI Unknown Check failed" || displaywidth.String(lines[1]) > 48 {
		t.Fatal(o.String())
	}
}

func TestTerminalTableAlignment(t *testing.T) {
	sgr := regexp.MustCompile(`\x1b\[[0-9;]*m`)
	for _, width := range []int{24, 32, 48, 80, 100} {
		var plain string
		for _, color := range []bool{false, true} {
			o := &output{width: width, tty: true, rich: true, color: color}
			o.setMargins()
			table := o.fileTable()
			table.row("create", "agent", "測試/"+strings.Repeat("界", 30)+"/name")
			table.row("update", "skill", "unsafe\x1b[2J")
			text := sgr.ReplaceAllString(o.String(), "")
			if !color {
				plain = text
			}
			if plain != text || strings.Contains(o.String(), "\x1b") != color || strings.Contains(text, "\x1b") || !strings.Contains(text, `unsafe\u001b[2J`) || strings.Count(text, "界") != 30 {
				t.Fatalf("width %d: changed or unsafe cells %q", width, text)
			}
			for line := range strings.SplitSeq(text, "\n") {
				if displaywidth.String(line) > width-len(o.margin) {
					t.Fatalf("width %d: overflow %q", width, line)
				}
			}
			if width <= 32 {
				if !strings.Contains(text, "Kind: agent") || !strings.Contains(text, "Destination:") {
					t.Fatal(text)
				}
			} else {
				lines := strings.Split(text, "\n")
				if strings.Index(lines[0], "Destination") != strings.Index(lines[1], "測試") {
					t.Fatal(text)
				}
			}
		}
	}
}
