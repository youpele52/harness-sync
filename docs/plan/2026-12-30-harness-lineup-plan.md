# Harness lineup: retire Gemini CLI and Cursor, add Antigravity, Muse Code and Grok Build

- **Status:** Draft. The three decisions in section 1 are confirmed; the build itself is not yet approved.
- **Created:** 2026-12-30 00:43 CET
- **Last modified:** 2026-12-30 01:24 CET
- **Project root:** `/Users/youpele/DevWorld/harness-sync`
- **Inspected:** branch `main`, commit `412f40b`, with the omp work implemented but uncommitted and under review (79 changed or new paths at 00:48 CET). File references were checked against that tree.
- **Depends on:** `docs/plan/2026-12-30-omp-support-plan.md`, finished and committed first
- **Review:** one independent review completed; its findings are addressed here. These revisions have had planner self-review only.
- **Related issues:** none

## 1. Confirmed decisions

The user accepted all three recommendations on 2026-12-30.

| # | Question | Recommendation | Needed before |
| --- | --- | --- | --- |
| a | Should renaming also cover built-in names in the six older harnesses that stay (OpenCode, Claude Code, Codex, Pi, Copilot, Devin)? | **Later, as its own change.** Their built-in names have not been researched, and it would rename files existing users already have. | Nothing here |
| b | Should hs send agents with restricted tools to Grok, with a warning? One of Grok's run modes may not enforce the limits. | **Yes.** Every limit hs can write is written, and each such agent gets a warning. The alternative is to skip those agents for Grok. | Phase 2 |
| c | For Muse only, should digits in agent names be spelled out, such as `python3-expert` to `python-three-expert`? | **Yes.** Muse rejects digits, so the agent would otherwise not load. | Phase 4 |

**Already settled by the user's request:**

- `gemini` and `cursor` are removed completely, as source and as target. Old state still loads.
- hs does not write to `~/.cursor` for the Cursor desktop app. Document that desktop users can turn on third-party imports, which makes the app read `~/.grok/agents`.

## 2. Goal and definition of done

1. `antigravity`, `muse` and `grok` work everywhere a harness name is accepted, including Harness Assist and `skill install`.
2. An agent or skill whose name is built into one of these harnesses is written there as `<name>-custom`. Other harnesses keep the original name. Nothing is dropped silently.
3. A renamed skill is an hs-owned copy in which only the folder and the frontmatter `name` differ. It follows source edits, shows drift, prunes, rolls back and is never imported back.
4. Tool, MCP and spawning restrictions are kept or narrowed. Where a harness cannot express or prove a limit, the docs say so.
5. `gemini` and `cursor` are gone from every selectable list. State files that mention them still load without losing data. Using either name gives an error naming the replacement.
6. `hs --prune` also removes unchanged files that hs owns in the old Gemini and Cursor folders. Changed files are listed and kept. Without `--prune`, hs only warns. User files are never touched.
7. `~/.gemini` alone never detects as Antigravity. `agent` and `cursor-agent` alone never detect as Grok.
8. Output for the other existing harnesses is unchanged, and no existing JSON field changes name, type or meaning.

## 3. Evidence

Tested on macOS in throwaway homes with list, inspect, validate, help and version commands only. "Source" is `xai-org/grok-build` at `2bdd1d6`. "Binary" is text embedded in the installed program.

### Antigravity (`agy` 1.6.1)

- Root `~/.gemini/config`, with `skills/` and `agents/`. No environment override is documented. Windows: `%USERPROFILE%\.gemini\config`. [Discovery docs](https://antigravity.google/docs/customization-discovery)
- The CLI also reads `~/.gemini/skills` and `~/.gemini/antigravity-cli/skills`, which **outrank** the root. It also loads `~/.gemini/agents` and `~/.gemini/antigravity-cli/agents` (tested).
- Built-in agents: `research`, `browser`, `image-generator`, `self`. A user file overrides the first three. A user `self` is dropped.
- Built-in skills in the docs: `agy-customizations`, `antigravity-guide`, `migrate-workflows`. The binary contains 11 more names, not confirmed as active skills: `automation`, `conversations`, `mcp-app-development`, `memory`, `migrate-agent-settings`, `permissioned-github`, `plugin`, `run-workflow`, `swarm`, `theme`, `ui-plugin-navigation`.
- Omitted `tools` gives only a **small read-only set**, not everything (binary, Google's own migration guide). That guide maps Claude tools to `read_file`, `edit_file`, `write_file`, `run_command` with `manage_task`, and `search_web`.
- `grep_search`, `find_by_name` and `list_dir` work when listed explicitly (binary release notes). `invoke_subagent` allows delegation.
- `excludeDefaultComponents: true` removes the default tools and default prompt sections. It also removes the automatic `send_message`, leaving only the body and the listed tools. The docs do not say that a `tools` list alone replaces the defaults. A misspelled tool can hang the agent. [Subagent docs](https://antigravity.google/docs/cli/subagents)
- `inheritMcp` is in the release notes but not the docs. A wrongly typed value made the agent disappear, so the field is parsed. Its default, and whether `false` blocks MCP, are unknown.
- `agy agents` omits agents with `mainAgent: false`, so hs leaves that field out.

### Muse Code (`muse` 1.5.4, then 1.5.5 after it updated itself)

- Root `$XDG_CONFIG_HOME/muse` or `~/.config/muse`. It also reads skills from `~/.agents/skills`, `~/.claude/skills` and `$CODEX_HOME/skills`. [Extending](https://dev.meta.ai/docs/muse-code/extending.md)
- Agent names allow **letters and single hyphens only**. The validator rejects `ab-1` with `^[a-z]+(?:-[a-z]+)*$`. This was seen for plugin agents and matches the docs for user agents. [Agents](https://dev.meta.ai/docs/muse-code/agents)
- Any unknown frontmatter key makes a user agent invalid. `description` is limited to 4,096 bytes.
- Omitted `tools` gives all of the lead agent's tools. `tools` and `disallowedTools` can only narrow them. MCP is not mentioned.
- Built-in agents: `general-purpose`, `workflow-subagent`. User files override them.
- The 28 built-in skills are listed in section 4.2. A user skill of the same name is **listed beside** the built-in one. `muse skills inspect doctor` returned the user's.
- Tool names come from the binary only: `read_file`, `search`, `edit_file`, `write_file`, `apply_patch`, `bash`, `shell`, `web_search`, `web_fetch`, `subagent_spawn`, `workflow`.
- The launcher is a Bash script that updates itself and runs `muse-bin-<version>` beside it. It supports macOS and Linux only.

### Grok Build (`grok` 2.0.25)

- Root `$GROK_HOME` or `~/.grok`. When `GROK_HOME` is set, `~/.grok/agents` is still read. It also reads `~/.claude/agents`, and skills from `~/.agents`, `~/.claude` and `~/.cursor`. The first match by name wins, with `~/.grok` first.
- **Built-in agents beat user files** (source, and tested for three names). This contradicts the shipped guide. The source lists 12: `general-purpose`, `explore`, `plan`, `grok-build`, `grok-build-concise`, `grok-build-plan`, `grok-build-plan-no-subagents`, `grok-build-ask-user`, `grok-build-orchestrator`, `codex`, `opencode`, `browser-use`. The shipped guide also names `cursor`. `grok inspect` may list a user file with one of the last nine names, although lookup by name returns the built-in.
- 21 bundled and managed skills (section 4.2). A user skill of the same name overrides them. Skills named `pdf`, `docx`, `xlsx`, `pptx` or `skill-creator` under `~/.claude` are ignored.
- Agent fields are camelCase and unknown keys are ignored, but a bad value makes the whole file fail.
- An omitted **or empty** `tools` gives everything. **One unknown tool name also gives everything.** MCP stays available whatever `tools` says, unless `mcpInheritance: none` is set.
- `disallowedTools` is applied before `tools`. An unknown name there removes nothing.
- An agent file can set `capabilityMode` to `read-only`, `read-write`, `execute` or `all` (source). The shipped guide documents the modes and mentions a "definition default", but does not show this field.
- Listing tools without `Agent` blocks spawning. `Agent(a, b)` limits it.
- Subagents may nest 5 levels on the daemon route and 1 on the shell route. The public source covers the shell route only. **Whether the daemon route applies an agent file's tool list is not confirmed.**
- `~/.local/bin/grok` links to `~/.grok/bin/grok`, then `agent-host`, then `~/.grok/downloads/agent-host-<version>-<platform>`. Running that last file directly still reports itself as `grok`.
- Windows installer path: `%USERPROFILE%\.grok\bin`.

### harness-sync

- Harness names are repeated in about 15 lists. `state.knownSource` validates both old records and new choices, so removing a name there would make old state unreadable.
- Ownership entries store paths, not harness names. Leftovers must therefore be found by folder.
- `batch.copies` maps a destination to a source folder, and `skillcopy.Stage` requires an identical tree. A renamed skill needs one permitted difference.
- Any conflict stops the **whole** run (`run` in `internal/syncer/apply.go`), and `plan.SnapshotSkills` fails on the first bad skill. No skill can fail while the rest sync.
- `BuildIntents` turns a changed stale file into a conflict, so changed leftovers must be filtered out before it runs.
- `load` opens only the **current** source folder. It compares the previous source by recorded path and identity. However, `plan.PreviewSourceTransition` validates the previous source's *name* with `state.ResolveSource`.
- `--import-from NAME --source-root DIR` already works, but the saved default must be a different harness.
- `internal/syncer/apply.go` is exactly 400 lines. New code goes in new files.

## 4. Design

### 4.1 Names

| ID | Display name | Aliases for Assist | Launcher |
| --- | --- | --- | --- |
| `antigravity` | Antigravity | `agy` | `agy` |
| `muse` | Muse Code | `muse-code` | `muse` |
| `grok` | Grok Build | `grok-build` | `grok` |

### 4.2 One table of built-in names

Extend `internal/agentname` rather than adding a second package. Key the table by target, then kind (`agent` or `skill`), then name, giving a reason. Existing omp entries move across unchanged.

Reasons: `native_agent`, `reserved_name`, `original_name`, plus new `native_skill` and `unsupported_name`.

| Target | Agents | Skills |
| --- | --- | --- |
| `antigravity` | `research`, `browser`, `image-generator`; `self` is reserved | `agy-customizations`, `antigravity-guide`, `migrate-workflows`. Add the 11 names from the binary only once a listing confirms them |
| `muse` | `general-purpose`, `workflow-subagent` | `3d-asset-generation`, `blender`, `browser-app-delivery`, `browser-game`, `create-plugin`, `create-skill`, `doctor`, `durable-test-collateral`, `game-3d-visuals`, `gamedev`, `git`, `greenfield-project-scaffolding`, `grill`, `import`, `manage-settings`, `migrate`, `plan`, `python-env`, `read-session`, `requirements-clarification`, `resume-claude`, `resume-codex`, `table-fit`, `taste`, `threejs`, `visual-coding`, `web3d`, `workflow-authoring` |
| `grok` | The 12 names in section 3, plus `cursor` | `build-with-ai`, `code-review`, `create-skill`, `create-workflow`, `docx`, `imagine`, `imagine-video`, `learn`, `long-running-background-tasks`, `migrate-workflow`, `pdf`, `pptx`, `resume-claude`, `resume-codex`, `resume-cursor`, `resume-grok`, `skill-design-principles`, `statusline`, `threejs-frame-conventions`, `goal`, `loop` |

Assignment rules stay as in the omp plan, applied separately to agents and skills.

**Muse agent names with digits.** Muse would silently ignore them, so spell each digit as its own word: `python3-expert` becomes `python-three-expert`, and a second collision becomes `reviewer-custom-two`. The reason is `unsupported_name`. Muse skills may contain digits and need no change.

This spelling is one-way. Never turn a file name back into digits. To find the original, look it up in the rename record: the current assignments, or the import receipt's `original_name`. `Source` still reverses `-custom` forms, as for omp.

### 4.3 Renamed skills

- A skill that needs no rename stays a link, or a copy on Windows, as today.
- A renamed skill is always a copy, on every system. Add a rewrite option to `skillcopy` that replaces only the top-level `SKILL.md` bytes while walking. `Stage`, `Digest` and `FileHashes` accept it, so planning, publishing, diffing and drift checks all use the same derived hash.
- Change only the value of the frontmatter `name`, or insert it if missing. Everything else stays byte-for-byte, including line endings and comments. Re-parse the result and require that only `name` differs. If that fails, stop the run with an error naming the file, before anything is written.
- Copies keep existing protections: no symlinks or special files inside, size limits, executable bits kept, atomic publish, backup and rollback. A symlink inside a skill stops the run with today's error naming the file.
- Editing the source makes the copy out of date, so the next sync or watch updates it. Editing the copy gives a conflict, as for any owned copy.
- `fromOrigin`, exclusion checks, `diff --skill` and prune must use the source name, not the folder name. Import receipts use the existing `original_name` for skills too.
- Keep `agent_renames` as it is and add `skill_renames` with the same shape.

**References.** Skill text and agent text are not rewritten for skill names. Warn once per item when text mentions a renamed skill as `/name`, `$name`, a quoted or backticked name, or `name skill`. Also warn if a renamed skill refers to a sibling with `../`.

**Documented limit.** The renamed copy exists under its new name, and hs never writes over a built-in. hs cannot stop a harness from also reading the original in a shared folder. For example, Grok still sees `~/.claude/skills/code-review`, which then replaces Grok's own. When the original exists in a folder that target reads, warn with the path and the harness's own switch:

| Target | Shared folders to check | Switch |
| --- | --- | --- |
| `grok` | `~/.agents/skills`, `~/.claude/skills`, `~/.cursor/skills`, and `~/.grok/skills` when `GROK_HOME` is elsewhere | `GROK_CLAUDE_SKILLS_ENABLED=false` or `GROK_CURSOR_SKILLS_ENABLED=false`; none known for `.agents` |
| `antigravity` | `~/.agents/skills`, `~/.gemini/skills`, `~/.gemini/antigravity-cli/skills` | None known |
| `muse` | `~/.agents/skills`, `~/.claude/skills`, `$CODEX_HOME/skills` | A user setting exists; see Muse's docs |

### 4.4 Access rules

Reuse the omp work. Make its policy type neutral (`AccessPolicy`), keeping the same parsing of OpenCode, Claude, Pi and other sources and the same internal tool names. Each target supplies an encoder and its label for warnings. omp output must stay byte-identical.

| Internal | Antigravity | Muse | Grok |
| --- | --- | --- | --- |
| `read` | `read_file` | `read_file` | `read_file` |
| `grep` | `grep_search` | `search` | `grep` |
| `glob` | `find_by_name` | omit, warn unless `grep` is allowed | `list_dir` |
| `bash` | `run_command`, `manage_task` | `bash`, `shell` | `run_terminal_cmd` |
| `edit` | `edit_file` | `edit_file` | `search_replace` |
| `write` | `write_file` | `write_file` | `write` |
| `web_search` | `search_web` | `web_search` | `web_search` |
| `todo` | omit | omit | `todo_write` |
| `ask` | omit | omit | omit; subagents never get it |
| `task`, any agent | `invoke_subagent` | `subagent_spawn` | `Agent` |
| `task`, named agents | omit and warn | omit and warn | `Agent(a, b)` with assigned names |

"Restricted" means that the source limits tools, spawning or MCP.

| Case | Antigravity | Muse | Grok |
| --- | --- | --- | --- |
| No restriction | `tools` with every mapped tool, because omitting it gives read-only | Omit both fields | Omit all limit fields |
| Restricted | Mapped `tools` plus `send_message`, and `excludeDefaultComponents: true` | Always an explicit `tools`, plus `disallowedTools` for every other known tool | Explicit `tools` from the allow table, `disallowedTools` from the deny table, and `capabilityMode` |
| No tools allowed | `tools: [send_message]`, `excludeDefaultComponents: true` | `tools: []`, plus every known tool denied | `tools: [todo_write]`, everything else denied, `capabilityMode: read-only` |
| MCP denied, in addition | `inheritMcp: false` | Warn: Muse documents no MCP limit | `mcpInheritance: none`, and deny the MCP tools |
| Only MCP denied | "Restricted" row with every mapped tool | "Restricted" row with every tool in the table above | "Restricted" row with every tool in the table above |

**Antigravity.** `excludeDefaultComponents: true` also removes Antigravity's default prompt sections, so restricted agents run on their own text only. Accept and document this. `inheritMcp: false` is the closed choice. It comes from release notes only, so warn that its effect is unproven.

**Grok allow table.** Output may contain only the names in the Grok column above, because one unknown name removes every limit. A test must enforce this.

**Grok deny table.** Kept separately and fuller. Names come from Grok's `14-headless-mode.md`. Unknown names here do no harm. Never deny a name that belongs to an allowed tool.

| Deny when | Names |
| --- | --- |
| `read` is not allowed | `read_file`, `hashline_read`, `read_tool_call` |
| `grep` is not allowed | `grep`, `hashline_grep` |
| `glob` is not allowed | `list_dir` |
| `bash` is not allowed | `run_terminal_cmd`, `run_terminal_command`, `Shell`, `shell_tool_call` |
| `edit` is not allowed | `search_replace`, `hashline_edit`, `StrReplace`, `EditNotebook`, `edit_tool_call` |
| `write` is not allowed | `write` |
| `web_search` is not allowed | `web_search` |
| `todo` is not allowed | `todo_write`, except when it is the placeholder |
| `task` is not allowed | `Agent`, `task`, `spawn_subagent` |
| Neither `bash` nor `task` is allowed | `Await`, `get_task_output`, `wait_tasks`, `kill_task` |
| MCP is denied | `CallMcpTool`, `GetMcpTools`, `FetchMcpResource`, `ListMcpResources`, `search_tool`, `use_tool` |
| Always, for restricted agents | `web_fetch`, `XSearch`, `Delete`, `Execute`, `workflow`, `monitor`, `scheduler_create`, `scheduler_delete`, `scheduler_list`, `lsp`, `ReadLints`, `image_gen`, `image_edit`, `GenerateImage`, `GenerateVideo`, `CreateGoal`, `UpdateGoal`, `CreatePlan`, `SwitchMode`, `enter_plan_mode`, `AskQuestion`, `SendFeedback` |

In Grok's daemon mode, denying `write` or an edit name may remove both. That only narrows access.

**Grok capability mode.** Neither shell nor edits: `read-only`. Edits without shell: `read-write`. Shell without edits: `execute`. Both: omit it. This is a third barrier, confirmed in the source but not in the docs. Use only these exact values, because a bad one makes the file fail.

**Grok warning.** Warn for every restricted agent: `Grok may not enforce this agent's tool limits in one of its run modes.`

**All three:**

- OpenCode agents are always treated as restricted, as for omp. An OpenCode agent allowed to delegate may start any agent there, so `invoke_subagent` and `subagent_spawn` do not widen it. Omit them if the source names a limited set.
- Muse agents contain only `name`, `description`, `tools` and `disallowedTools`. If the description exceeds 4,096 bytes, shorten it at a character boundary and warn.
- omp's URL warning is not used for these targets.

**As sources.** Use the same table in reverse. Unknown tools are dropped with a warning; unknown restriction fields fail closed for omp and the three new targets. Restriction fields: Antigravity `tools`, `excludeDefaultComponents`, `inheritMcp`; Muse `tools`, `disallowedTools`; Grok `tools`, `disallowedTools`, `capabilityMode`, `mcpInheritance`. An Antigravity agent without `tools` is **read-only**, not unrestricted. Antigravity sources may be `<name>.md` or `<name>/agent.md`; if both exist, report a skipped definition. Older targets keep today's behaviour for Markdown sources: limits are not translated, and hs warns for each field.

The Antigravity and Grok parsers must also handle old Gemini and Cursor files (section 4.7). Cursor's `readonly`, unless it is `false`, and any other field that looks like a limit but is not in the lists above, such as `mcpServers`, give no tools and no MCP.

### 4.5 Roots and detection

| Harness | macOS and Linux | Windows | Counts as installed |
| --- | --- | --- | --- |
| `antigravity` | `~/.gemini/config` | `%USERPROFILE%\.gemini\config` | `agy` on `PATH` |
| `muse` | `$XDG_CONFIG_HOME/muse`, else `~/.config/muse` | Unknown; needs an explicit root | `muse` on `PATH` |
| `grok` | `$GROK_HOME`, else `~/.grok` | `$GROK_HOME`, else `%USERPROFILE%\.grok` | `grok` on `PATH` |

- A folder alone never makes a harness an automatic target. Explicit `--target` still works, including for people who only use the Antigravity app.
- Relative `XDG_CONFIG_HOME` or `GROK_HOME` is an error, as for similar variables.
- Never look for `agent` or `cursor-agent`. They may launch Grok, but they do not prove which product is installed.

### 4.6 Launching from Harness Assist

- **Antigravity:** plain launcher rules.
- **Muse:** plain launcher rules; a script is allowed, as npm launchers already are. Document that hs checks the script, not the program it downloads and runs.
- **Grok on Unix:** add a `grok` case to `resolveManagedAlias`. Accept only the exact chain in section 3, checking owner and folder safety at each link. The final file must be directly inside `~/.grok/downloads`, with a name starting `agent-host-` and a valid version. Launch that file. If `GROK_HOME` is set, or the chain differs, fall back to manual paste.
- **Grok on Windows:** add `%USERPROFILE%\.grok\bin` as a candidate and a trusted root for `grok.exe` only.
- `agy` and Muse get no extra Windows paths until their install locations are confirmed.

### 4.7 Retired harnesses

New `internal/state/retired.go` holds the two names and their replacements. Split the current check in two:

- **Known** (active or retired): used when reading manifests, import receipts, preferences, Assist settings, reports and skill registrations.
- **Active**: used for new choices, flags, detection, rendering and writing preferences.

| Old state | Behaviour |
| --- | --- |
| Default source is retired | `source show` displays it with a note. Interactive `hs` opens the source picker. Automation stops with the message below. `source reset` works |
| Last applied source is retired | Normal source change, which already needs confirmation or `--switch-source` |
| Import receipts | Kept unchanged |
| Assist preference | Ignored in favour of the default source, with a note |
| Assist reports | Still listed and readable |
| Rollback of an older run | Works. If it restores retired files, say so |
| `skill install` copy | `skill status` lists it; `skill uninstall --target cursor` still works |

Messages:

- Gemini, phase 3: `Gemini CLI is no longer supported. Use antigravity instead.` Phase 4 changes the ending to `Use antigravity or muse instead.`
- Cursor: `Cursor is no longer supported. Use grok instead.`

Retired names in `--source`, `--target`, `--target-root-for`, `--import-from`, `source set`, `harness set` and `skill install` all give this error.

**Files hs left in the old folders.** Extend `--prune`; add no new command.

- Look at manifest entries directly inside `skills` and `agents` under `~/.cursor` and `${GEMINI_CLI_HOME:-~}/.gemini`, using the same name and suffix rules as `group`. Skip a folder that is also a current target folder.
- Do **not** add these folders to `q.Targets` or `outputs`. `~/.gemini` contains Antigravity's `~/.gemini/config`, so the overlap checks would refuse the run.
- Before planning, compare each entry with `state.MatchesOwned`. **Changed:** leave it out of the plan, keep it on disk and in state, and warn with its path. **Missing:** drop it from state when pruning, as today. **Unchanged:** pass it to `BuildIntents` with nothing wanted and prune on.
- Removals appear in the normal preview under `gemini` or `cursor` and use the existing confirmation, lock, backup, receipt and rollback. Add each observation to `b.observed` so it is checked again under the lock.
- If an old folder is unsafe, such as a symlink, keep everything in it and warn. It must not block the sync.
- Without `--prune`, only warn with the count, folder and `hs --prune`. Do not add these files to `Stale`, or a clean status would become drift. For Antigravity, say that files in `~/.gemini` take priority over the new ones.
- Existing limits stay: `--prune` needs a valid source and at least one target, and is refused with skipped definitions, unverified Pi agents or `--import-from`.
- Folders are left in place. `hs skill uninstall` handles an operating skill there.
- State does not record which harness a **custom** folder belonged to, so hs cannot find those leftovers. Document removing them by hand.

**When the last source was Gemini or Cursor and its folder is gone.** No filesystem check needs relaxing, because hs never opens the previous source folder. One name check does: `PreviewSourceTransition` must accept the *previous* source from the known list, while the *selected* source must be active. The run is then a normal source change, using confirmation or `--switch-source`.

**The user's own old files** stay where they are. Document importing them, with a saved default other than the name used:

```sh
hs --import-from antigravity --source-root ~/.gemini
hs --import-from grok --source-root ~/.cursor
```

Links, managed files and generated files are skipped, as in any import. If the default is an older harness, tool limits are not carried over, as with imports today. The warning must name the lost field so the user can restore it. If the default is `antigravity` or `grok`, import into another default first.

## 5. Scope

**In scope:** everything above, for user-level skills and agents.

**Out of scope:** project folders, plugins, MCP configuration, rules, editing harness settings, new `doctor` probes, detecting the Antigravity desktop app, writing to `~/.cursor`, a cleanup command, finding leftovers in custom folders, built-in names for older harnesses, version bump and release.

**Must not change:** omp behaviour, ownership rules, no-follow reads, lock, backups, recovery, and `format_version`.

## 6. Implementation phases

Each phase can ship alone. Replacements ship together with the removal they replace, so nobody is left without one.

### Step 0: Revalidate (required first)

1. Confirm that the omp work is committed, its checks pass and the worktree is clean. Record the new commit here.
2. Compare names used in this plan with the final code: `agentname`, `OmpPolicy`, `omp_sources.go`, `omp_permissions.go`, `nameHints`, `PreservedOrigins`, `AgentRenames`, `CheckSharedRoots`, `root_warnings`.
3. Search again for `gemini` and `cursor`. Ignore the text cursor in `internal/prompt` and changelog history.
4. Recheck built-in names if installed versions differ from section 3. Use a temporary home and list commands only. For Muse run the `muse-bin-*` file, since the launcher updates itself.

### Phase 1: Shared groundwork (no visible change)

1. Extend `agentname` with kinds, new reasons and skill mention rules. Only omp has entries in this phase.
2. Add the rewrite option in a new `internal/skillcopy/rewrite.go`. Put the frontmatter edit in `internal/markdown`, using its YAML positions.
3. Change `batch.copies` and `Projection.Copies` from a path to a small struct with source folder and new name. Update `targets.go`, `publish.go`, `projection.go` and `diff.go`.
4. Add source-name tracking for skills, `skill_renames`, skill `original_name` receipts and skill entries in `nameHints`. Update `summary.go`, `diagnostics.go` and the stale-file warning.
5. Make the access policy neutral, with omp as its first encoder.
6. Use a test-only table entry to exercise renamed skills. Prove omp and all other output is unchanged.

### Phase 2: Cursor out, Grok in

1. Add `retired.go`, split known from active, and apply the table in 4.7. Files: `state/manifest.go`, `state/preference.go`, `plan/switch_preview.go`, `syncer/assist.go`, `cli/source.go`, `cli/picker.go`, `cli/assist_harness.go`, `cli/target_flags.go`, `cli/detect_overrides.go`, `cli/skill_command.ops.go`.
2. Add `internal/syncer/retired.go` for old folders, called from `prepare` after the target loop and before the registered-skill check. Extend the `--prune` help text.
3. Remove `cursor` from every active list and delete its special cases in `detect.go`, `detect_roots.go`, `detect_desktop.go`, `layout.go`, `render_targets.go`, `render_preview.go`, `native/inventory.go`, `summary.go`, `targets.go`, `diagnostics.go`, `doctor.go`, `assist_menu.go`, `capability.go`, `alias_unix.go`, `mdsource/omp_sources.go`, `inspection/multi_target.go`, `cli/inventory.go`, `cli/native_roots.go` and `cli/detect_environment.go` where they name it. Keep `CURSOR_AGENT` in `assist_incident.go`: it detects that hs runs inside an agent.
4. Add `grok`: the same lists as step 2 of the omp plan, plus root, encoder, source parser (including old Cursor files), deny table, capability mode, launcher rule, shared-folder warning and leftover warning.

### Phase 3: Gemini out, Antigravity in

1. Retire `gemini` in the same files, reusing phase 2. Remove `GEMINI_CLI_HOME` from detection but keep it for `retired.go`. Remove the npm package entry in `detect_package.go`. Keep `GEMINI_CLI` in `assist_incident.go`.
2. Add `antigravity`, including the `<name>/agent.md` source form, old Gemini files and the leftover warning.

### Phase 4: Muse Code

Add `muse`, including digit spelling (decision c), the description limit and the strict key list. Add `muse` to the Gemini message.

### Documentation, in each phase

- `README.md`: supported list, root table, Assist list, examples that use `cursor`, `--prune` for old folders, importing old files, renamed skills and limits. Keep the user's line-1 edit if it is still uncommitted.
- `skills/harness-sync/SKILL.md` and `references/commands.md`: `skill_renames`, the wider `--prune`, never rename outputs by hand.
- `docs/agent-usage.md`, the capability matrix and `implementation-status.md`: new rows, retired rows marked as such, and tested versions. Harness counts, including omp: 9 after phases 2 and 3, 10 after phase 4.
- `docs/CHANGELOG.md`, under `## Unreleased`, leaving older entries as history. Suggested leads: **Use your skills and subagents in Grok Build, Antigravity and Muse Code**, and **Gemini CLI and Cursor are no longer supported**. The second must say that Gemini CLI still works with enterprise licences and paid API keys, that those users can stay on the previous version, how to import old files and prune leftovers, and that the Cursor desktop app needs third-party imports.
- `scripts/test-install.sh`: replace its Cursor fixture with a harness that remains.

State these limits: originals in shared folders remain visible; one Grok run mode may not apply tool limits; restricted Antigravity agents lose its default prompt sections, and its MCP switch is unproven; leftovers in custom folders are not found; Muse has no documented MCP limit, and its tool names are not from its docs; hs has not confirmed that Muse loads user agents; built-in name lists reflect the tested versions.

## 7. Tests

Use temporary homes, explicit roots and mock launchers only. Clear `GROK_HOME`, `XDG_CONFIG_HOME` and `GEMINI_CLI_HOME` in fixtures. Start CLI test names with `TestSync`, `TestDiff`, `TestAssist`, `TestSkill` or `TestHarness` so the current CI filter runs them. Name tests for old folders `TestSyncPruneRetired…`.

| Area | Cases |
| --- | --- |
| Names | Every table entry; agents and skills kept separate; shuffled input; existing `-custom`; digit spelling and its collisions; originals found through the rename record, never from the file name |
| Skill copies | Quoted, missing and commented `name`; CRLF; duplicate or unusual YAML refused; assets and executable bits kept; inner symlink or failed `name` rewrite stops the run, names the file and writes nothing; source edit, local edit, prune, rollback, interrupted run, watch |
| Origins | Import into each new harness with a clash; repeat import; sync back out restores the original name; copies never imported back |
| Access | Each table row for OpenCode, Claude, Pi and fixed sources; no tools; MCP denied; named delegates; only MCP denied; restricted Antigravity has `excludeDefaultComponents` and `send_message`; Grok allow list uses only table names, never overlaps its deny list, has the right capability mode and warns; Muse with MCP denied has explicit `tools`; Muse output uses only four keys; Antigravity source without `tools` is read-only; omp golden output unchanged |
| Detection | `~/.gemini` alone, `~/.gemini/config` alone, `agent` and `cursor-agent` alone: none selected automatically; relative variables; Windows Muse |
| Launchers | Exact Grok chain; altered link, wrong folder, wrong owner, bad version, `GROK_HOME` set; Muse script |
| Old state | A fixture for each row in 4.7; bytes unchanged after read-only commands; every flag gives the replacement message |
| Old folders | Links, copies and agents removed by `--prune`; changed files kept and listed while the sync succeeds; missing and user files; no `--prune` gives a warning and clean status; `~/.gemini/config` untouched; symlinked old folder; dry run; rollback |
| Old source gone | Last source `gemini` or `cursor` with its folder deleted, then a valid source with `--switch-source --prune` |
| Old user files | `--import-from antigravity --source-root ~/.gemini` and `--import-from grok --source-root ~/.cursor`, using temporary homes; managed files skipped; `readonly: true`, `mcpServers` and unknown Gemini tools fail closed for omp and new targets; the lost-field warning for an older default |

Update harness counts and fixtures in the test files that name `gemini` or `cursor`. Keep a few old names on purpose in old-state tests.

## 8. Validation

Run for each phase, listing the Go files touched:

```sh
just format-check <edited Go files>
just lines <edited Go files>
```

These groups are independent and can run in parallel:

```sh
# A: names, copies and rendering
just lint ./internal/agentname ./internal/markdown ./internal/skillcopy ./internal/model ./internal/mdsource ./internal/opencode ./internal/native
just test ./internal/agentname ./internal/markdown ./internal/skillcopy ./internal/mdsource ./internal/opencode ./internal/native

# B: state and ownership
just lint ./internal/state ./internal/inspection ./internal/plan ./internal/syncer
just test ./internal/state ./internal/inspection ./internal/plan ./internal/syncer

# C: launchers
just lint ./internal/handoff
just test ./internal/handoff

# D: CLI
just lint ./internal/cli ./cmd/hs ./cmd/harness-sync ./skills/harness-sync
just test ./internal/cli ./cmd/hs

# E and F: other systems
just cross-vet windows amd64 ./internal/agentname ./internal/markdown ./internal/skillcopy ./internal/mdsource ./internal/opencode ./internal/native ./internal/state ./internal/inspection ./internal/plan ./internal/syncer ./internal/handoff ./internal/cli ./cmd/hs
just cross-vet linux amd64 ./internal/agentname ./internal/markdown ./internal/skillcopy ./internal/mdsource ./internal/opencode ./internal/native ./internal/state ./internal/inspection ./internal/plan ./internal/syncer ./internal/handoff ./internal/cli ./cmd/hs
```

**Manual check, where running these tools is approved.** Sync a fixture into a temporary home, then run each command with only `HOME`, `PATH` and `TERM=dumb` set and a 30-second limit. Delete the home and check that no process remains.

| Harness | Command | Expect |
| --- | --- | --- |
| Grok | `grok inspect --json` | `explore-custom` and `code-review-custom` beside the built-ins |
| Antigravity | `agy agents` | `research-custom` and `self-custom` |
| Muse | `muse-bin-<version> skills list --json` | `doctor-custom` beside `bundled:doctor`; agents cannot be listed |

Never run a writing command against the real home. Cross-vet is not native execution, and listing an agent does not prove its limits apply.

**Completion evidence:** group results, preview text and JSON showing agent and skill renames, a clean second sync, an old-state fixture that loads, and a preview, apply and rollback of `--prune` on old folders.

## 9. Risks and rollback

| Risk | Mitigation |
| --- | --- |
| Grok's daemon route may ignore tool lists | Allow list, fuller deny list and capability mode; a warning on each restricted agent; decision b |
| A Grok tool is renamed, which removes every limit | Strict allow table, separate deny list and capability mode as further barriers, recheck with new versions |
| Grok changes the undocumented `capabilityMode`, so files fail to load | Fixed values only; the manual check with `grok inspect` shows it |
| Antigravity ignores `inheritMcp: false` | Warned and documented as unproven |
| Old Gemini or Cursor files hide or duplicate new ones | Leftover warning and the wider `--prune`; both ship with the replacement |
| A later `--prune` removes old files the user still wanted | Preview, confirmation, backup and rollback; changed files are kept |
| An import into an older default loses a tool limit | A warning names the field; documented |
| Built-in names change | One-line table change; the stale-file warning covers the old output |
| An unconfirmed Antigravity built-in skill turns out to be active | A same-name user skill would clash until the name is added to the table |
| Renamed copies use more disk and cannot contain symlinks | Only clashing skills are copied; the error names the file |
| Muse ignores an agent without saying so | Strict keys and names; documented as unconfirmed |
| Upgrading adds automatic targets | Existing behaviour; call it out and suggest `hs --dry-run` |

**Older versions of hs** cannot read state in which a new harness is the default, last source or part of an import receipt. They stop without overwriting it. Before downgrading, change the default to an older harness and sync once. Never edit state by hand.

**Rollback.** Before reverting code, preview `hs rollback --dry-run` with the new version. A prune can be undone the same way while it is the latest run.

## 10. Still unknown

- Whether Grok's daemon route applies `tools`, `disallowedTools`, `capabilityMode` and `mcpInheritance` from agent files.
- Whether Muse loads user agents as documented, what `tools: []` means there, and how it treats MCP.
- The default and effect of Antigravity's `inheritMcp`, whether its `agents` field limits delegation, and which extra built-in skills are active in the CLI.
- Precedence between `~/.gemini/agents` and `~/.gemini/config/agents`.
- Install locations of `agy` on Linux and Windows, and any Windows support for Muse.
- All behaviour on Linux and Windows.

Only the Grok question needs a user decision (b). For Muse and Antigravity, hs writes the narrowest documented or observed form and warns where a limit is unproven. It cannot promise that the limit is enforced.

## 11. Validity and handoff

Revalidate if the omp work changes after step 0, any file named in section 6 changes, or a harness is updated past the versions in section 3.

**Recommended order:** step 0 → phase 1 → phase 2 → phase 3 → phase 4. After phase 2, phases 3 and 4 are independent apart from shared lists.

**Settled; do not reopen without new evidence:** IDs in 4.1; `-custom` naming; built-in names win and the user's item is renamed only where it clashes; renamed skills are owned copies; text references are warned about, not rewritten; any conflict stops the run; old folders are handled by `--prune`, with no separate command; the two settled points in section 1; fail-closed access; `~/.grok` as the Grok root.

**Easy to get wrong:**

1. In Grok, an empty list or one unknown tool means *all* tools. In Antigravity, no list means *few* tools.
2. Keep `gemini` and `cursor` readable in state while refusing them as choices.
3. Skill ownership checks must use the source name, not the renamed folder.
4. Filter changed leftovers out **before** `BuildIntents`, or they block every sync.
5. Never put old folders in `q.Targets`.
6. `apply.go` is at the line limit.

**Blockers:** the build needs the user's approval. Decisions a, b and c are confirmed.
