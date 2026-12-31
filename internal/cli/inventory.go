package cli

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"harness-sync/internal/claude"
	"harness-sync/internal/codex"
	"harness-sync/internal/inspection"
	"harness-sync/internal/mdsource"
	"harness-sync/internal/model"
	"harness-sync/internal/native"
	"harness-sync/internal/opencode"
	"harness-sync/internal/pi"
	"harness-sync/internal/syncer"
)

type inventoryOptions struct {
	Skip         mdsource.SkipManaged
	SyncInput    *inspection.Request
	Root         string
	RenderTarget string
	PreviewPi    bool
	PreparePi    bool
	PiRoot       string
	Targets      []targetSpec
	StateRoot    string
	Prune        bool
	Status       bool
}

// skipRegistered also leaves out the operating skills that hs installed. It
// returns skip itself, which can be nil, when there are none.
func skipRegistered(stateRoot string, skip mdsource.SkipManaged) (mdsource.SkipManaged, error) {
	paths, err := syncer.BundlePaths(stateRoot)
	if err != nil || len(paths) == 0 {
		return skip, err
	}
	keys := map[string]bool{}
	for path := range paths {
		keys[pathKey(path)] = true
	}
	return func(root, rel string, entry fs.DirEntry, data []byte) bool {
		if keys[pathKey(filepath.Join(root, filepath.FromSlash(rel)))] {
			return true
		}
		return skip != nil && skip(root, rel, entry, data)
	}, nil
}

func inspectSelected(r *preview, selected string, options inventoryOptions) error {
	r.Source = selected
	if options.StateRoot != "" {
		var err error
		if options.Skip, err = skipRegistered(options.StateRoot, options.Skip); err != nil {
			return err
		}
	}
	if selected == "opencode" {
		r.SourceWarnings = append(r.SourceWarnings, "canonical plural skill and Markdown agent directories and limited V1- or V2-shaped inline agents are inspected; other configured, compatible and project discovery surfaces are not inspected and source promotion is unverified")
	}
	targets := options.Targets
	request := inspection.Request{Names: nameTable, Source: selected, State: options.StateRoot, Targets: targets, Prune: options.Prune, Status: options.Status, PreparePi: options.PreparePi}
	var renderers []string
	for _, spec := range targets {
		if spec.Name == selected {
			return fmt.Errorf("source cannot target itself")
		}
		if spec.Name != "pi" || options.PreparePi {
			renderers = append(renderers, inspection.Renderer(spec.Name))
		}
	}
	if options.RenderTarget != "" {
		renderers = append(renderers, options.RenderTarget)
	}
	sort.Strings(renderers)
	if selected != "opencode" {
		if err := checkNonOpenCodeRender(options, selected); err != nil {
			return err
		}
	}
	var docs mdsource.Inventory
	var label string
	var hints itemHints
	// Linked and managed definitions are filtered before the readers can
	// report issues. Reserve their filenames without following the links.
	var occupied []string
	if skip := options.Skip; skip != nil && slices.Contains(renderers, "muse") {
		options.Skip = func(root, rel string, entry fs.DirEntry, data []byte) bool {
			if !skip(root, rel, entry, data) {
				return false
			}
			if file, ok := strings.CutPrefix(rel, model.AgentDir(selected)+"/"); ok {
				name, _, _ := strings.Cut(file, "/")
				name = strings.TrimSuffix(name, filepath.Ext(name))
				occupied = append(occupied, strings.TrimSuffix(name, ".agent"))
				// OpenCode renders inside its inventory pass.
				if selected == "opencode" {
					hints.reserveMuseAgents(occupied)
				}
			}
			return true
		}
	}
	var skillTexts, agentTexts map[string]string
	var err error
	switch selected {
	case "opencode":
		root, err := resolveRoot(options.Root)
		if err != nil {
			return err
		}
		r.Root = root
		hasBinary := func(bin string) bool { _, err := exec.LookPath(bin); return err == nil }
		var inventory opencode.Inventory
		var portability opencode.Portability
		if len(renderers) == 0 && options.Skip == nil {
			inventory, portability, err = opencode.Inspect(root, hasBinary)
		} else {
			hints, err = nameHints(options.StateRoot, selected, root, filepath.Join(root, "skills"), targets, renderers)
			if err != nil {
				return err
			}
			inventory, portability, request.Rendered, err = opencode.InspectFiltered(root, hasBinary, renderers, options.Skip, hints.agents)
		}
		if err != nil {
			return err
		}
		r.Canonical, r.Portability = &inventory, &portability
		request.Agents, request.Issues = inventory.Agents, inventory.Skipped
		skillTexts, agentTexts = inventory.SkillTexts, inventory.AgentTexts
		if options.PreviewPi {
			r.Scope = "source-inventory-and-pi-illustration"
			r.PiPreview, err = previewPi(root, options.PiRoot, options.StateRoot, options.PreparePi, inventory, portability)
			return err
		}
	case "pi":
		r.Source, r.Scope = selected, "pi-source-inventory"
		root, err := resolvePiRoot(options.Root)
		if err != nil {
			return err
		}
		r.Root = root
		var inventory pi.SourceInventory
		if options.SyncInput != nil && pi.InspectExtension(root).Status == "unverified" {
			home, homeErr := os.UserHomeDir()
			if homeErr != nil {
				return homeErr
			}
			inventory.SharedSkillRoot = filepath.Join(home, ".agents", "skills")
			inventory.Inventory, err = mdsource.Inspect(root, mdsource.Options{IncludeAgents: true, RequireAgentName: true, Skip: options.Skip})
		} else {
			inventory, err = pi.InspectFiltered(root, options.Skip)
		}
		if err != nil {
			return err
		}
		inventory.Warnings = append(inventory.Warnings, markdownPortabilityWarning)
		r.PiSource = &inventory
		docs, label = inventory.Inventory, "Pi"
		request.Roots = []string{root, inventory.SharedSkillRoot}
	case "claude-code":
		r.Source, r.Scope = selected, "claude-code-source-inventory"
		root, err := resolveClaudeRoot(options.Root)
		if err != nil {
			return err
		}
		r.Root = root
		inventory, err := claude.InspectFiltered(root, options.Skip)
		if err != nil {
			return err
		}
		inventory.Warnings = append(inventory.Warnings, markdownPortabilityWarning)
		r.Claude = &inventory
		docs, label = inventory, "Claude Code"
	case "codex":
		r.Source, r.Scope = selected, "codex-source-inventory"
		root, err := resolveCodexRoot(options.Root)
		if err != nil {
			return err
		}
		r.Root = root
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		inventory, err := codex.InspectFiltered(home, root, options.Skip)
		if err != nil {
			return err
		}
		inventory.Warnings = append(inventory.Warnings, markdownPortabilityWarning)
		r.CodexSource = &inventory
		docs, label = inventory.Inventory, "Codex"
		request.Roots = []string{root, inventory.SkillRoot}
		request.Skills = inventory.SkillRoot
	case "grok", "antigravity", "muse", "copilot", "devin-local", "omp", "droid", "kiro":
		r.Source, r.Scope = selected, "native-source-inventory"
		root, err := resolveNativeRoot(selected, options.Root)
		if err != nil {
			return err
		}
		r.Root = root
		inventory, err := native.InspectFiltered(selected, root, options.Skip)
		if err != nil {
			return err
		}
		inventory.Warnings = append(inventory.Warnings, markdownPortabilityWarning)
		r.NativeSource = &inventory
		docs, label = inventory.Inventory, selected
	default:
		return fmt.Errorf("source %q inspection is not implemented; no fallback was used", selected)
	}
	if selected != "opencode" {
		portability := classifyMarkdownSkills(docs)
		r.Portability = &portability
		request.Agents, request.Issues = docs.Agents, docs.Issues
		skills := request.Skills
		if skills == "" {
			skills = filepath.Join(r.Root, "skills")
		}
		skillTexts, agentTexts = documentTexts(docs)
		hints, err = nameHints(options.StateRoot, selected, r.Root, skills, targets, renderers)
		if err != nil {
			return err
		}
		hints.reserveMuseAgents(occupied)
		for _, target := range renderers {
			render, err := mdsource.RenderNamedTarget(docs, mdsource.RenderOptions{SourceID: selected, Label: label, Target: target, Hints: hints.agents[target]})
			if err != nil {
				return err
			}
			request.Rendered = append(request.Rendered, render)
		}
	}
	if len(targets) > 1 {
		r.RenderedTargets = request.Rendered
		r.Scope = "restricted-multi-target-inspection"
	} else if len(request.Rendered) == 1 {
		r.RenderTarget = request.Rendered[0].Target
		r.RenderedAgents = request.Rendered[0].Agents
		if render := request.Rendered[0]; request.Offline(render.Target) && len(render.Skipped) > 0 {
			r.SourceWarnings = append(r.SourceWarnings, "Offline agent restrictions could not be verified. Withheld: "+strings.Join(render.Skipped, ", "))
		} else if options.RenderTarget == "grok" && len(render.Skipped) > 0 {
			r.SourceWarnings = append(r.SourceWarnings, mdsource.GrokMCPWarning+" Skipped: "+strings.Join(render.Skipped, ", "))
		}
		r.Scope += "-and-render"
	}
	if len(targets) == 0 && options.SyncInput == nil {
		return nil
	}
	if len(targets) == 1 {
		r.Scope = "restricted-target-inspection"
	}
	if len(request.Roots) == 0 {
		request.Roots = []string{r.Root}
	}
	if request.Skills == "" {
		request.Skills = filepath.Join(r.Root, "skills")
	}
	request.Portability = *r.Portability
	request.SkillNames = skillNames(request, hints.skills, skillTexts, agentTexts)
	for _, target := range targets {
		renderer := inspection.Renderer(target.Name)
		request.SetOriginHints(target.Name, hints.agents[renderer], hints.skills[renderer])
	}
	if err := request.PlanRoutes(); err != nil {
		return err
	}
	if options.SyncInput != nil {
		*options.SyncInput = request
		return nil
	}
	r.TargetInspection, err = inspection.Inspect(request)
	return err
}

func checkNonOpenCodeRender(options inventoryOptions, source string) error {
	if options.PreviewPi {
		return fmt.Errorf("Pi illustration currently requires an OpenCode source")
	}
	if options.RenderTarget == "" {
		return nil
	}
	if !mdsource.SupportedRenderTarget(options.RenderTarget) {
		return fmt.Errorf("unsupported illustrative target %q", options.RenderTarget)
	}
	target := options.RenderTarget
	if target == "claude" {
		target = "claude-code"
	}
	if target == source {
		return fmt.Errorf("source cannot target itself")
	}
	return nil
}

// Use the same independent inventory for discovery, planning and revalidation.
// A mixed root is never promoted wholesale. The coordinator requires explicit
// evidence of each skipped managed destination, including Windows copies.
func syncInventory(inv *preview, source string, options inventoryOptions) (inspection.Request, map[string]bool, error) {
	var q inspection.Request
	m, err := savedManifest(options.StateRoot)
	if err != nil {
		return q, nil, err
	}
	excluded := map[string]bool{}
	var managed, linked []string
	options.SyncInput = &q
	options.Skip = skipManaged(m, false, func(path string, recorded bool) {
		excluded[path] = true
		if recorded {
			managed = append(managed, path)
		} else {
			linked = append(linked, path)
		}
	})
	if err := inspectSelected(inv, source, options); err != nil {
		return q, nil, sourceHint(err, source, options.StateRoot)
	}
	if len(managed)+len(linked) > 0 && len(q.Agents)+len(q.Portability.Shared) == 0 {
		return q, nil, sourceHint(fmt.Errorf("%s %w", source, errOnlyManaged), source, options.StateRoot)
	}
	sort.Strings(managed)
	sort.Strings(linked)
	q.Managed, q.Linked = managed, linked
	return q, excluded, nil
}
