package inspection

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"harness-sync/internal/agentname"
	"harness-sync/internal/jsoncheck"
	"harness-sync/internal/markdown"
	"harness-sync/internal/mdsource"
	"harness-sync/internal/model"
	"harness-sync/internal/pi"
	"harness-sync/internal/plan"
	"harness-sync/internal/skillcopy"
)

// Route is private planning evidence, not an activation or ownership claim.
type Route struct {
	skills               []string
	skipped              []plan.TargetSkipped
	preserved            []string
	agents, skillOrigins agentname.Hints
	keptSkills           int
	warnings             []string
	settings             string
	unverified           bool
	digest               [32]byte
	copies               map[string]string
}

func (q Request) Offline(target string) bool {
	return model.OfflineAdapter(q.Source) || model.OfflineAdapter(target)
}

func (q Request) Eligible(target string) []string {
	if target == "claude" {
		target = "claude-code"
	}
	if q.Offline(target) {
		return q.Routes[target].skills
	}
	return q.Portability.Shared
}

// SnapshotNames selects each source tree used by at least one destination.
// A non-offline destination still needs the entire portable inventory.
func (q Request) SnapshotNames() []string {
	switch len(q.Targets) {
	case 0:
		return q.Eligible("")
	case 1:
		return q.Eligible(q.Targets[0].Name)
	}
	for _, t := range q.Targets {
		if len(q.Eligible(t.Name)) == len(q.Portability.Shared) {
			return q.Portability.Shared
		}
	}
	var names []string
	for _, name := range q.Portability.Shared {
		for _, t := range q.Targets {
			if _, ok := q.Routes[t.Name].copies[name]; ok {
				names = append(names, name)
				break
			}
		}
	}
	return names
}

// Only recognize names already in canonical form. Guessing how another
// spelling is sanitized could turn a user disable into an enabled alias.
func ledger(root string) ([]string, [32]byte, error) {
	var names []string
	var hashes [64]byte
	for i, file := range []string{"settings.json", "settings.local.json"} {
		layer, hash, err := readLayer(root, file)
		if err != nil {
			return nil, [32]byte{}, err
		}
		copy(hashes[32*i:], hash[:])
		names = append(names, layer...)
	}
	return names, sha256.Sum256(hashes[:]), nil
}

func readLayer(root, file string) ([]string, [32]byte, error) {
	data, exists, err := pi.ReadUserSettings(root, file)
	if err != nil || !exists {
		return nil, [32]byte{}, err
	}
	invalid := fmt.Errorf("cannot verify Droid disabledSkills in %s", filepath.Join(root, file))
	var fields map[string]json.RawMessage
	if jsoncheck.Validate(data) != nil || json.Unmarshal(data, &fields) != nil || fields == nil {
		return nil, [32]byte{}, invalid
	}
	var names []string
	for key, value := range fields {
		if !strings.EqualFold(key, "disabledSkills") {
			continue
		}
		if key != "disabledSkills" || json.Unmarshal(value, &names) != nil || names == nil {
			return nil, [32]byte{}, invalid
		}
		for _, name := range names {
			if !mdsource.ValidName(name) || strings.Contains(name, "_") || strings.ToLower(name) != name {
				return nil, [32]byte{}, invalid
			}
		}
	}
	return names, sha256.Sum256(data), nil
}

func DroidDisabled(root, name string) (bool, error) {
	names, _, err := ledger(root)
	return slices.Contains(names, name), err
}

func (q Request) CheckSettings() error {
	for _, r := range q.Routes {
		if r.settings != "" {
			if _, hash, err := ledger(r.settings); err != nil || hash != r.digest {
				return fmt.Errorf("Droid settings changed; retry")
			}
			break
		}
	}
	return nil
}

var shellFence = regexp.MustCompile("```[ \t]*!")

func skillReason(doc markdown.Document, name, next string, droid, intoDroid, kiro bool, disabled []string) string {
	if doc.Metadata["name"] != next {
		return "skill name must match its folder"
	}
	// A rename outside Droid cannot bypass its source ledger. Never use a
	// different destination name to evade a disable inside Droid itself.
	if droid && (intoDroid && name != next || strings.Contains(name, "_") || strings.ToLower(name) != name || slices.Contains(disabled, name)) {
		return "disabled in Droid or cannot verify the original name against Droid disables"
	}
	desc, _ := doc.Metadata["description"].(string)
	if strings.TrimSpace(desc) == "" || kiro && (len(name) > 64 || len(next) > 64 || utf8.RuneCountInString(desc) > 1024) {
		return "missing description or exceeds Kiro skill limits"
	}
	for field := range doc.Metadata {
		switch field {
		case "name", "description", "license", "compatibility":
		default:
			return "activation, tool or other metadata cannot be verified offline"
		}
	}
	if strings.Contains(doc.Body, "!`") || shellFence.MatchString(doc.Body) || strings.Contains(doc.Body, "${") || strings.Contains(doc.Body, "$(") {
		return "possible command substitution"
	}
	return ""
}

func (q *Request) PlanRoutes() error {
	type checked struct {
		doc    markdown.Document
		hash   string
		reason string
	}
	cache := map[skillcopy.Source]checked{}
	var disabled []string
	var settings string
	var ledgerErr error
	var hash [32]byte
	targets := q.Targets
	if len(targets) == 0 && model.OfflineAdapter(q.Source) {
		// Selection and source-only validation: no destination grants implied.
		targets = []Target{{}}
	}
	for _, t := range targets {
		if !q.Offline(t.Name) {
			continue
		}
		if q.Routes == nil {
			q.Routes = make(map[string]Route)
		}
		droid := q.Source == "droid" || t.Name == "droid"
		kiro := q.Source == "kiro" || t.Name == "kiro"
		hints := q.Routes[t.Name]
		r := Route{copies: make(map[string]string), agents: hints.agents, skillOrigins: hints.skillOrigins}
		_, skipped := q.agentCounts(t.Name)
		for _, name := range skipped {
			if r.agents.Keep[name] {
				r.preserved = append(r.preserved, name)
				r.warnings = append(r.warnings, "preserved original "+t.Name+" item: "+name)
			}
		}
		if droid {
			if settings == "" {
				settings = t.Root
				if q.Source == "droid" {
					settings = q.Roots[0]
				}
				disabled, hash, ledgerErr = ledger(settings)
			}
			if ledgerErr != nil {
				r.unverified = true
				r.warnings = append(r.warnings, "cannot verify Droid disabledSkills; skills withheld and prior copies preserved")
			} else {
				r.settings, r.digest = settings, hash
			}
		}
		for _, name := range q.Portability.Shared {
			if r.skillOrigins.Keep[name] {
				r.keptSkills++
				r.warnings = append(r.warnings, "preserved original "+t.Name+" item: "+name)
				continue
			}
			alias := q.SkillNames[Renderer(t.Name)].Names[name]
			next := alias
			if next == "" {
				next = name
			}
			source := skillcopy.Source{Path: filepath.Join(q.Skills, name), Name: alias}
			item, ok := cache[source]
			if !ok && !r.unverified {
				data, digest, nested, err := source.InspectCopy()
				switch {
				case err != nil:
					item.reason = "cannot verify skill tree or supporting assets"
				case nested:
					item.reason = "nested skills cannot be copied as assets"
				default:
					item.doc, err = markdown.Parse(data)
					if err != nil {
						item.reason = "cannot verify skill definition"
					}
					item.hash = digest
				}
				cache[source] = item
			}
			reason := item.reason
			if r.unverified {
				reason = "cannot verify Droid disabledSkills"
			} else if reason == "" {
				reason = skillReason(item.doc, name, next, droid, t.Name == "droid", kiro, disabled)
			}
			if reason != "" {
				r.skipped = append(r.skipped, plan.TargetSkipped{Target: t.Name, Artifact: "skill", Name: name, Reason: reason})
				label := t.Name
				if label == "" {
					label = q.Source
				}
				r.warnings = append(r.warnings, fmt.Sprintf("%s: skill %s withheld: %s; any previous copy remains available", label, name, reason))
				continue
			}
			r.copies[name] = item.hash
			r.skills = append(r.skills, name)
		}
		q.Routes[t.Name] = r
	}
	return nil
}

func (q Request) CopyDigest(target, name string) string { return q.Routes[target].copies[name] }

func (q Request) SkillIntents(target, dir string) ([]plan.DesiredOutput, error) {
	items, err := plan.SkillLinkIntents(q.Skills, dir, q.Eligible(target))
	if err != nil || !q.Offline(target) {
		return items, err
	}
	for i, item := range items {
		name := filepath.Base(item.Value)
		if alias := q.SkillNames[Renderer(target)].Names[name]; alias != "" {
			items[i].Destination = filepath.Join(dir, alias)
		}
		items[i].Kind, items[i].Value = "copy", q.CopyDigest(target, name)
	}
	return items, nil
}
