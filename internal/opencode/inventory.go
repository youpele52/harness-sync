// Package opencode inventories canonical OpenCode files without modifying them.
package opencode

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"regexp"
	"sort"
	"strings"

	"harness-sync/internal/mdsource"
	"harness-sync/internal/model"
	"harness-sync/internal/securefs"
)

type SourceIssue = model.Issue

type Inventory struct {
	Skills     []string      `json:"skills"`
	Agents     []string      `json:"agents"`
	SkillCount int           `json:"skill_count"`
	AgentCount int           `json:"agent_count"`
	Skipped    []SourceIssue `json:"skipped,omitempty"`
	// InspectFiltered sets these for finding mentions of renamed skills.
	SkillTexts, AgentTexts map[string]string `json:"-"`
	// ConfigLimits names top-level fields that limit every agent.
	ConfigLimits []string `json:"-"`
}

var validName = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// Inspect reads the canonical plural directories. hasBinary must only look up
// prerequisites, never execute them.
func Inspect(rootPath string, hasBinary func(string) bool) (Inventory, Portability, error) {
	return inspect(rootPath, hasBinary, nil, nil)
}

func inspect(rootPath string, hasBinary func(string) bool, skip mdsource.SkipManaged, visit func(skills, agents []document, skipped []string) error) (Inventory, Portability, error) {
	info, err := os.Lstat(rootPath)
	if err != nil {
		return Inventory{}, Portability{}, err
	}
	if !info.IsDir() {
		return Inventory{}, Portability{}, fmt.Errorf("source root must be a real directory: %s", rootPath)
	}
	root, err := os.OpenRoot(rootPath)
	if err != nil {
		return Inventory{}, Portability{}, err
	}
	defer root.Close()
	opened, err := root.Stat(".")
	if err != nil {
		return Inventory{}, Portability{}, err
	}
	if !os.SameFile(info, opened) {
		return Inventory{}, Portability{}, fmt.Errorf("source root changed while opening")
	}
	skills, err := enumerate(root, "skills", skip)
	if err != nil {
		return Inventory{}, Portability{}, err
	}
	agents, err := enumerate(root, "agents", skip)
	if err != nil {
		return Inventory{}, Portability{}, err
	}
	inline, base, err := readConfigAgents(root, names(agents))
	if err != nil {
		return Inventory{}, Portability{}, err
	}
	var skipped []SourceIssue
	var skippedNames []string
	for _, agent := range inline {
		if agent.skipReason != "" {
			skipped = append(skipped, SourceIssue{Path: strings.Replace(agent.source, "%23", "#", 1), Reason: agent.skipReason})
			skippedNames = append(skippedNames, agent.name)
			continue
		}
		agents = append(agents, agent)
	}
	sort.Slice(agents, func(i, j int) bool { return agents[i].name < agents[j].name })
	for i := range agents {
		agents[i].base = base
	}
	inv := Inventory{Skills: names(skills), Agents: names(agents), SkillCount: len(skills), AgentCount: len(agents), Skipped: skipped}
	if visit != nil {
		if err := visit(skills, agents, skippedNames); err != nil {
			return Inventory{}, Portability{}, err
		}
	}
	return inv, classify(skills, hasBinary), nil
}

func texts(docs []document) map[string]string {
	result := map[string]string{}
	for _, doc := range docs {
		description, _ := doc.metadata["description"].(string)
		result[doc.name] = description + "\n" + doc.body
	}
	return result
}

func names(docs []document) []string {
	result := make([]string, 0, len(docs))
	for _, doc := range docs {
		result = append(result, doc.name)
	}
	sort.Strings(result)
	return result
}

func enumerate(root *os.Root, dir string, skip mdsource.SkipManaged) ([]document, error) {
	info, err := root.Lstat(dir)
	if os.IsNotExist(err) {
		if _, again := root.Lstat(dir); !os.IsNotExist(again) {
			return nil, fmt.Errorf("%s changed while inspecting", dir)
		}
		return []document{}, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s must be a real directory", dir)
	}
	entries, err := fs.ReadDir(root.FS(), dir)
	if err != nil {
		return nil, err
	}
	var docs []document
	for _, entry := range entries {
		if entry.Name() == ".DS_Store" {
			continue
		}
		name := entry.Name()
		file := path.Join(dir, name)
		if skip != nil && skip(root.Name(), file, entry, nil) {
			continue
		}
		if dir == "skills" {
			if !entry.IsDir() {
				return nil, fmt.Errorf("expected a real skill directory: %s", file)
			}
			file = path.Join(file, "SKILL.md")
		} else {
			if path.Ext(name) != ".md" {
				return nil, fmt.Errorf("expected a Markdown agent: %s", file)
			}
			name = strings.TrimSuffix(name, ".md")
		}
		data, err := readFile(root, file)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		if skip != nil && skip(root.Name(), file, entry, data) {
			continue
		}
		doc, err := parseDefinition(data, file, name, dir == "agents")
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		docs = append(docs, doc)
	}
	return docs, nil
}

func parseDefinition(data []byte, file, name string, agent bool) (document, error) {
	if agent && managedMarker(data) {
		return document{}, fmt.Errorf("generated harness-sync agent cannot be used as an authored source")
	}
	doc, err := parseDocument(data, name)
	if err != nil {
		return document{}, err
	}
	doc.source = file
	if !validName.MatchString(name) {
		return document{}, fmt.Errorf("invalid lowercase hyphenated name %q", name)
	}
	if declared := doc.metadata["name"]; declared != nil {
		text, ok := declared.(string)
		if !ok || text != name {
			return document{}, fmt.Errorf("declared name does not match %q", name)
		}
	}
	if description, ok := doc.metadata["description"].(string); !ok || strings.TrimSpace(description) == "" {
		return document{}, fmt.Errorf("missing non-empty description")
	}
	if mode := doc.metadata["mode"]; agent && mode != nil {
		text, ok := mode.(string)
		if !ok || (text != "primary" && text != "subagent" && text != "all") {
			return document{}, fmt.Errorf("invalid OpenCode mode")
		}
	}
	return doc, nil
}

func readFile(root *os.Root, file string) ([]byte, error) {
	parent, err := securefs.OpenParentNoFollow(root, file)
	if err != nil {
		return nil, err
	}
	defer parent.Close()
	return parent.ReadRegular(4194304)
}
