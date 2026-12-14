// Package markdown parses conservative YAML frontmatter without native claims.
package markdown

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

type Document struct {
	Body        string
	Frontmatter string
	Metadata    map[string]any
}

// Parse rejects ambiguous cross-version YAML and unsupported types rather than
// guessing target semantics. It does not establish native recognition.
func Parse(data []byte) (Document, error) {
	if !utf8.Valid(data) {
		return Document{}, fmt.Errorf("expected UTF-8 Markdown")
	}
	lines := strings.SplitAfter(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	if strings.TrimSuffix(lines[0], "\n") != "---" {
		return Document{}, fmt.Errorf("expected opening frontmatter delimiter")
	}
	for end := 1; end < len(lines); end++ {
		if strings.TrimSuffix(lines[end], "\n") != "---" {
			continue
		}
		front := strings.Join(lines[1:end], "")
		metadata, err := parseYAMLMapping(front)
		if err != nil {
			return Document{}, err
		}
		return Document{Body: strings.Join(lines[end+1:], ""), Frontmatter: front, Metadata: metadata}, nil
	}
	return Document{}, fmt.Errorf("unterminated frontmatter")
}
