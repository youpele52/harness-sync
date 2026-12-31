package inspection

import (
	"crypto/sha256"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"harness-sync/internal/agentname"
	"harness-sync/internal/mdsource"
	"harness-sync/internal/plan"
	"harness-sync/internal/securefs"
)

const AliasConflict = "alias may belong to a withheld definition; resolve skipped items before replacing it"

// AliasReserved is a veto, never evidence that a replacement is authorized.
func (q Request) AliasReserved(target string, kind agentname.Kind, name, source string) bool {
	original, alias := q.Names.Source(Renderer(target), kind, name)
	if alias && original != source {
		return true
	}
	r := q.Routes[target]
	hints := r.agents
	if kind == agentname.Skill {
		hints = r.skillOrigins
	}
	for imported, restored := range hints.Original {
		if restored == name && imported != source {
			return true
		}
	}
	return false
}

func (q Request) protectAliases(view *plan.IntentPreview, scopes []plan.TargetOutputScope) {
	view.Operations = slices.DeleteFunc(view.Operations, func(op plan.Intent) bool {
		if op.Action != "update" || !q.Offline(op.Target) || !q.Withheld(op.Target, op.Kind == "file") {
			return false
		}
		name := filepath.Base(op.Destination)
		kind := agentname.Skill
		renderer := Renderer(op.Target)
		source := name
		if op.Kind == "file" {
			kind = agentname.Agent
			for _, scope := range scopes {
				if scope.Target == op.Target && scope.Artifact == "agent" {
					name = strings.TrimSuffix(name, scope.Suffix)
					break
				}
			}
			source = name
			for _, render := range q.Rendered {
				if render.Target == renderer {
					for _, a := range render.Agents {
						if a.Name == name && a.SourceName != "" {
							source = a.SourceName
						}
					}
				}
			}
		} else {
			for from, to := range q.SkillNames[renderer].Names {
				if to == name {
					source = from
					break
				}
			}
		}
		if !q.AliasReserved(op.Target, kind, name, source) && (op.Target != "muse" || kind != agentname.Agent || museMatches(op, source)) {
			return false
		}
		view.Blocked = true
		view.Conflicts = append(view.Conflicts, plan.IntentConflict{Target: op.Target, Destination: op.Destination, Reason: AliasConflict})
		return true
	})
}

func museMatches(op plan.Intent, source string) bool {
	root, err := securefs.OpenRoot(filepath.Dir(op.Destination))
	if err != nil {
		return false
	}
	defer root.Close()
	parent, err := securefs.OpenParentNoFollow(root, filepath.Base(op.Destination))
	if err != nil {
		return false
	}
	defer parent.Close()
	data, err := parent.ReadRegular(8 << 20)
	return err == nil && fmt.Sprintf("%x", sha256.Sum256(data)) == op.Precondition.ContentSHA256 && mdsource.MuseSourceName(data) == source
}
