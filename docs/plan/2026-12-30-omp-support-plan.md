# Oh My Pi (`omp`) support with native-name renaming

- **Status:** Implemented
- **Created:** 2026-12-30 00:16 CET
- **Last modified:** 2026-12-30 01:24 CET
- **Review:** one independent review completed; post-review revisions not independently re-reviewed
- **Project root:** `/Users/youpele/DevWorld/harness-sync`
- **Inspected:** branch `main`, commit `412f40bcd2729a51040140c910b51b5ff2567ccf`
- **Worktree at inspection:** one uncommitted user edit, line 1 of `README.md` (`# harness-sync (hs)`). Preserve it.
- **Upstream reference:** `/tmp/omp-src.urEGSB/repo` at `ae1a7b8` (read-only, untrusted; never run it). Behaviour tested natively with omp 19.8.12 on macOS only.
- **Related issues:** none

## 1. Goal and definition of done

Add `omp` as a sync source and target. If omp has its own agent with a user's agent's name, omp's version keeps the name and the user's is written as `<name>-custom`, only in omp. Nothing is dropped.

Done when:

1. `omp` works in `detect`, `source set`, `--source`, `--target`, `--target-root-for`, `--import-from`, `diff`, `doctor`, `validate`, `inventory`, `watch`, `skill install` and Harness Assist.
2. Source agents named `scout`, `reviewer`, `security-reviewer`, `task`, `sonic`, `main` or `sub` reach omp under a free `-custom` name, in both file name and frontmatter. Other targets are unchanged.
3. The same set of source names always gives the same output names, whatever the order. A repeat sync is `clean`.
4. Every rename appears in text output and in an additive JSON field.
5. A renamed file is updated, detected as stale and pruned like any other output. It is never imported back or sent to its origin.
6. A restriction recognised in the source is kept or narrowed in omp for built-in tools, MCP and spawning, from every source harness. The two limits omp cannot express per agent (4.3) are documented.
7. When Pi and omp roots overlap, automatic selection skips omp with a warning. An explicit omp target or omp source is refused. Both messages name the folder and the fix.
8. All commands in section 7 pass, and no existing JSON field changes name, type or meaning.

## 2. Verified background

**omp**

- Reads `<agentDir>/skills/<name>/SKILL.md` and `<agentDir>/agents/*.md`, both one level deep. Symlinks work. Agents need `name` and `description`. hs's frontmatter and HTML marker load.
- User agents override bundled agents of the same name (`task/discovery.ts`), so an unrenamed `reviewer` would silently replace omp's own. `main` and `sub` never load (`discovery/helpers.ts`).
- `tools` takes CSV or an array. Omitted or null gives the full default toolset; `[]` is an empty allowlist.
- `tools` never limits MCP. Omitted `mcp` means every server the parent sees; `mcp: none` means none (`docs/task-agent-discovery.md`, `parseAgentMcp`).
- `task` without `spawns` means any agent. `spawns: []` parses as absent, so with `task` it also means any agent. `spawns` without `task` adds `task`. To deny spawning, omit both.
- `task.maxRecursionDepth` defaults to 1, so a synced subagent can delegate only if the user raises it.
- `read` also fetches URLs and lists folders. Only the global `fetch.enabled` setting turns URLs off. Extension and custom tools are added regardless of `tools`.
- Agents in the native folder keep omp tool names. Claude names are translated only for Claude plugin agents, so `WebFetch` is not recognised there.
- omp ships **no built-in skills**, so skills are never renamed. They are linked or copied as for other harnesses.
- omp writes a task-agent cache under its agent directory during discovery, and `render-system` starts configured extensions and MCP servers. A probe must therefore not run against the user's real folder.

**harness-sync**

- Rendering happens in `cli.inspectSelected`. `RenderedAgent.Name` becomes the file name through `plan.AgentFileIntents`, and content already contains names and references.
- Ownership is keyed by destination path. Update, stale, prune, backup and rollback therefore work on `reviewer-custom.md` without a schema change.
- `independent()` skips managed destinations, links and files with the generated marker, so managed omp files are already excluded from source promotion and import.
- `ImportRecord.Name` comes from the file name in the *destination*, which is the name the item has when that harness later acts as the source. `fromOrigin` must compare it with the **source** name, never the rendered name.
- `importItems` checks for duplicates using source names, which is wrong once a name changes on the way into omp.

## 3. Scope

**In scope:** user-scope skills and agents; target, source and import; renaming; tool mapping; detection; doctor; Assist launch; tests; docs.

**Out of scope:** project `.omp/`, MCP, rules, extensions, plugins, editing omp settings, native-name entries for other harnesses, version bump, release.

**Must not change:** output for the existing eight harnesses; conflict handling for unowned files; no-follow reads, lock, backups and recovery; rejection of relative `PI_CODING_AGENT_DIR`; report `format_version`.

"Native" means bundled in omp. A file the user wrote in omp's `agents/` folder is not native. If it occupies a planned path, it stays a conflict.

## 4. Settled design

### 4.1 Rename at render time

Names are assigned in the CLI rendering step, before the sync planner runs. This is the only point where file name, frontmatter and references can change together. Preview, apply, watch, status, diff and revalidation all reuse that rendering. Ownership code keeps working on real paths.

New standalone package `internal/agentname`:

```go
type Hints struct {
    Keep     map[string]bool   // source names whose original already lives in this target
    Original map[string]string // imported source name -> name before an import rename
    Occupied []string          // names of skipped source definitions
}
func Assign(target string, sources []string, h Hints) map[string]string // changed names only
func Reason(target, name string) string           // "native_agent", "reserved_name" or ""
func Source(target, output string) (string, bool) // reviewer-custom-2 -> reviewer
func Mentions(text, name string) bool
```

One table maps target to names and reasons. Only `omp` is populated. Its key is the renderer ID, which equals the harness ID for omp.

`Assign` rules:

1. Taken names are all source names, `Occupied` names, the target's native names and names already assigned.
2. Visit sources in sorted order. A native name not in `Keep` gets the first free of `<name>-custom`, `<name>-custom-2`, `-3` and so on.
3. An agent whose own name is `reviewer-custom` keeps it. `reviewer` then becomes `reviewer-custom-2`.
4. If `Original` has an entry, use the original name when it is free. Otherwise keep the source name.

If the user later adds their own `reviewer-custom`, that agent takes its natural file and `reviewer` moves to `-2`. Both are ordinary owned operations. `Occupied` stops a temporary frontmatter error from moving files.

### 4.2 Origin tracking

| Case | Result |
| --- | --- |
| Claude `reviewer` → omp | `reviewer-custom.md`, owned by path |
| Import from omp | Managed or marked `reviewer-custom.md` is skipped |
| Hand-written omp `reviewer` imported into Claude, then Claude → omp | Original is kept and not sent back. References still say `reviewer` (`Keep`) |
| Import Claude `reviewer` into omp | Editable `reviewer-custom.md`. Receipt has `name: reviewer-custom`, `original_name: reviewer` |
| omp is then the source | Not sent back to Claude. Other harnesses receive `reviewer`, unless another omp agent has that name |
| Import into omp where `reviewer-custom.md` is unrelated | Refused, as today |

`original_name` is needed because an import from an agent genuinely called `reviewer-custom` would otherwise look identical. It also keeps the rename inside omp.

### 4.3 Tools, MCP and spawning

Rendered omp agents may carry `tools`, `spawns` and `mcp`. An empty tool list is `tools: []`, never an omitted field. Never emit `spawns: []` or omp's `find`, which is AI code search.

Two limits cannot be expressed per agent, so they are documented rather than hidden:

1. **URLs through `read`.** If the source allows `read` but *explicitly* denies web access, keep `read` and warn once per agent: ``omp's `read` can also open URLs; `fetch.enabled: false` turns that off for all agents.`` A global denial (`*`) counts as explicit. An allowlist that merely lacks a web tool gives no warning. This is the one accepted exception to "never widen" within the tools hs controls.
2. **Extension and custom tools.** omp adds these regardless of `tools`. Document this; no per-agent warning.

The user's own omp setting `task.agentMcp` replaces an agent's `mcp` value. That is their choice; document it.

Source tools that omp covers with `read` (folder listing, web fetch) never add `read` when it was denied or not granted. Warn if that loses a capability.

**OpenCode.** A new omp-only resolver leaves `toolFlags` and all other targets unchanged. It reads `tools`, `permission` (string or map) and the V2 `permissions` rule list.

- Start with `read`, `grep`, `glob`, `bash`, `edit`, `write` and `task` allowed. `web_search` needs an explicit allow, as for other targets.
- Apply global values first (`*`, or a string-valued `permission`), then specific keys. A specific allow overrides a global denial. A specific denial in either field wins over an allow in the other.
- `ask`, and a pattern map containing any non-allow rule, count as denied with a warning. Unrecognised values also count as denied.
- Aliases: `glob`/`find`, `list`/`ls`, `shell`/`bash`, `subagent`/`task`. A denial of `edit`, `write`, `patch` or `apply_patch` denies both `edit` and `write`, because OpenCode's `edit` permission covers all three operations.
- `ls: false` has no effect on `read`.
- V2 rules are ordered, so the last matching rule wins. A rule for a narrower resource can only deny, never grant.
- Emit `task` with `spawns: [assigned target names]` only when there are delegation targets and `task` is allowed. Otherwise omit both, and warn if a denial removed them.
- Emit `mcp: none` when the global value denies, or when a denied key is not a known OpenCode tool, since it may be an MCP tool such as `server_*`. Agents with only booleans for known tools keep MCP. Warn if this drops an MCP tool the agent explicitly allowed.

| Input | Result |
| --- | --- |
| `tools: {write: false, edit: false, bash: true}` | `read, grep, glob, bash`; MCP kept |
| `tools: {read: true, bash: false, webfetch: false}` with delegates | `read, grep, glob, edit, write, task`; `spawns` lists the delegates; URL warning; MCP kept |
| `permission: {edit: deny, bash: deny}` with `tools: {ls: false, write: true, edit: false}` | `read, grep, glob`; MCP kept |

**Claude Code.** Names match case-insensitively; commas inside parentheses do not split.

- Direct: Read, Grep, Glob, Bash, Edit, Write; MultiEdit→`edit`; WebSearch→`web_search`; TodoWrite and TodoRead→`todo`; AskUserQuestion→`ask`; unscoped Task or Agent→`task`, which allows any agent.
- `Agent(x, y)` or `Task(x, y)`: `task` plus `spawns` with the assigned names of source agents. Drop unknown names with a warning. If none remain, omit both.
- LS, NotebookRead, WebFetch and Skill need a direct Read; NotebookEdit needs a direct Edit. Otherwise omit and warn.
- Omit and warn for other scoped entries such as `Bash(git diff:*)`, MCP names and unknown names.
- `disallowedTools` removes tools; a scoped denial removes the whole tool. If `tools` is omitted, start from the list of direct omp tools above.
- `mcp: none` when `tools` is non-null and not `*`, or when `disallowedTools` names any MCP tool or `*`. Warn when MCP entries are dropped.
- With `tools` omitted, null or `*` and no `disallowedTools`, omit all three fields. Malformed or empty input gives `tools: []` and `mcp: none`.

**Other Markdown sources, omp target only.** With no restriction field, omit `tools` and `mcp`.

| Source | Restriction fields | Result |
| --- | --- | --- |
| Pi | `tools`, `excludeTools`, `allowedAgents`, `maxSubagentDepth`, `extensions` | Rules below |
| Codex | `sandbox_mode`, `tools`, `features` with a `false` value | `read-only` gives the read-only result; `danger-full-access` is no restriction; anything else fails closed |
| Cursor | `readonly`, `tools` | `readonly: true` gives the read-only result; `false` is no restriction; anything else fails closed |
| Gemini | `tools` | Only `*` is no restriction; anything else fails closed |
| Copilot | `tools` | Only `*` is no restriction; anything else fails closed |
| Devin Local | `allowed-tools`, `tools` | Fails closed |

- **Read-only result:** `tools: [read, grep, glob]`, `mcp: none`.
- **Fails closed:** `tools: []`, `mcp: none` and a warning naming the field. It applies if any listed field cannot be mapped, even beside a read-only marker.
- **Pi:** `read`, `grep`, `bash`, `edit` and `write` keep their names; `find`→`glob`; `ls` needs `read`; `subagent`→`task`. Drop `mcp:`, path and unknown entries with a warning. Any `tools` field gives `mcp: none`; a null or empty one gives `tools: []`.
  - `excludeTools` removes tools, starting from Pi's built-ins if `tools` is omitted. An excluded MCP tool gives `mcp: none`.
  - `allowedAgents` becomes `spawns` with assigned names. If empty or unknown, omit `task`. If `tools` is omitted, use Pi's built-ins, adding `task` only for `allowNestedSubagents: true`. `maxSubagentDepth: 0` always removes `task`.
  - `extensions` gives `mcp: none`, because Pi gets MCP through an extension.

### 4.4 Reporting

Add to `syncer.Report`:

```go
type AgentRename struct {
    Target      string `json:"target"`
    SourceName  string `json:"source_name"`
    Name        string `json:"name"`
    Reason      string `json:"reason"` // native_agent | reserved_name | original_name
    Destination string `json:"destination"`
}
AgentRenames []AgentRename `json:"agent_renames,omitempty"`
```

Text: ``omp has its own `reviewer`; yours is `reviewer-custom` there.`` For reserved names: ``omp reserves `main`; yours is `main-custom` there.`` Show it whenever there are changes or conflicts, and with `--verbose` on clean runs. JSON always includes it. Show `original_name` entries only with `--verbose`.

## 5. Assumptions

| Assumption | Evidence | Check |
| --- | --- | --- |
| Bundled names are the five listed | `task/agents.ts` at `ae1a7b8` | Recheck the list when testing a newer omp |
| Item-level symlinks in a temporary agent directory list normally | Native test on 19.8.12 | Opt-in probe test |
| omp behaves the same on Linux and Windows | Source only | Not claimed; docs say macOS only |
| Source restriction fields mean what 4.3 says | Upstream docs read 2026-12-30: [OpenCode](https://opencode.ai/docs/permissions/), [pi-subagents](https://github.com/nicobailon/pi-subagents/blob/main/docs/agents.md), [Codex](https://learn.chatgpt.com/docs/agent-configuration/subagents), [Cursor](https://docs.grok.com/build/agents-window/subagents), [Gemini](https://geminicli.com/docs/core/subagents/), [Copilot](https://docs.github.com/en/copilot/reference/custom-agents-configuration), [Devin](https://docs.devin.ai/cli/subagents.md) | Unknown forms fail closed. Codex now ignores `sandbox_mode` in agent files; hs treats it as the author's intent |
| `~/.local/bin/omp` is a regular file | Installer behaviour | Handoff test uses a regular fixture |

## 6. Implementation steps

### Step 1: Naming package

- Create `internal/agentname/agentname.go` and `agentname_test.go` as in 4.1.
- `Mentions` is deliberately narrow because `task` and `main` are ordinary words. Match only `@name`, a name that is the entire content of backticks or quotes, and `name agent` or `name subagent`. Hyphens count as word characters, so `reviewer-custom` does not match `reviewer`.
- Test all seven names, shuffled input, existing `-custom` and `-custom-2`, `Keep`, `Original`, `Occupied`, unknown targets and mention boundaries.

### Step 2: Register the harness

Add `omp` last in every ordered list so existing JSON order and test indexes hold.

| File | Change |
| --- | --- |
| `internal/state/manifest.go` | `knownSource` |
| `internal/syncer/assist.go` | `assistHarnesses` |
| `internal/inspection/multi_target.go` | `Renderer` |
| `internal/inspection/layout.go` | `omp` warning: settings such as `skills.enabled`, `skills.ignoredSkills` and `task.disabledAgents` can hide synced items. Layout is the default |
| `internal/mdsource/render_targets.go` | `SupportedRenderTarget` |
| `internal/opencode/render_preview.go` | `supportedRenderTarget`, `renderWarnings` |
| `internal/native/inventory.go` | `case "omp"` with `RequireAgentName` and an unverified-recognition warning |
| `internal/cli/picker.go` | `displayNames["omp"] = "Oh My Pi (omp)"` (also enables `skill install`, `harness set` and incidents) |
| `internal/cli/assist_menu.go` | `assistantNames` |
| `internal/cli/detect_overrides.go`, `detect_roots.go` | Accept `omp`; candidate roots and note |
| `internal/cli/inventory.go` | Add to the native source case |
| `internal/cli/doctor.go` | `nativeEvidence` step |
| `internal/handoff/capability.go` | `canonicalHarness` (`omp`, `oh-my-pi`), `launcherName` |
| `internal/handoff/alias_unix.go` | Add to the plain-launcher case in `trustedTerminal` |
| `internal/handoff/trust_windows.go` | For `omp.exe`, also try `%LOCALAPPDATA%\omp\omp.exe`; existing trust checks still apply |

No change: `detect_package.go` (npm metadata is not evidence for the standalone binary), `detect_desktop.go`, `internal/legacy`, `internal/bootstrap`, the Pi-specific planner, and help text, which uses `HARNESS`. Homebrew and mise launchers that are symlinks fall back to manual paste.

### Step 3: Resolve the omp root

Create `internal/cli/omp_root.go` with one resolver returning directory, origin and error. Use it from both `resolveNativeRoot` and `discover`.

1. An explicit root wins.
2. Config directory is `PI_CONFIG_DIR` or `.omp`, joined under home as omp does. Reject values with a Windows volume name.
3. If `OMP_PROFILE` is *defined* (`os.LookupEnv`), use it even when empty; otherwise use `PI_PROFILE`. Trim; empty or `default` selects the default profile.
4. Validate a named profile: `^[a-z0-9][a-z0-9._-]{0,63}$`, no trailing dot, no Windows reserved device name with or without extension. Invalid is an error on every OS.
5. A named profile gives `<home>/<config>/profiles/<name>/agent` and ignores `PI_CODING_AGENT_DIR`.
6. Otherwise use a non-empty `PI_CODING_AGENT_DIR`. Relative is an error. Ignore it when it exactly equals the directory derived from a valid `PI_PROFILE`; an invalid `PI_PROFILE` is ignored here.
7. Otherwise use `<home>/<config>/agent`.

In `discover` (`detect.go`):

- Set the Devin directory by variable before building `items`, removing `items[7]`. Append omp.
- Origins use the existing `environment candidate: …` and `invalid environment override: …` forms. This keeps `selectTargets` refusing an explicitly selected invalid root, and skipping it in automatic mode.
- If the root came from `PI_CODING_AGENT_DIR`, that existing folder is not evidence of omp, since Pi shares it. Only an `omp` launcher counts. This avoids a new "skipped omp" note for Pi-only users.

`.env` check, one small function in the same file:

- Run it only when the default profile applies and `PI_CODING_AGENT_DIR` is empty. Check `~/.env`, `<config root>/.env` and `<agentDir>/.env`.
- Read with `securefs.OpenParentNoFollow` and `ReadRegular`, 64 KiB limit. Look only for an assignment to `PI_CODING_AGENT_DIR` or `OMP_CODING_AGENT_DIR` (omp mirrors `OMP_*` to `PI_*`). Do not parse, keep or print the value.
- Warn with the file path: omp may use a different folder. If a present file cannot be read safely, say it could not be checked.
- Carry messages in a new `root_warnings,omitempty` field on `detection`, shown by verbose `detect`, sync warnings and `doctor`.

### Step 4: Render omp agents

**Shared model.** In `internal/model/render.go`, add `SourceName string` with JSON `source_name,omitempty`, set only when it differs from `Name`.

**OpenCode sources** (`internal/opencode`):

- Add a `map[string]agentname.Hints` parameter, keyed by renderer, to `InspectFiltered`. `InspectRenderedMany` passes nil. Call `Assign` once per target, with skipped inline names in `Occupied`.
- `relationships` still validates source names. Pass the assigned names to `rewriteReferences`, delegation guidance and frontmatter. Match on the source name and print the assigned one. Keep the marker's `source=` path unchanged.
- Put the resolver from 4.3 in a new `omp_permissions.go`. `adapter_render.go` calls it only for omp. omp guidance says to use the `task` tool with the listed names, and only when `task` is emitted.

**Markdown sources** (`internal/mdsource`):

- Add `RenderNamedTarget(inventory, RenderOptions{SourceID, Label, Target, Hints})`. Keep `RenderTarget` and `RenderOpenCode` as wrappers. File names of skipped agents go in `Occupied`.
- Do not rewrite prose.

**Reference warnings, both renderers.** After any rewriting, check description and body for remaining mentions of each changed name except the agent's own. Emit one warning per agent naming the agent, the mentioned name and its new name. Skill bodies are linked unchanged and not scanned; document this.

**Access policy.** Create `internal/mdsource/omp_policy.go` with one small result type (tools, whether restricted, spawns, no-MCP, warnings) and one frontmatter writer. The OpenCode resolver returns the same type. Put the Claude, Pi and fail-closed rules from 4.3 in `omp_sources.go`, chosen by `SourceID`. Pass assigned names in, so `spawns` always uses renamed agents. Do not also warn "not translated" for a field that was translated.

Tests: a new `omp_render_test.go` in each package.

- Renamed frontmatter, references, guidance and `spawns`; code spans left alone but warned; self mentions.
- OpenCode: the three inputs in 4.3; `*` in each field; string `permission`; pattern maps; `ask`; specific over global; conflicting fields; V2 rule order; unknown denied key; denied `task` with delegates.
- Claude: each mapping, scoped agents (known, renamed, unknown), scoped Bash, `disallowedTools` with and without `tools`, MCP allow and deny, null, `*`, empty and malformed.
- Other sources: every row and value in the table, Pi's field combinations, and no restriction field.
- `mcp: none` present or absent in every case; `spawns: []` never emitted; URL warning only for an explicit web denial, once.
- Existing golden and parity tests pass unmodified, and other targets render byte-for-byte as before.

### Step 5: Connect names to ownership

- `internal/state/manifest.go`: add `OriginalName string` with JSON `original_name,omitempty` to `ImportRecord`. If present it must be a portable name and differ from `Name`.
- `internal/syncer/import.go`: extract the matching in `fromOrigin` into `PreservedOrigins(records, source, target, kind) map[string]bool`, shared with the CLI. Keep the root comparison.
- New `internal/cli/name_hints.go`: read the saved manifest only when omp is the source or a target. Build `Keep` from `PreservedOrigins(..., "file")`, and `Original` from receipts whose `Into` is the source. Call it in `inspectSelected`, which also covers revalidation. If the manifest changes in between, the existing revalidation comparison rejects the write.
- `internal/syncer/targets.go`: call `fromOrigin` with `SourceName` when set, otherwise `Name`. Record `AgentRenames` for items that are kept in the plan, and remember destination → source name for import receipts.
- `importGroup`: set `OriginalName` when the name changed. Refuse if an existing receipt has a different original, so two imports never swap content in an authored file.
- `internal/cli/import.go`: compare **rendered** names with `dest.Agents` and receipts. Fall back to source names when there is no rendering, as with unprepared Pi agents.
- `internal/syncer/plan.go`: sort `AgentRenames` by target, then source name.

### Step 6: Shared Pi and omp roots

- Add `SharedRoots(a, b)` to `internal/inspection`, using `plan.CheckOverlaps` so nesting, aliases and case are handled. If a path cannot be resolved, treat it as shared.
- **Automatic selection:** in `selectTargets`, when no targets were named, drop omp if it shares a root with a selected Pi target or a Pi source (using `--source-root` when given). Continue with the rest. Warn: `Skipped Oh My Pi: it shares DIR with Pi. Give omp its own folder with OMP_PROFILE, or sync only omp with --target omp.` For a Pi source, omit the last suggestion. Bare `hs`, status, diff, doctor and watch all use this path.
- `pinWatch` currently discards selection warnings and pins the targets. Keep the warnings and add them to the first watch report.
- **Explicit omp target, or omp as the source:** refuse. Check in `syncer.prepare` before the general overlap check, and in `inspection.Inspect`. Message: `Pi and Oh My Pi both use DIR. Select only one, or give omp its own folder with OMP_PROFILE.` Name both folders if nested.

### Step 7: Output, diff and doctor

- `summary.go`: print renames from `output.changes`, which already serves sync, preview, confirmation, `--resolve`, diff and doctor. Shorten the omp settings warning in `notes`.
- `diff.go`: `--agent reviewer` must also match through `AgentRenames.Destination`. For stale files, which have no rename entry, use `agentname.Source` when the file is in that target's agents folder. Matching by actual file name still works.
- `internal/syncer/targets.go`: for a stale omp agent that has a renamed form or a native name, and no prune, add a warning: `omp still loads NAME until you run hs --prune.` This also covers a file left behind when omp later adds an agent of that name.
- `diagnostics.go`: `validate` adds an `info` finding with code `renamed_agent`. It must not fail `--strict`. Reference and tool warnings remain portability warnings. Keep the file under 400 lines.
- `native_probe.go`: move only the executable checks from `probeClaude` into a shared helper, with unchanged messages. Put `probeOmp` in a new `native_probe_omp.go`.
- Add `doctor --omp-sha256 SHA256`, valid only with `--deep`, and its label in `output.go`.

`probeOmp(root, expected)`:

1. Verify the executable. The existing 512 MiB limit covers the ~362 MB binary.
2. Create a private temporary home. Link each valid skill folder and agent file from `root` into its `.omp/agent`. Remove the temporary home afterwards without following links.
3. Run `omp skill list --json`, then `omp render-system --tool task`, in that home. Give each a 20-second timeout and the existing 256 KiB output cap. Pass only home, temp, `SystemRoot`, `OMP_PROFILE=`, `NO_COLOR` and `CI`. No credentials, XDG paths or user `.env`.
4. Parse skill names from JSON and agents from lines starting ``- `name` ``. Return only names that were linked.
5. Report it as "files load in an isolated omp profile". It does not reflect the user's omp settings or prove execution.

The existing permission check rejects executables on Windows, so the probe stays unavailable there, as for Claude Code.

### Step 8: Tests for the whole flow

Use temporary homes, explicit roots and mock launchers only. Start CLI test names with `TestSyncOmp`, `TestDoctorOmp` or `TestDiffOmp`, so the existing CI filter runs them on all three systems.

Update fixtures:

- `syntheticHome`: set `PI_CODING_AGENT_DIR`, `OMP_PROFILE`, `PI_PROFILE` and `PI_CONFIG_DIR` to empty. Pi still resolves to the same default folder. Clear the same omp variables in the detection tests and `sync_matches_unix_test.go`.
- `sync_directions_test.go`: nine harnesses, 16 operations (three assertions). `directions_unix_test.go`: nine harnesses.
- `detect_test.go` and `diagnostics_test.go`: harness count 9.
- Add omp to the harness lists in `sync_test.go` (`TestSyncParallelAndForeign`, 16 completed), `native_source_test.go`, `target_native_unix_test.go`, `render_targets_test.go`, `adapter_candidates_test.go`, `capability_test.go`, `detect_roots_test.go`, `detect_overrides_test.go` and `native/inventory_test.go`.

New files:

| File | Coverage |
| --- | --- |
| `internal/cli/omp_root_test.go` | Every rule in step 3; `.env` in each location, symlink, oversized; a sentinel value never appears in any output |
| `internal/cli/omp_sync_test.go` | All seven names; repeat sync clean; edit, stale with the "still loads" warning, prune; adding and removing the user's own `reviewer-custom`; unowned conflict; JSON and text; `diff --agent`; other targets keep `reviewer` |
| `internal/cli/omp_import_test.go` | Every row of 4.2; repeat and changed imports; changed original refused |
| `internal/cli/omp_overlap_test.go` | Same, nested and symlinked roots; both explicit; omp source; Pi source; automatic sync, status and watch skip omp, warn and still update the other targets |
| `internal/cli/native_probe_omp_test.go` | Parsers; Unix mock launcher for environment, digest mismatch, timeout and output cap; user root unchanged; opt-in `TestDoctorOmpNativeRecognition` using `HS_TEST_OMP_SHA256`, expecting `reviewer-custom` and skill `example` |

Also test `original_name` validation in `internal/state/manifest_test.go`.

### Step 9: Documentation

- `README.md`: supported list, Assist launcher list, root table, short text on renaming, shared roots, access rules and settings, and `--omp-sha256`. Do not touch line 1.
- `skills/harness-sync/SKILL.md`: `agent_renames`, and never rename or delete the omp file by hand. `references/commands.md`: one omp preview example.
- `docs/agent-usage.md`: one sentence pointing to `agent_renames`.
- `docs/plan/harness-sync-v1-capability-matrix.md`: omp rows, sources, tested version, "nine", and the opt-in probe command.
- `docs/plan/implementation-status.md`: 72 directed pairs across nine harnesses, and what was tested natively.
- `docs/CHANGELOG.md`: a new `## Unreleased` section in the existing style. Suggested lead: **Use your skills and subagents in Oh My Pi.** Then: omp's own agents stay available and yours are added alongside with a `-custom` name. Leave the v0.1.0 "Eight Coding Tools" heading as history.
- `.github/workflows/native-sync.yml`: add `./internal/agentname` to the vet and test lines. Follow-up, not in this plan: add `mdsource`, `opencode` and other packages once confirmed on Windows.
- `justfile`: no new recipe; existing ones forward arguments.

State these limits: omp's `read` can open URLs even for an agent denied web access; omp extension and custom tools are not limited per agent; `task.agentMcp` overrides a synced agent's `mcp`; sources whose restrictions cannot be mapped get no tools in omp until the user adjusts them; delegation from a subagent needs a higher `task.maxRecursionDepth`; skill text that mentions a renamed agent is not rewritten; project `.env` files can change omp's folder; omp also reads shared folders such as `~/.agents/skills`, where a same-name skill with different content appears under a prefixed name; the `omp` launcher being on `PATH` makes it an automatic target.

## 7. Validation

Before editing, record a baseline with the test commands below.

Run the format and line checks first, listing every Go file touched:

```sh
just format-check <edited Go files>
just lines <edited Go files>
```

These groups are independent and can run in parallel:

```sh
# A: naming and rendering
just lint ./internal/agentname ./internal/model ./internal/mdsource ./internal/opencode ./internal/native
just test ./internal/agentname ./internal/mdsource ./internal/opencode ./internal/native

# B: state, planning and ownership
just lint ./internal/state ./internal/inspection ./internal/plan ./internal/syncer
just test ./internal/state ./internal/inspection ./internal/plan ./internal/syncer

# C: launcher handoff
just lint ./internal/handoff
just test ./internal/handoff

# D: CLI and embedded skill
just lint ./internal/cli ./cmd/hs ./cmd/harness-sync ./skills/harness-sync
just test ./internal/cli ./cmd/hs

# E and F: other systems
just cross-vet windows amd64 ./internal/agentname ./internal/mdsource ./internal/opencode ./internal/native ./internal/state ./internal/inspection ./internal/syncer ./internal/handoff ./internal/cli ./cmd/hs
just cross-vet linux amd64 ./internal/agentname ./internal/mdsource ./internal/opencode ./internal/native ./internal/state ./internal/inspection ./internal/syncer ./internal/handoff ./internal/cli ./cmd/hs
```

Finally, with an independently trusted digest and only on a machine where running omp is approved:

```sh
HS_TEST_OMP_SHA256=<digest> just test-native ./internal/cli -run '^TestDoctorOmpNativeRecognition$'
```

Never run `just sync`, or any other writing command, against the real home as a check. Cross-vet is not native execution. Linux and Windows file behaviour is covered only when CI runs, and native omp recognition there stays unverified. A skipped probe is not a pass.

Completion evidence: test output for each group, a preview showing both rename text and JSON from a temporary home, a clean second sync, and `git diff README.md` still containing the user's line-1 edit.

## 8. Risks and rollout

| Risk | Mitigation |
| --- | --- |
| omp adds a bundled agent later | One-line table change. The next sync creates the new name and leaves the old file stale, and the "still loads" warning says it overrides omp's agent until `hs --prune` |
| An installed omp becomes an automatic target after upgrading | Existing behaviour for new harnesses; call it out in the changelog and suggest `hs --dry-run` |
| Pi and omp share `PI_CODING_AGENT_DIR` | Automatic sync skips omp and continues, so existing Pi users are not blocked. Explicit use is refused |
| Access is narrower than the original, sometimes no tools (`ask`, pattern rules, Gemini or Copilot lists) | Warned per agent; the source stays unchanged |
| An agent denied web access can still open URLs through `read` | Warned and documented; `fetch.enabled: false` is the user's global switch |
| First Assist check hashes a large binary | Existing per-process cache; no change |

**Older `hs` versions.** A state folder with omp only as a target remains readable, because ownership entries contain paths, not harness names. If omp is the saved default, the last source or part of an import receipt, older versions stop with an invalid-state error. They do not overwrite state. An Assist preference or report naming omp is also rejected by older versions. Document: keep using the newer version, or change the default and run a sync with it before downgrading. Import receipts naming omp still need the newer version. Never edit the manifest by hand.

**Rollback.** Reverting the code leaves omp files in place. Preview `hs rollback --dry-run` with the new version before reverting if they should be removed.

## 9. Plan validity

Valid for commit `412f40b` with the `README.md` edit noted above, and omp behaviour at `ae1a7b8` / 19.8.12. Recheck if any file in step 2 changes, `ImportRecord` or `RenderedAgent` changes, or omp changes its bundled agents, directory rules, `tools`, `spawns` or `mcp` parsing, or the two listing commands.

## 10. Handoff notes

**Order:** 1 → 2 and 3 → 4 → 5 → 6 → 7 → 8 → 9. Write each step's focused tests with that step. After step 1, steps 2–3 and the access policy in step 4 can proceed in parallel.

**Do not reopen without new evidence:** separate `omp` ID; user scope only; `-custom` suffix and numbering; omp-only table; skills never renamed; no guessing in Markdown prose; shared roots skipped automatically and refused when explicit; fail-closed access rules; `read` kept with a warning when web is denied; the opt-in probe and passive `.env` check; warnings only for omp settings; no release.

**Easy to get wrong:**

1. `tools` alone does not restrict MCP, and `spawns: []` does not restrict spawning.
2. `ls` and `webfetch` must not restore a denied `read`.
3. `original_name` restores `reviewer` for other harnesses when omp is the source (4.2).
4. The probe uses a temporary profile, because omp writes to its agent folder.

**Blockers:** none.
