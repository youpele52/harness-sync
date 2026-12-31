package mdsource

import (
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
	"unicode/utf8"

	"harness-sync/internal/agentname"
	"harness-sync/internal/markdown"
)

func offlineSkillIssue(harness string, metadata map[string]any) string {
	name, ok := metadata["name"].(string)
	if !ok {
		return "skill name is missing"
	}
	description, _ := metadata["description"].(string)
	if harness == "kiro" && (len(name) > 64 || utf8.RuneCountInString(description) > 1024) {
		return "Kiro skill name exceeds 64 characters or description exceeds 1024 characters"
	}
	return ""
}

func (result *Inventory) excludeSkillAliases(ambiguous map[string]bool) {
	kept := result.SkillDocuments[:0]
	for _, doc := range result.SkillDocuments {
		if ambiguous[doc.Name] {
			result.Issues = append(result.Issues, Issue{Path: doc.Path, Reason: "ambiguous skill name; another definition may shadow it"})
			continue
		}
		result.Skills[len(kept)] = doc.Name
		kept = append(kept, doc)
	}
	clear(result.SkillDocuments[len(kept):])
	result.SkillDocuments = kept
	result.Skills = result.Skills[:len(kept)]
}

// Claims are for collision detection only. Never repair a name for export.
func profileClaim(name string) string {
	return strings.ReplaceAll(strings.ToLower(name), "_", "-")
}

func (result *Inventory) inspectProfiles(root *os.Root, rootPath, dir string, entries []fs.DirEntry, options Options) {
	// Count both paths and declared identities, including malformed twins and
	// managed siblings. A valid profile must be the sole claimant of its name.
	claims := map[string]int{}
	for _, entry := range entries {
		base := entry.Name()
		if base == ".DS_Store" {
			continue
		}
		file := path.Join(dir, base)
		stem := profileClaim(strings.TrimSuffix(base, path.Ext(base)))
		claims[stem]++
		issue := Issue{Path: file, Names: []string{stem}}
		if options.Harness == "droid" && agentname.Table(nil).Reason("droid", agentname.Agent, stem) == agentname.ReservedName {
			// No pinned vendor hashes are available. A matching name is a
			// reservation, not evidence that Factory or hs owns this file.
			issue.Reason = "reserved Factory Mission helper; provenance unverified"
			result.Issues = append(result.Issues, issue)
			continue
		}
		if options.Skip != nil && options.Skip(rootPath, file, entry, nil) {
			continue
		}
		if !entry.Type().IsRegular() || !profileExtension(options.Harness, base) {
			issue.Reason = "expected a direct regular agent profile; linked, nested or unsupported definition"
			result.Issues = append(result.Issues, issue)
			continue
		}
		data, err := ReadDefinition(root, file)
		if err != nil {
			issue.Reason = "cannot safely read agent profile"
			result.Issues = append(result.Issues, issue)
			continue
		}
		if options.Skip != nil && options.Skip(rootPath, file, entry, data) {
			continue
		}
		doc, reason := parseProfile(options.Harness, base, data)
		if reason != "" {
			for key, value := range doc.Metadata {
				if !strings.EqualFold(key, "name") {
					continue
				}
				name, _ := value.(string)
				if declared := profileClaim(name); declared != "" && declared != stem {
					issue.Names = append(issue.Names, declared)
					claims[declared]++
				}
			}
			slices.Sort(issue.Names[1:])
		} else {
			content := data
			if path.Ext(base) == ".json" {
				content = []byte(doc.Body)
			}
			if markdown.GeneratedMarker(content) {
				reason = "generated harness-sync agent cannot be used as an authored source"
			}
		}
		if reason != "" {
			issue.Reason = reason
			result.Issues = append(result.Issues, issue)
			continue
		}
		doc.Path, doc.Content = file, data
		result.AgentDocuments = append(result.AgentDocuments, doc)
	}
	kept := result.AgentDocuments[:0]
	for _, doc := range result.AgentDocuments {
		if claims[doc.Name] > 1 {
			result.Issues = append(result.Issues, Issue{Path: doc.Path, Names: []string{doc.Name}, Reason: "duplicate agent identity; keep one matching definition"})
			continue
		}
		if options.Harness == "droid" && utf8.RuneCountInString(doc.Metadata["description"].(string)) > 500 {
			result.Warnings = append(result.Warnings, doc.Path+": Droid description exceeds 500 characters")
		}
		result.Agents = append(result.Agents, doc.Name)
		kept = append(kept, doc)
	}
	clear(result.AgentDocuments[len(kept):])
	result.AgentDocuments = kept
}
