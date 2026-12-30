// Package mdsource inventories a restricted subset of Markdown-based sources.
package mdsource

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"regexp"
	"sort"
	"strings"

	"harness-sync/internal/markdown"
	"harness-sync/internal/model"
)

var validName = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

func ValidName(name string) bool { return validName.MatchString(name) }

type Issue = model.Issue

type AgentDocument struct {
	Name     string
	Path     string
	Body     string
	Content  []byte
	Metadata map[string]any
}

type SkillDocument struct {
	Name        string
	Path        string
	Body        string
	Frontmatter string
	Content     []byte
	Metadata    map[string]any
}

type Inventory struct {
	PromotionEligible bool            `json:"promotion_eligible"`
	AgentDocuments    []AgentDocument `json:"-"`
	SkillDocuments    []SkillDocument `json:"-"`
	Skills            []string        `json:"skills"`
	Agents            []string        `json:"agents"`
	Issues            []Issue         `json:"issues"`
	Unsynced          []Issue         `json:"unsynced_agents,omitempty"`
	Warnings          []string        `json:"warnings"`
}

// SkipManaged is used only when listing independent items for a one-time import.
// A nil filter keeps normal source promotion strict.
type SkipManaged func(root, relative string, entry fs.DirEntry, data []byte) bool

type Options struct {
	Skip                SkipManaged
	IncludeAgents       bool
	RequireAgentName    bool
	CopilotAgentSuffix  bool
	DevinProfileDirs    bool
	RejectNonlocalAgent bool
	AgentFolders        bool   // also <name>/agent.md
	UnsyncedAgents      string // lists agents with this reason, without reading them
}

// Inspect reads direct user-scope directory skills and Markdown agents. Its
// frontmatter parser is intentionally restricted; unrepresentable artifacts are
// reported rather than silently imported. It does not authorize promotion.
func Inspect(rootPath string, options Options) (Inventory, error) {
	result := Inventory{Skills: []string{}, Agents: []string{}, Issues: []Issue{}, Warnings: []string{"source inventory alone does not inspect supporting assets or alternate discovery surfaces; source promotion is not authorized"}}
	info, err := os.Lstat(rootPath)
	if err != nil {
		return Inventory{}, err
	}
	if !info.IsDir() {
		return Inventory{}, fmt.Errorf("source root must be a real directory")
	}
	root, err := os.OpenRoot(rootPath)
	if err != nil {
		return Inventory{}, err
	}
	defer root.Close()
	opened, err := root.Stat(".")
	if err != nil || !os.SameFile(info, opened) {
		return Inventory{}, fmt.Errorf("source root changed while opening")
	}
	directories := []string{"skills"}
	if options.IncludeAgents {
		directories = append(directories, "agents")
	}
	for _, dir := range directories {
		entries, err := readEntries(root, dir)
		if err != nil {
			return Inventory{}, err
		}
		seen := map[string]bool{}
		for _, entry := range entries {
			if entry.Name() == ".DS_Store" {
				continue
			}
			if options.Skip != nil && options.Skip(rootPath, path.Join(dir, entry.Name()), entry, nil) {
				continue
			}
			file, fallback, issue := sourcePath(root, dir, entry, options)
			if issue != "" {
				item := Issue{Path: path.Join(dir, entry.Name()), Reason: issue}
				if dir == "agents" && entry.IsDir() && options.DevinProfileDirs {
					item.Names = devinDeclaredNames(root, item.Path)
				}
				if dir == "agents" && options.AgentFolders {
					item.Names = folderDeclaredNames(root, item.Path)
				}
				result.Issues = append(result.Issues, item)
				continue
			}
			data, err := ReadDefinition(root, file)
			if os.IsNotExist(err) && dir == "skills" {
				result.Issues = append(result.Issues, Issue{Path: file, Reason: "skill definition not found"})
				continue
			}
			if err != nil {
				return Inventory{}, fmt.Errorf("%s: %w", file, err)
			}
			if options.Skip != nil && options.Skip(rootPath, file, entry, data) {
				continue
			}
			if markdown.GeneratedMarker(data) {
				return Inventory{}, fmt.Errorf("%s: generated harness-sync definition cannot be used as an authored source", file)
			}
			if !strings.HasPrefix(string(data), "---\n") && !strings.HasPrefix(string(data), "---\r\n") {
				result.Issues = append(result.Issues, Issue{Path: file, Reason: "frontmatter absent; portable description and identity cannot be established"})
				continue
			}
			parsed, err := markdown.ParsePortable(data)
			if err != nil {
				return Inventory{}, fmt.Errorf("%s: unsupported or malformed frontmatter: %w", file, err)
			}
			if dir == "agents" && options.RejectNonlocalAgent {
				if kind, exists := parsed.Metadata["kind"]; exists {
					text, ok := kind.(string)
					if !ok || text != "local" {
						result.Issues = append(result.Issues, Issue{Path: file, Reason: "nonlocal or invalid agent kind cannot be imported as a local profile", Names: declaredNames(parsed.Metadata)})
						continue
					}
				}
			}
			name, reason := documentName(parsed.Metadata, fallback, dir == "agents", options.RequireAgentName)
			if reason != "" {
				item := Issue{Path: file, Reason: reason}
				if dir == "agents" {
					item.Names = declaredNames(parsed.Metadata)
				}
				result.Issues = append(result.Issues, item)
				continue
			}
			if seen[name] {
				return Inventory{}, fmt.Errorf("duplicate %s name %q", dir, name)
			}
			seen[name] = true
			if dir == "skills" {
				result.Skills = append(result.Skills, name)
				result.SkillDocuments = append(result.SkillDocuments, SkillDocument{Name: name, Path: file, Body: parsed.Body, Frontmatter: parsed.Frontmatter, Content: data, Metadata: parsed.Metadata})
			} else {
				result.Agents = append(result.Agents, name)
				result.AgentDocuments = append(result.AgentDocuments, AgentDocument{Name: name, Path: file, Body: parsed.Body, Content: data, Metadata: parsed.Metadata})
			}
		}
	}
	if options.UnsyncedAgents != "" {
		if result.Unsynced, err = unsyncedAgents(root, options.UnsyncedAgents); err != nil {
			return Inventory{}, err
		}
	}
	sort.Strings(result.Skills)
	sort.Strings(result.Agents)
	sort.Slice(result.AgentDocuments, func(i, j int) bool { return result.AgentDocuments[i].Name < result.AgentDocuments[j].Name })
	sort.Slice(result.SkillDocuments, func(i, j int) bool { return result.SkillDocuments[i].Name < result.SkillDocuments[j].Name })
	return result, nil
}

func readEntries(root *os.Root, dir string) ([]fs.DirEntry, error) {
	info, err := root.Lstat(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s must be a real directory", dir)
	}
	return fs.ReadDir(root.FS(), dir)
}

func sourcePath(root *os.Root, dir string, entry fs.DirEntry, options Options) (file, fallback, issue string) {
	if entry.Type()&os.ModeSymlink != 0 {
		return "", "", "symlinked source definitions are not imported"
	}
	if dir == "skills" {
		if !entry.IsDir() {
			return "", "", "expected a directory skill"
		}
		return path.Join(dir, entry.Name(), "SKILL.md"), entry.Name(), ""
	}
	if entry.IsDir() && options.DevinProfileDirs {
		return devinProfilePath(root, dir, entry.Name())
	}
	if options.AgentFolders {
		if file, issue := agentFolder(root, dir, entry); file != "" || issue != "" {
			return file, entry.Name(), issue
		}
	}
	if entry.IsDir() || path.Ext(entry.Name()) != ".md" {
		return "", "", "expected a Markdown agent"
	}
	name := strings.TrimSuffix(entry.Name(), ".md")
	if options.CopilotAgentSuffix {
		name = strings.TrimSuffix(name, ".agent")
	}
	return path.Join(dir, entry.Name()), name, ""
}

func declaredNames(metadata map[string]any) []string {
	if name, ok := metadata["name"].(string); ok {
		return []string{name}
	}
	return nil
}

func documentName(metadata map[string]any, fallback string, agent, requireAgentName bool) (string, string) {
	name := fallback
	if value, exists := metadata["name"]; exists {
		declared, ok := value.(string)
		if !ok {
			return "", "declared name is not a string"
		}
		name = declared
	} else if agent && requireAgentName {
		return "", "agent name is missing"
	}
	if !validName.MatchString(name) {
		return "", "name is not portable lowercase hyphenated text"
	}
	if !agent && name != fallback {
		return "", "skill name differs from its directory"
	}
	if description, ok := metadata["description"].(string); !ok || strings.TrimSpace(description) == "" {
		return "", "portable description is missing"
	}
	return name, ""
}
