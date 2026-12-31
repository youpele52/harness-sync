package cli

import (
	"strconv"
	"strings"

	"github.com/clipperhouse/displaywidth"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

// Only the embedded guide uses this Markdown subset. In particular, link
// destinations are display text, never filenames to open or URLs to follow.
func renderSkillGuide(o *output, digest string, files []guideFile) bool {
	o.title(1, bold, "harness-sync "+Version)
	o.title(2, info, "Skill bundle SHA256")
	o.WriteString(digest + "\n")
	for i, file := range files {
		if i > 0 {
			o.block(info, "Reference: "+file.name)
		}
		o.WriteByte('\n')
		if !renderGuideDocument(o, string(file.data)) {
			return false
		}
	}
	return true
}

func renderGuideDocument(o *output, doc string) bool {
	// Normalize Windows checkouts only for display, never for the bundle digest or pipes.
	doc = strings.ReplaceAll(doc, "\r\n", "\n")
	if rest, ok := strings.CutPrefix(doc, "---\n"); ok {
		metadata, body, closed := strings.Cut(rest, "\n---\n")
		if !closed {
			return false
		}
		o.title(2, bold, "Skill metadata")
		for field := range strings.SplitSeq(metadata, "\n") {
			key, value, ok := strings.Cut(field, ": ")
			if !ok || (key != "name" && key != "description") || value == "" {
				return false
			}
			o.prose("  "+field, 4)
		}
		doc = body
	}

	source := []byte(doc)
	tree := goldmark.DefaultParser().Parse(text.NewReader(source))
	return guideBlocks(o, source, tree, "", "")
}

// Heading text flattens emphasis and code, but must not drop destinations.
func plainHeading(parent ast.Node) bool {
	for child := parent.FirstChild(); child != nil; child = child.NextSibling() {
		switch child.(type) {
		case *ast.Text, *ast.String, *ast.CodeSpan:
		case *ast.Emphasis:
			if !plainHeading(child) {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func guideBlocks(o *output, source []byte, parent ast.Node, indent, prefix string) bool {
	for node := parent.FirstChild(); node != nil; node = node.NextSibling() {
		if node.PreviousSibling() != nil {
			o.WriteByte('\n')
		}
		if prefix != "" && node.Kind() != ast.KindParagraph && node.Kind() != ast.KindTextBlock {
			// A block-first list item still needs its own visible marker.
			o.WriteString(indent + o.paint(bold, strings.TrimSpace(prefix)))
			o.WriteByte('\n')
			indent += strings.Repeat(" ", displaywidth.String(prefix))
			prefix = ""
		}
		switch n := node.(type) {
		case *ast.Heading:
			if indent != "" || !plainHeading(n) {
				return false
			}
			// Markdown block spacing already separates the title from its body.
			o.titleLine(n.Level, bold, string(n.Text(source)))
		case *ast.Paragraph, *ast.TextBlock:
			o.WriteString(indent)
			p := guideParagraph{o: o, column: len(indent), indent: indent}
			if prefix != "" {
				o.WriteString(o.paint(bold, prefix))
				p.column += displaywidth.String(prefix)
				indent = strings.Repeat(" ", min(p.column, o.width-1))
				p.indent = indent
				prefix = ""
			}
			if !p.inline(source, node, normal) {
				return false
			}
			p.finishWord()
			o.WriteByte('\n')
		case *ast.List:
			number := n.Start
			for item := n.FirstChild(); item != nil; item = item.NextSibling() {
				label := "- "
				if n.IsOrdered() {
					label = strconv.Itoa(number) + ". "
					number++
				}
				if !guideBlocks(o, source, item, indent, label) {
					return false
				}
			}
		case *ast.FencedCodeBlock, *ast.CodeBlock:
			lines := node.Lines()
			for i := range lines.Len() {
				line := lines.At(i)
				o.WriteString(indent)
				o.command(strings.TrimSuffix(string(line.Value(source)), "\n"))
			}
		case *ast.Blockquote:
			if !guideBlocks(o, source, n, indent, "│ ") {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func (p *guideParagraph) inline(source []byte, parent ast.Node, style tone) bool {
	for node := parent.FirstChild(); node != nil; node = node.NextSibling() {
		switch n := node.(type) {
		case *ast.Text:
			p.text(style, string(n.Segment.Value(source)))
			if n.HardLineBreak() {
				p.finishWord()
				p.o.WriteByte('\n')
				p.o.WriteString(p.indent)
				p.column = len(p.indent)
			} else if n.SoftLineBreak() {
				p.finishWord()
			}
		case *ast.String:
			p.text(style, string(n.Value))
		case *ast.CodeSpan:
			code := strings.ReplaceAll(string(n.Text(source)), "\n", " ")
			if !p.o.color {
				code = "`" + code + "`"
			}
			p.text(codeTone, code)
		case *ast.Emphasis:
			if !p.o.color {
				p.text(normal, "*")
			}
			if !p.inline(source, n, bold) {
				return false
			}
			if !p.o.color {
				p.text(normal, "*")
			}
		case *ast.Link:
			if !p.inline(source, n, info) {
				return false
			}
			p.text(normal, " ("+string(n.Destination)+")")
		case *ast.AutoLink:
			p.text(info, string(n.Label(source)))
		default:
			return false
		}
	}
	return true
}

// A word can span styles (for instance `hs`, followed by punctuation).
// Break only between words, treating inline code as one copyable unit.
type guideParagraph struct {
	o      *output
	indent string
	column int
	word   []guideRun
}

type guideRun struct {
	style tone
	text  string
}

func (p *guideParagraph) text(style tone, text string) {
	text = terminalText(text)
	if style == codeTone {
		p.word = append(p.word, guideRun{style, text})
		return
	}
	for text != "" {
		part, rest, space := strings.Cut(text, " ")
		if part != "" {
			p.word = append(p.word, guideRun{style, part})
		}
		if space {
			p.finishWord()
		}
		text = rest
	}
}

func (p *guideParagraph) finishWord() {
	if len(p.word) == 0 {
		return
	}
	// A variation selector or combining mark can continue the preceding
	// run's grapheme. Measure the visible word, not each style separately.
	text := p.word[0].text
	hasCode := p.word[0].style == codeTone
	if len(p.word) > 1 {
		var b strings.Builder
		for _, run := range p.word {
			b.WriteString(run.text)
			hasCode = hasCode || run.style == codeTone
		}
		text = b.String()
		if p.o.color {
			p.alignStyles(text)
		}
	}
	width := displaywidth.String(text)
	if p.column > len(p.indent) {
		if p.column+1+width > p.o.width {
			p.o.WriteByte('\n')
			p.o.WriteString(p.indent)
			p.column = len(p.indent)
		} else {
			p.o.WriteByte(' ')
			p.column++
		}
	}
	if !hasCode && p.column+width > p.o.width {
		p.wrapWord(text)
	} else {
		for _, run := range p.word {
			p.o.WriteString(p.o.paint(run.style, run.text))
		}
		p.column += width
	}
	p.word = p.word[:0]
}

// A terminal may reset grapheme joining at an ANSI escape. Keep each cluster
// in the style of its first byte, even when Markdown ends emphasis mid-cluster.
func (p *guideParagraph) alignStyles(text string) {
	clusters := displaywidth.StringGraphemes(text)
	start, end, boundary := 0, 0, 0
	aligned := p.word[:0]
	for _, run := range p.word {
		boundary += len(run.text)
		for end < boundary && clusters.Next() {
			end += len(clusters.Value())
		}
		if end > start {
			aligned = append(aligned, guideRun{run.style, text[start:end]})
			start = end
		}
	}
	p.word = aligned
}

// Wrap the visible word as a unit so a style boundary cannot split a grapheme.
func (p *guideParagraph) wrapWord(text string) {
	runs := p.word
	offset := 0
	wrap(text, p.o.width-p.column, 0, func(start, end int) {
		if start != 0 {
			p.o.WriteByte('\n')
			p.o.WriteString(p.indent)
		}
		p.column = len(p.indent) + displaywidth.String(text[start:end])
		for start < end {
			boundary := offset + len(runs[0].text)
			next := min(end, boundary)
			p.o.WriteString(p.o.paint(runs[0].style, text[start:next]))
			start = next
			if next == boundary {
				offset = boundary
				runs = runs[1:]
			}
		}
	})
}
