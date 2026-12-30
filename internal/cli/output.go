package cli

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/term"

	"harness-sync/internal/state"
)

// Human reports fit narrow terminals and remain readable when piped. JSON
// uses the original report values, never these abbreviated display strings.
type output struct {
	strings.Builder
	width int
	home  string
}

func newOutput(w io.Writer) *output {
	width := 80
	if f, ok := w.(*os.File); ok && term.IsTerminal(int(f.Fd())) {
		if cols, _, err := term.GetSize(int(f.Fd())); err == nil && cols > 0 {
			width = cols
		}
	} else if cols, err := strconv.Atoi(os.Getenv("COLUMNS")); err == nil && cols > 0 {
		width = cols
	}
	home, _ := os.UserHomeDir()
	return &output{width: max(24, min(width, 100)), home: home}
}

func (o *output) flush(w io.Writer) error { _, err := io.WriteString(w, o.String()); return err }

func (o *output) path(p string) string {
	if o.home != "" {
		if rel, err := filepath.Rel(o.home, p); err == nil && filepath.IsLocal(rel) {
			if rel == "." {
				return "~"
			}
			return "~" + string(filepath.Separator) + rel
		}
	}
	return p
}

func harnessName(id string) string {
	if id == "claude" {
		id = "claude-code"
	}
	if name := displayNames[id]; name != "" {
		return name
	}
	if name := state.RetiredDisplayName(id); name != "" {
		return name
	}
	return id
}

func countLabel(n int, label string) string {
	if n != 1 {
		label += "s"
	}
	return fmt.Sprintf("%d %s", n, label)
}

func (o *output) line(format string, args ...any) {
	text := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, fmt.Sprintf(format, args...))
	if utf8.RuneCountInString(text) <= o.width {
		o.WriteString(strings.TrimRight(text, " "))
		o.WriteByte('\n')
		return
	}
	runes := []rune(text)
	limit := o.width
	for len(runes) > limit {
		at := limit
		for at > limit/2 && runes[at] != ' ' {
			at--
		}
		if runes[at] != ' ' {
			at = limit
		}
		o.WriteString(strings.TrimRight(string(runes[:at]), " "))
		o.WriteString("\n    ")
		runes = runes[at:]
		for len(runes) > 0 && runes[0] == ' ' {
			runes = runes[1:]
		}
		limit = o.width - 4
	}
	o.WriteString(strings.TrimRight(string(runes), " "))
	o.WriteByte('\n')
}

func (o *output) section(title string) {
	if o.Len() > 0 {
		o.WriteByte('\n')
	}
	o.line("%s", title)
}

func (o *output) row(label, value string) {
	if len(label) > 20 || (len(value)+24 > o.width && o.width < 52) {
		o.line("  %s", label)
		o.line("    %s", value)
		return
	}
	o.line("  %-20s  %s", label, value)
}

func (o *output) list(title string, items []string, limit int) {
	if len(items) == 0 {
		return
	}
	o.section(title)
	for _, item := range items[:min(limit, len(items))] {
		o.line("  %s", item)
	}
	if len(items) > limit {
		o.line("  + %d more. Add --verbose for all details.", len(items)-limit)
	}
}

func parseOptions(flags *flag.FlagSet, args []string, stdout io.Writer) (int, bool) {
	stderr, usage := flags.Output(), flags.Usage
	flags.SetOutput(io.Discard)
	flags.Usage = func() {}
	err := flags.Parse(args)
	flags.SetOutput(stderr)
	flags.Usage = usage
	if err == flag.ErrHelp {
		flags.SetOutput(stdout)
		usage()
		return 0, true
	}
	if err != nil || flags.NArg() != 0 {
		if err == nil {
			err = fmt.Errorf("unexpected argument %q", flags.Arg(0))
		}
		o := newOutput(stderr)
		o.line("Error: %s", err)
		_ = o.flush(stderr)
		usage()
		return 2, true
	}
	return 0, false
}

func optionValue(name string) string {
	switch name {
	case "history":
		return "on|off"
	case "method":
		return "MODE"
	case "harness", "source", "target", "render-target", "inspect-target", "import-from":
		return "HARNESS"
	case "root", "target-root-for":
		return "HARNESS=ABSOLUTE_DIR"
	case "auto":
		return "on|off|status"
	case "claude-sha256", "omp-sha256":
		return "SHA256"
	case "skill", "agent":
		return "ID"
	case "to":
		return "RUN_ID"
	case "workers", "keep-runs":
		return "N"
	default:
		return "DIR"
	}
}

func printOptions(flags *flag.FlagSet, usage string) {
	o := newOutput(flags.Output())
	for _, line := range strings.Split(usage, "\n") {
		o.line("%s", line)
	}
	o.section("Options")
	flags.VisitAll(func(f *flag.Flag) {
		label := "--" + f.Name
		if boolean, ok := f.Value.(interface{ IsBoolFlag() bool }); !ok || !boolean.IsBoolFlag() {
			label += " " + optionValue(f.Name)
		}
		usage := f.Usage
		if usage != "" {
			usage = strings.ToUpper(usage[:1]) + usage[1:]
		}
		if f.Name == "workers" {
			usage += " (default " + f.DefValue + ")"
		}
		if len(label) > 20 || o.width < 60 {
			o.line("  %s", label)
			o.line("    %s", usage)
		} else {
			o.row(label, usage)
		}
	})
	_ = o.flush(flags.Output())
}
