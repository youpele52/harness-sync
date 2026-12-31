// Package mdsource inventories Markdown sources and inline Kiro JSON profiles.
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
	Warnings          []string        `json:"warnings"`
}

// SkipManaged is used only when listing independent items for a one-time import.
// A nil filter keeps normal source promotion strict.
type SkipManaged func(root, relative string, entry fs.DirEntry, data []byte) bool

type Options struct {
	Harness             string
	Skip                SkipManaged
	IncludeAgents       bool
	RequireAgentName    bool
	GrokAgentNames      bool
	CopilotAgentSuffix  bool
	DevinProfileDirs    bool
	RejectNonlocalAgent bool
	AgentFolders        bool // also <name>/agent.md
}

// Inspect reads direct user-scope directory skills and agent profiles. Its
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
	offline := model.OfflineAdapter(options.Harness)
	directories := []string{"skills"}
	if options.IncludeAgents {
		directories = append(directories, model.AgentDir(options.Harness))
	}
	for _, dir := range directories {
		entries, err := readEntries(root, dir)
		if err != nil {
			return Inventory{}, err
		}
		if offline && dir != "skills" {
			result.inspectProfiles(root, rootPath, dir, entries, options)
			continue
		}
		seen := map[string]bool{}
		var ambiguousSkills map[string]bool
		if offline {
			ambiguousSkills = make(map[string]bool)
		}
		for _, entry := range entries {
			if entry.Name() == ".DS_Store" {
				continue
			}
			if offline && !ValidName(entry.Name()) {
				ambiguousSkills[profileClaim(entry.Name())] = true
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
				if offline {
					result.Issues = append(result.Issues, Issue{Path: file, Reason: "cannot safely read skill definition"})
					continue
				}
				return Inventory{}, fmt.Errorf("%s: %w", file, err)
			}
			if options.Skip != nil && options.Skip(rootPath, file, entry, data) {
				continue
			}
			if markdown.GeneratedMarker(data) {
				if offline {
					result.Issues = append(result.Issues, Issue{Path: file, Reason: "generated harness-sync skill cannot be used as an authored source"})
					continue
				}
				return Inventory{}, fmt.Errorf("%s: generated harness-sync definition cannot be used as an authored source", file)
			}
			if !strings.HasPrefix(string(data), "---\n") && !strings.HasPrefix(string(data), "---\r\n") {
				result.Issues = append(result.Issues, Issue{Path: file, Reason: "frontmatter absent; portable description and identity cannot be established"})
				continue
			}
			parse := markdown.ParsePortable
			if dir == "agents" && options.GrokAgentNames {
				parse = ParseGrokAgent
			}
			parsed, err := parse(data)
			if err != nil {
				if offline {
					result.Issues = append(result.Issues, Issue{Path: file, Reason: "unsupported or malformed skill frontmatter"})
					continue
				}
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
			if offline {
				if declared, ok := parsed.Metadata["name"].(string); ok && declared != fallback {
					ambiguousSkills[profileClaim(declared)] = true
				}
				if reason == "" {
					reason = offlineSkillIssue(options.Harness, parsed.Metadata)
				}
			}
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
		if len(ambiguousSkills) != 0 {
			result.excludeSkillAliases(ambiguousSkills)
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
