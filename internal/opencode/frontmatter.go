package opencode

import "harness-sync/internal/markdown"

type document struct {
	name, body, frontmatter string
	source                  string
	skipReason              string
	metadata                map[string]any
}

func parseDocument(data []byte, name string) (document, error) {
	parsed, err := markdown.Parse(data)
	if err != nil {
		return document{}, err
	}
	return document{name: name, body: parsed.Body, frontmatter: parsed.Frontmatter, metadata: parsed.Metadata}, nil
}
