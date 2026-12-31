package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"harness-sync/internal/codex"
	"harness-sync/internal/inspection"
	"harness-sync/internal/markdown"
	"harness-sync/internal/mdsource"
	"harness-sync/internal/securefs"
	"harness-sync/internal/state"
	"harness-sync/internal/syncer"
)

func validateRendered(target string, data []byte) error {
	if target == "codex" {
		return codex.ValidateAgent(data)
	}
	parse := markdown.Parse
	if target == "grok" {
		parse = mdsource.ParseGrokAgent
	}
	doc, err := parse(data)
	if err != nil {
		return err
	}
	desc, _ := doc.Metadata["description"].(string)
	if strings.TrimSpace(desc) == "" || strings.TrimSpace(doc.Body) == "" {
		return fmt.Errorf("missing rendered description or body")
	}
	return nil
}

type healthRow struct {
	Name        string `json:"harness"`
	Detection   string `json:"detection"`
	Independent int    `json:"independent"`
	Managed     int    `json:"managed"`
	Skipped     int    `json:"skipped"`
	Files       string `json:"files"`
	Native      string `json:"native"`
}

func (h healthRow) String() string {
	if h.Files != "inspected" {
		return h.Detection + "; " + h.Files
	}
	return fmt.Sprintf("%s; %d independent, %d managed, %d skipped", h.Detection, h.Independent, h.Managed, h.Skipped)
}

func (d *diagnostic) health(dir string, f diagnosticFlags) {
	if watcher, err := syncer.ReadWatchStatus(dir); err != nil {
		d.problem("watch", err.Error(), "Inspect hs watch --status.")
	} else if watcher.Status != "stopped" {
		d.Issues = append(d.Issues, finding{Code: "watch", Severity: "info", Message: "Watch: " + watcher.Status})
	}
	if paths, err := syncer.BundlePaths(dir); err != nil {
		d.problem("skill", err.Error(), "Inspect hs skill status.")
	} else if len(paths) > 0 {
		d.Issues = append(d.Issues, finding{Code: "skill", Severity: "info", Message: fmt.Sprintf("%d registered operating skills. Check hs skill status.", len(paths))})
	}
	root, err := securefs.OpenRoot(dir)
	if err == nil {
		if err := securefs.CheckStateRoot(root); err != nil {
			d.problem("state", err.Error(), "Check state permissions.")
		}
		if _, err := root.Lstat("sync-pending.json"); !errors.Is(err, os.ErrNotExist) {
			d.problem("pending", "An interrupted run may need recovery.", "Keep backups. Inspect hs rollback --recover --dry-run.")
		}
		root.Close()
	} else if !errors.Is(err, os.ErrNotExist) {
		d.problem("state", err.Error(), "Check state access.")
	}
	m, err := savedManifest(dir)
	if err != nil {
		d.problem("manifest", err.Error(), "Inspect the ownership manifest.")
		return
	}
	roots := rootOverrides{}
	for k, v := range f.named {
		roots[k] = v
	}
	if len(f.targets) == 1 && filepath.IsAbs(f.targetRoot) {
		roots[f.targets[0]] = f.targetRoot
	}
	pref, _ := state.ReadPreference(dir)
	source := f.source
	if source == "" {
		source = pref.Source
	}
	if source != "" && filepath.IsAbs(f.root) {
		roots[source] = f.root
	}
	detected := discover(roots, desktopDirs)
	for _, msg := range detected.Errors {
		d.problem("discovery", msg, "Check your home directory.")
	}
	for _, item := range detected.Harnesses {
		h := healthRow{Name: item.Name, Detection: discoveryLabel(item), Files: "not checked", Native: "unverified"}
		if item.State == "unknown" {
			d.problem("root", harnessName(item.Name)+": "+item.RootResolution, "Check the root and permissions.")
		}
		if item.State != "not_found_in_checked_locations" {
			for _, msg := range item.RootWarnings {
				d.Issues = append(d.Issues, finding{Code: "root", Severity: "warning", Harness: item.Name, Message: msg})
			}
		}
		if item.State == "unverified" {
			var q inspection.Request
			skipped := 0
			err := inspectSelected(&preview{}, item.Name, inventoryOptions{Root: item.Root, StateRoot: dir, SyncInput: &q, Skip: independent(m, &skipped, false, nil)})
			if err != nil {
				h.Files = "unavailable"
				d.Issues = append(d.Issues, finding{Code: "inventory", Severity: "warning", Harness: item.Name, Message: err.Error()})
			} else {
				h.Files = "inspected"
				h.Independent = len(q.Agents) + len(q.Portability.Shared)
				h.Skipped = len(q.Issues) + len(q.Portability.Excluded)
				if m != nil {
					skills, agents, _, _ := inspection.OutputPaths(inspection.Target{Name: item.Name, Root: item.Root, SkillsRoot: f.skillRoot})
					for _, e := range m.Entries {
						p := pathKey(filepath.Dir(e.Destination))
						if p == pathKey(skills) || p == pathKey(agents) {
							h.Managed++
							if e.Kind == "link" {
								if info, err := os.Lstat(e.Target); err != nil || !info.IsDir() {
									d.Issues = append(d.Issues, finding{Code: "broken_link", Severity: "error", Harness: item.Name, Path: e.Destination, Message: "Recorded skill link has no readable source directory."})
									d.Exit = 3
								}
							}
						}
					}
				}
				h.Skipped += max(0, skipped-h.Managed)
				for _, problem := range q.Issues {
					d.Issues = append(d.Issues, finding{Code: "definition", Severity: "warning", Harness: item.Name, Path: problem.Path, Message: problem.Reason})
				}
			}
			if f.deep {
				h.Native = nativeEvidence(item)
				if item.Name == "claude-code" && f.claudeHash != "" {
					names, err := probeClaude(item.Root, f.claudeHash)
					if err != nil {
						d.problem("native_probe", err.Error(), "Check the local executable and version.")
					} else if len(names) > 0 {
						h.Native = fmt.Sprintf("Native listing: %d user agents (%s). Skills and execution unverified.", len(names), strings.Join(names, ", "))
					}
				}
				if item.Name == "omp" && f.ompHash != "" {
					skills, agents, err := probeOmp(item.Root, f.ompHash)
					if err != nil {
						d.problem("native_probe", err.Error(), "Check the local executable and version.")
					} else {
						h.Native = fmt.Sprintf("%s (%s) and %s (%s): files load in an isolated omp profile. Your omp settings and execution are unverified.", countLabel(len(skills), "skill"), strings.Join(skills, ", "), countLabel(len(agents), "agent"), strings.Join(agents, ", "))
					}
				}
			}
		}
		d.Harnesses = append(d.Harnesses, h)
	}
}

func nativeEvidence(item detection) string {
	switch item.Name {
	case "droid":
		return "Unverified. Check /droids and the Effective view in /skills; project overrides and disabled skills can change what loads."
	case "kiro":
		return "Unverified. Confirm Kiro CLI V3, then check global agents, skills and custom-agent visibility separately. The IDE may share these files."
	}
	step := map[string]string{"opencode": "Check the agent list and skill picker in OpenCode.", "claude-code": "Check /agents and the skill menu in Claude Code.", "codex": "Check /skills and the custom agent list in Codex.", "pi": "Check pi-subagents and the Pi skill picker.", "grok": "Check the agents and skills lists in Grok Build.", "copilot": "Check the agent picker and skill list in Copilot CLI.", "antigravity": "Check the agents and skills lists in Antigravity.", "muse": "Check the skills list and ask Muse Code to run a named agent.", "devin-local": "Check the agent and skill selectors in Devin Local.", "omp": "Check the skill list and task agents in Oh My Pi."}[item.Name]
	return "Unverified. " + step
}
