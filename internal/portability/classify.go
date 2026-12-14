// Package portability contains conservative skill portability heuristics.
package portability

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

type Document struct {
	Name        string
	Body        string
	Frontmatter string
	Metadata    map[string]any
}

type Exclusion struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

type Portability struct {
	Shared   []string    `json:"shared"`
	Excluded []Exclusion `json:"excluded"`
	Warnings []string    `json:"warnings"`
}

var browserPrimitive = regexp.MustCompile(`\bbrowser_[A-Za-z0-9_]+\b`)
var cliHint = regexp.MustCompile(`\b(agent-browser|uv\s+run|python3?)\b`)

// Classify evaluates documented prerequisites without executing binaries.
func Classify(docs []Document, hasBinary func(string) bool) Portability {
	result := Portability{[]string{}, []Exclusion{}, []string{}}
	for _, doc := range docs {
		text := doc.Frontmatter + "\n" + doc.Body
		if browserPrimitive.MatchString(text) {
			result.Excluded = append(result.Excluded, Exclusion{doc.Name, "requires OpenCode-only browser_* primitives"})
			continue
		}
		var missing []string
		for _, bin := range requiredBins(doc, text) {
			if !hasBinary(bin) {
				missing = append(missing, bin)
			}
		}
		if len(missing) != 0 {
			result.Excluded = append(result.Excluded, Exclusion{doc.Name, "documented prerequisite binaries unavailable: " + strings.Join(missing, ", ")})
			continue
		}
		if strings.Contains(strings.ToLower(fmt.Sprint(doc.Metadata["compatibility"])), "opencode") {
			if !cliHint.MatchString(text) {
				result.Excluded = append(result.Excluded, Exclusion{doc.Name, "declares compatibility: opencode and has no portable CLI path"})
				continue
			}
			result.Warnings = append(result.Warnings, doc.Name+" declares compatibility: opencode but uses a portable CLI workflow; shared because documented prerequisites are available")
		}
		result.Shared = append(result.Shared, doc.Name)
	}
	return result
}

func requiredBins(doc Document, text string) []string {
	var bins []string
	metadata, _ := doc.Metadata["metadata"].(map[string]any)
	legacy, _ := metadata["clawdbot"].(map[string]any)
	for _, candidate := range []map[string]any{metadata, legacy} {
		requires, _ := candidate["requires"].(map[string]any)
		values, _ := requires["bins"].([]any)
		for _, value := range values {
			if bin, ok := value.(string); ok && bin != "" {
				bins = append(bins, bin)
			}
		}
	}
	for _, hint := range []struct{ marker, bin string }{{"agent-browser", "agent-browser"}, {"uv run", "uv"}, {"python3", "python3"}, {"python ", "python"}} {
		if strings.Contains(text, hint.marker) {
			bins = append(bins, hint.bin)
		}
	}
	slices.Sort(bins)
	return slices.Compact(bins)
}
