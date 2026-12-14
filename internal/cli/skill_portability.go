package cli

import (
	"os/exec"

	"harness-sync/internal/mdsource"
	"harness-sync/internal/portability"
)

const markdownPortabilityWarning = "OpenCode-derived skill portability heuristics do not verify native source semantics or source promotion"

func classifyMarkdownSkills(inventory mdsource.Inventory) portability.Portability {
	documents := make([]portability.Document, 0, len(inventory.SkillDocuments))
	for _, skill := range inventory.SkillDocuments {
		documents = append(documents, portability.Document{Name: skill.Name, Body: skill.Body, Frontmatter: skill.Frontmatter, Metadata: skill.Metadata})
	}
	return portability.Classify(documents, func(binary string) bool { _, err := exec.LookPath(binary); return err == nil })
}
