package opencode

import "harness-sync/internal/portability"

type Exclusion = portability.Exclusion
type Portability = portability.Portability

func classify(docs []document, hasBinary func(string) bool) Portability {
	inputs := make([]portability.Document, 0, len(docs))
	for _, doc := range docs {
		inputs = append(inputs, portability.Document{Name: doc.name, Body: doc.body, Frontmatter: doc.frontmatter, Metadata: doc.metadata})
	}
	return portability.Classify(inputs, hasBinary)
}
