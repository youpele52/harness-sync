package legacy

import (
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"harness-sync/internal/opencode"
	"harness-sync/internal/pi"
	"harness-sync/internal/plan"
	"harness-sync/internal/securefs"
)

type Entry struct {
	Harness     string `json:"harness"`
	Kind        string `json:"kind"`
	Name        string `json:"name"`
	Path        string `json:"path"`
	Destination string `json:"proposed_destination,omitempty"`
	Status      string `json:"status"`
	Reason      string `json:"reason"`
}

type Report struct {
	Format   int      `json:"format_version"`
	Scope    string   `json:"scope"`
	Ready    bool     `json:"ready_for_apply"`
	Entries  []Entry  `json:"entries"`
	Notes    []string `json:"notes"`
	Errors   []string `json:"errors"`
	ExitCode int      `json:"exit_code"`
}

// Inspect only reads paths derived from caller-selected roots and validated IDs.
// A manifest is data, never a source of paths to open.
func Inspect(input Roots) Report {
	r := Report{Format: 1, Scope: "python-v2-reconciliation", Entries: []Entry{}, Errors: []string{}, Notes: []string{"Read-only comparison of recorded items and current names. No ownership, adoption, cleanup or authorization. Full destination preflight is still required.", "Generated agent links would become files. Codex skills move from .codex/skills to shared .agents/skills. Pi agents are skipped until extension verification or explicit preparation."}}
	if err := r.compare(input); err != nil {
		r.Errors = append(r.Errors, err.Error())
		r.ExitCode = 3
	}
	sort.Slice(r.Entries, func(i, j int) bool { return r.Entries[i].Path < r.Entries[j].Path })
	return r
}

func (r *Report) compare(input Roots) error {
	roots, err := input.resolve()
	if err != nil {
		return err
	}
	if err := plan.CheckOverlap(roots.Source, []string{filepath.Join(roots.Home, ".claude"), roots.Codex, roots.Pi, filepath.Join(roots.Home, ".agents/skills")}); err != nil {
		return err
	}
	home, err := securefs.OpenRoot(roots.Home)
	if err != nil {
		return err
	}
	defer home.Close()
	src, err := securefs.OpenRoot(roots.Source)
	if err != nil {
		return err
	}
	defer src.Close()
	m, err := readManifest(src, roots)
	if err != nil {
		return fmt.Errorf("legacy manifest: %w", err)
	}
	inv, portable, renderings, err := opencode.InspectFiltered(roots.Source, func(name string) bool { _, err := exec.LookPath(name); return err == nil }, []string{"claude", "codex", "pi"}, input.Skip, nil)
	if err != nil {
		return err
	}
	if len(inv.Skipped) > 0 {
		return fmt.Errorf("skipped source definitions prevent reliable stale classification")
	}
	shared := make(map[string]bool, len(portable.Shared))
	for _, id := range portable.Shared {
		shared[id] = true
	}
	paths := map[string]string{"claude": filepath.Join(roots.Home, ".claude"), "codex": roots.Codex, "pi": roots.Pi}
	for _, render := range renderings {
		name := render.Target
		dest, err := securefs.OpenRoot(paths[name])
		if err != nil {
			return fmt.Errorf("%s target: %w", name, err)
		}
		defer dest.Close()
		if name != "pi" {
			for id := range shared {
				if _, ok := m.Links[name+"_skills"][id]; !ok {
					r.checkUnrecorded(dest, "skills/"+id, name, "skill_link", id)
				}
				if name == "codex" && filepath.Join(roots.Home, ".agents/skills") != filepath.Join(roots.Codex, "skills") {
					r.checkUnrecorded(home, ".agents/skills/"+id, name, "shared_skill", id)
				}
			}
			for id, item := range m.Links[name+"_skills"] {
				rel := "skills/" + id
				e := Entry{Harness: name, Kind: "skill_link", Name: id, Path: filepath.Join(dest.Name(), rel)}
				e.Destination = e.Path
				if name == "codex" {
					e.Destination = filepath.Join(roots.Home, ".agents", rel)
				}
				r.checkLink(e, dest, rel, item, filepath.Join(roots.Source, rel), shared[id])
			}
		}
		ids := map[string]bool{}
		for id := range m.Generated[name] {
			ids[id] = true
		}
		for id := range m.Links[name+"_agents"] {
			ids[id] = true
		}
		expected := map[string]string{}
		for _, a := range render.Agents {
			id := a.Name
			if ids[a.SourceName] { // the Python tool never renamed an agent
				id = a.SourceName
			}
			expected[id] = fmt.Sprintf("%x", sha256.Sum256([]byte(a.Content)))
		}
		suffix := ".md"
		if name == "codex" {
			suffix = ".toml"
		}
		for id := range expected {
			if !ids[id] {
				rel := "agents/" + id + suffix
				r.checkUnrecorded(dest, rel, name, "agent_link", id)
				r.checkUnrecorded(src, ".harness-sync/generated/"+name+"/"+rel, name, "generated", id)
			}
		}
		for id := range ids {
			rel := "agents/" + id + suffix
			gen := ".harness-sync/generated/" + name + "/" + rel
			path := filepath.Join(src.Name(), gen)
			out := filepath.Join(dest.Name(), rel)
			e := Entry{Harness: name, Kind: "generated", Name: id, Path: path, Destination: out}
			if name == "pi" {
				e.Destination = ""
			}
			item := m.Generated[name][id]
			got, err := observe(src, gen)
			wanted, active := expected[id]
			switch {
			case item.Path != path || err != nil || got.Kind != "file" || got.HardLinkCount != 1 || got.ContentSHA256 != item.Digest:
				r.add(e, "conflict", "generated file is missing, unrecorded, changed or unverifiable")
			case !active:
				r.add(e, "stale", "no current source agent; preserve pending review")
			case wanted != item.Digest:
				r.add(e, "changed", "current rendering differs from the recorded generated bytes")
			default:
				r.add(e, "candidate", "generated bytes match; identity remains unproven")
			}
			e.Kind, e.Path = "agent_link", out
			r.checkLink(e, dest, rel, m.Links[name+"_agents"][id], path, active)
		}
	}
	settings, exists, err := pi.ReadSettings(roots.Pi)
	if err != nil {
		return err
	}
	if !exists {
		return nil
	}
	entries, err := pi.SkillEntries(settings)
	if err != nil {
		return err
	}
	count := 0
	for _, item := range entries {
		if strings.HasPrefix(item, "~/") {
			item = filepath.Join(roots.Home, filepath.FromSlash(item[2:]))
		}
		if filepath.Clean(item) == filepath.Join(roots.Source, "skills") {
			count++
		}
	}
	r.Notes = append(r.Notes, "Pi settings check covers only absolute and ~/ whole-root entries, not aliases or extension discovery.")
	if count > 0 {
		e := Entry{Harness: "pi", Kind: "settings", Path: filepath.Join(roots.Pi, "settings.json"), Name: "skills"}
		if count > 1 || len(portable.Excluded) > 0 {
			r.add(e, "conflict", "duplicate or unfiltered whole-root entry; preserve settings and review filtered discovery")
		} else {
			r.add(e, "candidate", "equivalent whole-root entry is unowned; leave unchanged")
		}
	}
	return nil
}

func observe(root *os.Root, rel string) (securefs.Observation, error) {
	p, err := securefs.OpenParentNoFollow(root, rel)
	if err != nil {
		return securefs.Observation{}, err
	}
	defer p.Close()
	return p.ObserveBounded(4 << 20)
}

func (r *Report) checkLink(e Entry, root *os.Root, rel string, item link, target string, active bool) {
	got, err := observe(root, rel)
	switch {
	case item.Path != e.Path || item.Target != target || err != nil || got.Kind != "link" || got.LinkTarget != target:
		r.add(e, "conflict", "missing or mismatched record, path or literal link target; preserve for independent review")
	case !active:
		r.add(e, "stale", "not in current portable inventory; preserve pending review")
	default:
		r.add(e, "candidate", "record and link agree; identity remains unproven")
	}
}

func (r *Report) add(e Entry, status, reason string) {
	if status == "conflict" || status == "stale" {
		e.Destination = ""
	}
	e.Status, e.Reason = status, reason
	r.Entries = append(r.Entries, e)
	if status != "candidate" {
		r.ExitCode = 3
	}
}
