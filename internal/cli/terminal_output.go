package cli

import (
	"fmt"
	"io"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/clipperhouse/displaywidth"
)

// plainLog prevents decoration of ancillary messages such as installer logs
// while allowing newOutput to retain the real terminal's width and safety.
type plainLog struct{ io.Writer }

type tone uint8

const (
	normal tone = iota
	bold
	info
	success
	warning
	failure
	codeTone
	headingTone
	muted
)

var accents = [...]string{normal: "", bold: "1", info: "1;36", success: "1;32", warning: "1;33", failure: "1;31", codeTone: "36", headingTone: "1;7", muted: "2"}

// terminalText treats externally supplied strings as one literal field. Never
// interpret styling, cursor controls, new lines or bidi overrides from data.
func terminalText(s string) string {
	var b strings.Builder
	start := 0
	for i, r := range s {
		if r == utf8.RuneError {
			if _, size := utf8.DecodeRuneInString(s[i:]); size == 1 {
				b.WriteString(s[start:i])
				fmt.Fprintf(&b, `\x%02x`, s[i])
				start = i + 1
			}
			continue
		}
		if !unicode.IsControl(r) && !unicode.Is(unicode.Bidi_Control, r) && r != '\u2028' && r != '\u2029' {
			continue
		}
		b.WriteString(s[start:i])
		fmt.Fprintf(&b, `\u%04x`, r)
		start = i + len(string(r))
	}
	if start == 0 {
		return s
	}
	b.WriteString(s[start:])
	return b.String()
}

func (o *output) paint(style tone, safeText string) string {
	if !o.color || style == normal || safeText == "" {
		return safeText
	}
	return "\x1b[" + accents[style] + "m" + safeText + "\x1b[0m"
}

// wrap emits byte ranges into a sanitized, unstyled line. Prefer whitespace,
// then a path boundary, then a complete grapheme. Always consume a cluster,
// even on a terminal narrower than a single wide glyph.
func wrap(text string, width, indent int, emit func(start, end int)) {
	continuation := max(1, width-indent)
	for start := 0; ; {
		end, cells, space, path := start, 0, -1, -1
		g := displaywidth.StringGraphemes(text[start:])
		for g.Next() {
			value := g.Value()
			if value == " " && cells > 0 {
				space = end
			}
			cells += g.Width()
			if cells > width && end > start {
				break
			}
			end += len(value)
			if value == "/" || value == `\` {
				path = end
			}
		}
		if end == len(text) {
			emit(start, end)
			return
		}
		if space > start && strings.TrimSpace(text[start:space]) != "" {
			end = space
		} else if path > start+1 {
			end = path
		}
		emit(start, end)
		start = end
		for start < len(text) && text[start] == ' ' {
			start++
		}
		if start == len(text) {
			return
		}
		width = continuation
	}
}

func (o *output) paragraph(style tone, text string, indent int) {
	text = strings.TrimRight(terminalText(text), " ")
	indent = min(indent, o.width/3)
	wrap(text, o.width, indent, func(start, end int) {
		if start != 0 {
			o.WriteString(strings.Repeat(" ", indent))
		}
		o.WriteString(o.paint(style, strings.TrimRight(text[start:end], " ")))
		o.WriteByte('\n')
	})
}

func (o *output) prose(text string, indent int) { o.paragraph(normal, text, indent) }

func (o *output) styled(style tone, format string, args ...any) {
	if !o.rich {
		o.line(format, args...)
		return
	}
	o.paragraph(style, fmt.Sprintf(format, args...), 4)
}

// Reverse the terminal's own colors so H1 stands apart from bold cyan H2
// in both light and dark themes. Decoration must never force a line wrap.
func (o *output) primaryTitle(text string, available int) string {
	if !o.color || text == "" {
		return text
	}
	if displaywidth.String(text)+2 <= available {
		text = " " + text + " "
	}
	return o.paint(headingTone, text)
}

// Render heading depth without printing Markdown syntax. Rules and nesting
// remain visible even when the terminal cannot distinguish bold from normal.
func (o *output) title(level int, style tone, text string) {
	o.titleLine(level, style, text)
	if level == 1 && o.rich && o.color {
		o.WriteByte('\n')
	}
}

func (o *output) titleLine(level int, style tone, text string) {
	if !o.rich {
		o.line("%s", text)
		return
	}
	if level == 1 && o.String() != "\n" && !strings.HasSuffix(o.String(), "\n\n") {
		o.WriteByte('\n')
	}
	text = terminalText(text)
	if level <= 2 && style == bold {
		style = info
	}
	indent := min(max(0, level-3)*2, o.width/3)
	pad := strings.Repeat(" ", indent)
	width := o.width - indent
	longest := 0
	wrap(text, width, 0, func(start, end int) {
		line := strings.TrimRight(text[start:end], " ")
		o.WriteString(pad)
		if level == 1 {
			o.WriteString(o.primaryTitle(line, width))
		} else {
			o.WriteString(o.paint(style, line))
		}
		o.WriteByte('\n')
		if level <= 2 {
			longest = max(longest, displaywidth.String(line))
		}
	})
	if (level == 2 || (level == 1 && !o.color)) && longest > 0 {
		// ASCII rules occupy one cell even in wide-ambiguous locales.
		rule := "-"
		if level == 1 {
			rule = "="
		}
		o.WriteString(o.paint(style, strings.Repeat(rule, longest)))
		o.WriteByte('\n')
	}
}

func (o *output) heading(title, detail string, style tone) {
	if !o.rich {
		o.line("%s   %s", title, detail)
		return
	}
	o.titleLine(1, bold, strings.ToUpper(title))
	if detail != "" {
		if style == info {
			style = codeTone
		}
		o.styled(style, "%s", detail)
	}
}

func (o *output) block(style tone, title string) {
	if o.Len() > 0 {
		o.WriteByte('\n')
	}
	o.title(2, style, title)
}

func (o *output) command(text string) {
	o.WriteString("    ")
	o.copyable(codeTone, text)
}

// Keep opaque values on one logical line even when the terminal is narrow.
func (o *output) copyable(style tone, text string) {
	if o.tty {
		text = terminalText(text)
	}
	o.WriteString(o.paint(style, text))
	o.WriteByte('\n')
}

// literal retains authored line boundaries. It never interprets Markdown.
func (o *output) literal(text string) {
	if !o.tty {
		o.WriteString(text)
		return
	}
	for {
		line, rest, more := strings.Cut(text, "\n")
		// Copied front matter and patch markers must stay in column one.
		o.Builder.WriteString(terminalText(line))
		if !more {
			return
		}
		o.WriteByte('\n')
		text = rest
	}
}

func message(w io.Writer, style tone, args ...any) (int, error) {
	o := newOutput(w)
	if !o.tty {
		return fmt.Fprintln(w, args...)
	}
	s := strings.TrimSuffix(fmt.Sprintln(args...), "\n")
	if !o.rich {
		return fmt.Fprintln(w, terminalText(s))
	}
	switch style {
	case bold:
		o.title(1, bold, s)
		return io.WriteString(w, o.String())
	case failure:
		s = "ERROR: " + s
	case warning:
		s = "WARNING: " + s
	}
	o.styled(style, "%s", s)
	return io.WriteString(w, o.String())
}
