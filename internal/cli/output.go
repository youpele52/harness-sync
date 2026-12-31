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

	"github.com/clipperhouse/displaywidth"
	"golang.org/x/term"

	"harness-sync/internal/prompt"
	"harness-sync/internal/state"
)

// Human reports fit narrow terminals and remain readable when piped. JSON
// uses the original report values, never these abbreviated display strings.
type output struct {
	strings.Builder
	width            int
	home             string
	margin           string
	tty, rich, color bool
}

func newOutput(w io.Writer) *output {
	o := &output{width: 80}
	o.home, _ = os.UserHomeDir()
	_, plain := w.(plainLog)
	for log, ok := w.(plainLog); ok; log, ok = w.(plainLog) {
		w = log.Writer
	}
	if f, ok := w.(*os.File); ok && f != nil && term.IsTerminal(int(f.Fd())) {
		o.tty = true
		o.rich = !plain && !agentEnvironment() && prompt.ReportTerminal(f)
		_, noColor := os.LookupEnv("NO_COLOR")
		o.color = o.rich && !noColor
		if cols, _, err := term.GetSize(int(f.Fd())); err == nil && cols > 0 {
			o.width = min(cols, 100)
		}
	} else if cols, err := strconv.Atoi(os.Getenv("COLUMNS")); err == nil && cols > 0 {
		o.width = min(cols, 100)
	}
	if o.rich {
		o.setMargins()
	} else {
		o.width = max(24, o.width)
	}
	return o
}

// Budget both edges before wrapping. On very narrow terminals keep every cell.
func (o *output) setMargins() {
	switch {
	case o.width >= 80:
		o.margin = "   "
	case o.width >= 40:
		o.margin = "  "
	case o.width >= 24:
		o.margin = " "
	}
	o.width -= 2 * len(o.margin)
}

// Add the gutter once per nonempty line, before any styling or indentation.
// Looking at the builder also handles Reset between agent definitions.
func (o *output) startLine() {
	if o.margin != "" && (o.Len() == 0 || o.String()[o.Len()-1] == '\n') {
		o.Builder.WriteString(o.margin)
	}
}

func (o *output) WriteByte(b byte) error {
	if b != '\n' {
		o.startLine()
	}
	return o.Builder.WriteByte(b)
}

func (o *output) WriteString(s string) (int, error) {
	if o.margin == "" {
		return o.Builder.WriteString(s)
	}
	for line := range strings.Lines(s) {
		if line != "\n" {
			o.startLine()
		}
		o.Builder.WriteString(line)
	}
	return len(s), nil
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
	if o.rich {
		o.styled(normal, format, args...)
		return
	}
	raw := fmt.Sprintf(format, args...)
	if o.tty {
		raw = terminalText(raw)
	}
	text := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, raw)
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
	style := bold
	switch title {
	case "Errors", "Conflicts":
		style = failure
	case "Warnings":
		style = warning
	}
	o.block(style, title)
}

func (o *output) row(label, value string) {
	if o.rich {
		label, value = terminalText(label), terminalText(value)
		n := displaywidth.String(label)
		if n > 20 || o.width < 52 && displaywidth.String(value)+24 > o.width {
			o.styled(bold, "  %s", label)
			o.line("    %s", value)
			return
		}
		o.line("  %s%s  %s", label, strings.Repeat(" ", 20-n), value)
		return
	}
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
		if len(args) == 1 {
			flags.SetOutput(stdout)
		} else {
			flags.SetOutput(plainLog{stdout})
		}
		usage()
		return 0, true
	}
	if err != nil || flags.NArg() != 0 {
		if err == nil {
			err = fmt.Errorf("unexpected argument %q", flags.Arg(0))
		}
		flags.SetOutput(plainLog{stderr})
		o := newOutput(flags.Output())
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

func (o *output) usage(usage string) {
	if o.rich {
		o.title(1, bold, "Usage")
		usage = "  " + strings.TrimPrefix(usage, "Usage: ")
	}
	for line := range strings.SplitSeq(usage, "\n") {
		o.line("%s", line)
	}
}

func printOptions(flags *flag.FlagSet, usage string) {
	printCommandOptions(flags, usage, nil, 0, "")
}

type commandExample struct {
	command, description string
}

func printCommandOptions(flags *flag.FlagSet, usage string, examples []commandExample, plainWidth int, notes string) {
	w := flags.Output()
	for _, name := range []string{"json", "report"} {
		if f := flags.Lookup(name); f != nil && f.Value.String() == "true" {
			w = plainLog{w}
			break
		}
	}
	o := newOutput(w)
	o.usage(usage)
	commands := o.table(tableColumn{"Command", 26}, tableColumn{"Description", 24})
	commands.literalKey = true
	for _, example := range examples {
		if o.rich {
			commands.row(example.command, example.description)
		} else if example.description == "" {
			o.line("  %s", example.command)
		} else {
			o.line("  %-*s%s", plainWidth, example.command, example.description)
		}
	}
	if notes != "" {
		o.line("")
		for line := range strings.SplitSeq(notes, "\n") {
			o.line("%s", line)
		}
	}
	o.section("Options")
	options := o.table(tableColumn{"Flag", 26}, tableColumn{"Description", 24})
	options.literalKey = true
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
		if o.rich {
			options.row(label, usage)
		} else if len(label) > 20 || o.width < 60 {
			o.line("  %s", label)
			o.line("    %s", usage)
		} else {
			o.row(label, usage)
		}
	})
	_ = o.flush(flags.Output())
}
