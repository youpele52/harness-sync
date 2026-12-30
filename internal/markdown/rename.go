package markdown

import (
	"fmt"
	"maps"
	"reflect"
	"strings"

	"go.yaml.in/yaml/v3"
)

// WithName changes only the frontmatter `name`, or adds it as the first field.
// Every other byte stays as it was. Unusual YAML is refused, not guessed at.
func WithName(data []byte, name string) ([]byte, error) {
	before, err := Parse(data)
	if err != nil {
		return nil, err
	}
	text := string(data)
	lines := strings.SplitAfter(text, "\n")
	ending := strings.TrimPrefix(lines[0], "---")
	front := lines[1 : 1+strings.Count(before.Frontmatter, "\n")]
	// YAML also breaks lines at these, which would shift the positions below.
	if strings.ContainsAny(strings.ReplaceAll(strings.Join(front, ""), "\r\n", "\n"), "\r\u0085\u2028\u2029") {
		return nil, fmt.Errorf("frontmatter has unusual line breaks")
	}
	var candidates []string
	if _, exists := before.Metadata["name"]; exists {
		line, start, end, quote, err := namePosition(before.Frontmatter, front)
		if err != nil {
			return nil, err
		}
		offset := len(strings.Join(lines[:1+line], ""))
		for _, q := range []string{quote, `"`} {
			candidates = append(candidates, text[:offset+start]+q+name+q+text[offset+end:])
		}
	} else {
		for _, q := range []string{"", `"`} {
			candidates = append(candidates, lines[0]+"name: "+q+name+q+ending+text[len(lines[0]):])
		}
	}
	want := maps.Clone(before.Metadata)
	want["name"] = name
	for _, candidate := range candidates {
		after, err := Parse([]byte(candidate))
		if err == nil && after.Body == before.Body && reflect.DeepEqual(after.Metadata, want) {
			return []byte(candidate), nil
		}
	}
	return nil, fmt.Errorf("frontmatter name cannot be changed safely")
}

// namePosition finds the bytes of a simple single-line `name` value.
func namePosition(frontmatter string, lines []string) (line, start, end int, quote string, err error) {
	fail := fmt.Errorf("frontmatter name is written in an unsupported way")
	var document yaml.Node
	if yaml.Unmarshal([]byte(frontmatter), &document) != nil || len(document.Content) != 1 {
		return 0, 0, 0, "", fail
	}
	fields := document.Content[0]
	if fields.Kind != yaml.MappingNode || fields.Style&yaml.FlowStyle != 0 {
		return 0, 0, 0, "", fail
	}
	for i := 0; i+1 < len(fields.Content); i += 2 {
		value := fields.Content[i+1]
		if fields.Content[i].Value != "name" {
			continue
		}
		switch value.Style {
		case 0:
		case yaml.SingleQuotedStyle:
			quote = "'"
		case yaml.DoubleQuotedStyle:
			quote = `"`
		default:
			return 0, 0, 0, "", fail
		}
		if value.Kind != yaml.ScalarNode || value.Anchor != "" || value.Line < 1 || value.Line > len(lines) {
			return 0, 0, 0, "", fail
		}
		row := lines[value.Line-1]
		column := 1
		for start = range row { // columns count characters, not bytes
			if column == value.Column {
				break
			}
			column++
		}
		token := quote + value.Value + quote
		rest, ok := strings.CutPrefix(row[start:], token)
		comment := strings.TrimLeft(rest, " \t")
		if value.Value == "" || !ok || column != value.Column || strings.TrimRight(comment, "\r\n") != "" && (comment == rest || comment[0] != '#') {
			return 0, 0, 0, "", fail
		}
		return value.Line - 1, start, start + len(token), quote, nil
	}
	return 0, 0, 0, "", fail
}
