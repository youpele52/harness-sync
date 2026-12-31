package opencode

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
)

var agentReference = regexp.MustCompile(`@agent::([A-Za-z0-9_-]+)`)
var codeFence = regexp.MustCompile(`^\s*(` + "`{3,}" + `|~{3,})`)

// prose transforms Markdown prose while leaving fenced and inline code intact.
func prose(text string, transform func(string) (string, error)) (string, error) {
	var result strings.Builder
	var fence byte
	fenceLen := 0
	for line := range strings.SplitAfterSeq(text, "\n") {
		match := codeFence.FindStringSubmatch(line)
		if fence != 0 {
			result.WriteString(line)
			if len(match) > 1 && match[1][0] == fence && len(match[1]) >= fenceLen {
				fence = 0
			}
			continue
		}
		if len(match) > 1 {
			fence, fenceLen = match[1][0], len(match[1])
			result.WriteString(line)
			continue
		}
		for len(line) > 0 {
			start := strings.IndexByte(line, '`')
			if start < 0 {
				start = len(line)
			}
			part, err := transform(line[:start])
			if err != nil {
				return "", err
			}
			result.WriteString(part)
			line = line[start:]
			if len(line) == 0 {
				break
			}
			end := 0
			for end < len(line) && line[end] == '`' {
				end++
			}
			delim := line[:end]
			closing := strings.Index(line[end:], delim)
			if closing < 0 {
				result.WriteString(line)
				break
			}
			closing += end + len(delim)
			result.WriteString(line[:closing])
			line = line[closing:]
		}
	}
	return result.String(), nil
}

func relationships(doc document, names []string) ([]string, error) {
	known := make(map[string]bool, len(names))
	for _, name := range names {
		known[name] = true
	}
	targets := map[string]bool{}
	for _, key := range []string{"delegates", "dependsOn"} {
		value := doc.metadata[key]
		var refs []string
		switch value := value.(type) {
		case nil:
		case string:
			for part := range strings.SplitSeq(value, ",") {
				if name := strings.TrimSpace(part); name != "" {
					refs = append(refs, name)
				}
			}
		case []any:
			for _, item := range value {
				name, ok := item.(string)
				if !ok {
					return nil, fmt.Errorf("%s metadata %s must contain strings", doc.name, key)
				}
				refs = append(refs, name)
			}
		default:
			return nil, fmt.Errorf("%s metadata %s must be a string or list of strings", doc.name, key)
		}
		for _, name := range refs {
			if stem, ok := strings.CutSuffix(name, ".md"); ok {
				name = stem
				if i := strings.LastIndexAny(name, "/\\"); i >= 0 {
					name = name[i+1:]
				}
			}
			if !validName.MatchString(name) || !known[name] || name == doc.name {
				return nil, fmt.Errorf("%s metadata %s references unknown agent %q", doc.name, key, name)
			}
			if key == "delegates" {
				targets[name] = true
			}
		}
	}
	_, err := prose(doc.body, func(segment string) (string, error) {
		for _, match := range agentReference.FindAllStringSubmatch(segment, -1) {
			name := match[1]
			if !known[name] || name == doc.name {
				return "", fmt.Errorf("%s contains unknown agent reference %q", doc.name, name)
			}
			targets[name] = true
		}
		for _, name := range names {
			if name != doc.name && hasMention(segment, name) {
				targets[name] = true
			}
		}
		return segment, nil
	})
	if err != nil {
		return nil, err
	}
	result := make([]string, 0, len(targets))
	for name := range targets {
		result = append(result, name)
	}
	sort.Strings(result)
	return result, nil
}

func wordByte(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' || b == '_' || b == '-'
}
func hasMention(text, name string) bool { return replaceMention(text, name, "") != text }

func assignedName(changed map[string]string, name string) string {
	if next := changed[name]; next != "" {
		return next
	}
	return name
}

// replaceMention only reports a match when there is no replacement.
func replaceMention(text, name, replacement string) string {
	needle := "@" + name
	var out strings.Builder
	for len(text) > 0 {
		i := strings.Index(text, needle)
		if i < 0 {
			out.WriteString(text)
			break
		}
		end := i + len(needle)
		if (i == 0 || (!wordByte(text[i-1]) && text[i-1] != '@')) && (end == len(text) || !wordByte(text[end])) {
			if replacement == "" {
				return "found"
			}
			out.WriteString(text[:i])
			out.WriteString("the `" + replacement + "` agent")
			text = text[end:]
		} else {
			out.WriteString(text[:end])
			text = text[end:]
		}
	}
	return out.String()
}

func rewriteReferences(body string, names []string, changed map[string]string) (string, error) {
	ordered := append([]string{}, names...)
	sort.Slice(ordered, func(i, j int) bool {
		if len(ordered[i]) != len(ordered[j]) {
			return len(ordered[i]) > len(ordered[j])
		}
		return ordered[i] < ordered[j]
	})
	return prose(body, func(segment string) (string, error) {
		segment = agentReference.ReplaceAllStringFunc(segment, func(match string) string {
			name := strings.TrimPrefix(match, "@agent::")
			if !slices.Contains(names, name) {
				return match
			}
			return "the `" + assignedName(changed, name) + "` agent"
		})
		for _, name := range ordered {
			segment = replaceMention(segment, name, assignedName(changed, name))
		}
		return segment, nil
	})
}
