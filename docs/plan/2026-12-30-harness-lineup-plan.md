# Harness lineup: retire Gemini CLI and Cursor, add Antigravity, Muse Code and Grok Build

- **Status:** Phases 1, 2, 3 and 4a implemented and reviewed. Phase 4b (Muse agents) waits for live check M to be approved and to pass. No live check has been approved or run.
- **Created:** 2026-12-30 00:43 CET
- **Last modified:** 2026-12-30 11:22 CET
- **Project root:** `/Users/youpele/DevWorld/harness-sync`
- **Inspected:** branch `main`, commit `add0c4c`, clean worktree, nothing pushed. The omp work is commit `7a8ed24`.
- **Depends on:** `docs/plan/2026-12-30-omp-support-plan.md`, committed in `7a8ed24`
- **Review:** two independent reviews completed. The changes made after the second one have had planner self-review only.
- **Related issues:** none

## 1. Confirmed decisions

The user accepted all three recommendations on 2026-12-30.

| # | Question | Recommendation | Needed before |
| --- | --- | --- | --- |
| a | Should renaming also cover built-in names in the six older harnesses that stay (OpenCode, Claude Code, Codex, Pi, Copilot, Devin)? | **Later, as its own change.** Their built-in names have not been researched, and it would rename files existing users already have. | Nothing here |
| b | Should hs send agents with restricted tools to Grok, with a warning? One of Grok's run modes may not enforce the limits. | **Yes.** Every limit hs can write is written, and each such agent gets a warning. The alternative is to skip those agents for Grok. | Phase 2 |
| c | For Muse only, should digits in agent names be spelled out, such as `python3-expert` to `python-three-expert`? | **Yes.** Muse rejects digits, so the agent would otherwise not load. | Phase 4b |

**Already settled by the user's request:**

- `gemini` and `cursor` are removed completely, as source and as target. Old state still loads.
- hs does not write to `~/.cursor` for the Cursor desktop app. Document that desktop users can turn on third-party imports, which makes the app read `~/.grok/agents`.

## 2. Goal and definition of done

1. `antigravity`, `muse` and `grok` work everywhere a harness name is accepted, including Harness Assist and `skill install`. Muse syncs skills first; its agents ship only after live check M passes.
2. An agent or skill whose name is built into one of these harnesses is written there as `<name>-custom`. Other harnesses keep the original name. Nothing is dropped silently.
3. A renamed skill is an hs-owned copy in which only the folder and the frontmatter `name` differ. It follows source edits, shows drift, prunes, rolls back and is never imported back.
4. Tool, MCP and spawning restrictions are kept or narrowed. Where a harness cannot express or prove a limit, the docs say so.
5. `gemini` and `cursor` are gone from every selectable list. State files that mention them still load without losing data. Using either name gives an error naming the replacement.
6. `hs --prune` without `--target` also removes unchanged files that hs owns in the old Gemini and Cursor folders. Changed files are listed and kept. Without `--prune`, hs only warns. User files are never touched.
7. `~/.gemini` alone never detects as Antigravity. `agent` and `cursor-agent` alone never detect as Grok.
8. Output for the other existing harnesses is unchanged, and no existing JSON field changes name, type or meaning.

## 3. Evidence

Tested on macOS in throwaway homes with list, inspect, validate, help and version commands only. No model was called. Each fact is marked by origin:

- **Tested:** seen in one of those commands.
- **Docs:** the vendor's documentation, release notes or bundled guide.
- **Source:** `xai-org/grok-build` at `2bdd1d6`, still the latest public commit. **It is version 1.0.45, from 29 September 2026. The tested program is 2.0.25, which calls itself public version 1.0.116.** Source facts may therefore be out of date, so none is rated above medium unless a test or the bundled 2.0.25 guide agrees.
- **Binary:** text inside the installed program. Weaker than docs.
- **Reports:** users' reproductions in a public issue tracker. Not tested here.

### Antigravity (`agy` 1.6.5; first tests used 1.6.1)

- Root `~/.gemini/config`, with `skills/` and `agents/`. No environment override is documented. Windows: `%USERPROFILE%\.gemini\config`. [Discovery docs](https://antigravity.google/docs/customization-discovery)
- The CLI also reads `~/.gemini/skills` and `~/.gemini/antigravity-cli/skills`, which **outrank** the root. It also loads `~/.gemini/agents` and `~/.gemini/antigravity-cli/agents` (tested).
- Built-in agents: `research`, `browser`, `image-generator`, `self`. A user file overrides the first three. A user `self` is dropped.
- Built-in skills: 1.6.5 unpacks its own skills when it starts (tested). Fourteen have names an hs skill can use; section 4.2 lists them. The others contain underscores, so they cannot clash.
- Omitted `tools` gives only a **small default set**, not everything (binary, Google's own migration guide). That guide maps Claude tools to `read_file`, `edit_file`, `write_file`, `run_command` with `manage_task`, and `search_web`.
- **`grep_search`, `find_by_name` and `list_dir` do nothing**, even when listed. Earlier release notes say they work when listed, but users saw them dropped as "deprecated" from 1.5.6 to 1.5.28 ([#1525](https://github.com/google-antigravity/antigravity-cli/issues/1525), open). The same message is still in 1.6.5 (binary). `read_file` cannot list a folder, so a read-only agent cannot search.
- A `tools` list does replace the default tools, with or without `excludeDefaultComponents: true` (reports for 1.5.10 and 1.5.14, which inspected the tools sent to the model: [#1015](https://github.com/google-antigravity/antigravity-cli/issues/1015), [#1615](https://github.com/google-antigravity/antigravity-cli/issues/1615)). `manage_task` is always added. The option also removes the default prompt sections and the automatic `send_message` ([docs](https://antigravity.google/docs/subagents)). A misspelled tool can hang the agent (docs). There is no working deny list (#1615).
- `inheritMcp: true` or `mcpServers` gives an agent the MCP tools automatically. Never list `call_mcp_tool` or an MCP tool in `tools` (Google collaborator, [#674](https://github.com/google-antigravity/antigravity-cli/issues/674)). That comment, from 23 December 2026, covers only `true`. For `false`, the only evidence is the original reporter's control run on 1.1.6, where the MCP tool was unavailable. The default when the field is omitted is not documented. The field takes only true or false; any other value makes the agent disappear (tested).
- `agents` lists files the agent depends on. It **does not limit** delegation ([docs](https://antigravity.google/docs/subagents)). An agent with `invoke_subagent` sees every available subagent (release notes 1.2.5).
- When two folders hold the same agent name, `agy agents` lists it once without saying which file won (tested). The docs name only `~/.gemini/config/agents`.
- Installers put the program at `~/.local/bin/agy` on [macOS and Linux](https://antigravity.google/cli/install.sh) and `%LOCALAPPDATA%\agy\bin\agy.exe` on [Windows](https://antigravity.google/cli/install.ps1). Alpine Linux is not supported.
- `agy agents` omits agents with `mainAgent: false`, so hs leaves that field out.

### Muse Code (`muse` 1.5.4, then 1.5.5 after it updated itself)

- Root `$XDG_CONFIG_HOME/muse` or `~/.config/muse`. It also reads skills from `~/.agents/skills`, `~/.claude/skills` and `$CODEX_HOME/skills`. [Extending](https://dev.meta.ai/docs/muse-code/extending.md)
- **User agents are documented:** Muse loads `.md` files from `~/.config/muse/agents/`, or `$XDG_CONFIG_HOME/muse/agents/`. No command lists them, so loading is not tested. [Agents](https://dev.meta.ai/docs/muse-code/agents.md)
- Agent names allow **letters and single hyphens only**. The validator rejects `ab-1` with `^[a-z]+(?:-[a-z]+)*$`. This was seen for plugin agents and matches the docs for user agents. [Agents](https://dev.meta.ai/docs/muse-code/agents)
- Accepted keys: `name`, `description`, `model`, `effort`, `tools` and `disallowedTools` (docs). Any other key makes a user agent invalid. `description` is limited to 4,096 bytes. `muse plugins validate` reports unknown keys for plugin agents, but not wrong tool names or an empty list (tested).
- Omitted `tools` gives all of the lead agent's tools. `tools` and `disallowedTools` can only narrow them (docs).
- `tools: []` appears to mean **no tools**: the program has separate `all`, `named` and `empty` modes (binary).
- MCP tools are ordinary tools named `mcp__<server>__<tool>` ([docs](https://meta-models.github.io/muse-code-sdk/1.5/guides/extend/mcp-servers/)). [Release notes](https://dev.meta.ai/docs/muse-code/changelog.md) say that MCP tools granted in an agent file are checked against the available tools. So an explicit `tools` list without MCP names should block MCP. This is inferred.
- Built-in agents: `general-purpose`, `workflow-subagent`. User files override them.
- The 28 built-in skills are listed in section 4.2. A user skill of the same name is **listed beside** the built-in one. `muse skills inspect doctor` returned the user's.
- The docs name `read_file`, `edit_file`, `write_file`, `web_search` and `web_fetch`. The rest come from the binary: `search`, `apply_patch`, `bash`, `bash_input`, `shell`, `powershell`, `powershell_input`, `monitor`, `workflow`, `code_exec`, `code_wait`, `read_skill`, `tool_search`, `image_generation`, `artifact`, `write_todos`, `update_plan`, `read_memory`, `add_memory`, `edit_memory`, `cron_create`, `cron_delete`, `cron_list`, `create_goal`, `update_goal`, `get_goal`, `report_progress`, `send_session_message`, `list_peer_sessions`, `work_list`, `work_stop`, `request_user_input`, `request_user_input_async`, `snooze_reminder`, `nothing_to_do`, `TodoWrite`, and `subagent_` followed by `spawn`, `status`, `send_message`, `wait`, `read_result` or `cancel`.
- **Windows is supported** ([docs](https://dev.meta.ai/docs/muse-code)). The [Windows installer](https://dev.meta.ai/install.ps1) creates `%LOCALAPPDATA%\Programs\muse\muse.cmd`, and that launcher uses `%USERPROFILE%\.config\muse` when `XDG_CONFIG_HOME` is unset. On macOS and Linux the launcher is a Bash script. Both update themselves and run a `muse-bin-<version>` file beside them.

### Grok Build (`grok` 2.0.25)

- Root `$GROK_HOME` or `~/.grok`. When `GROK_HOME` is set, `~/.grok/agents` is still read. It also reads `~/.claude/agents`, and skills from `~/.agents`, `~/.claude` and `~/.cursor`. The first match by name wins, with `~/.grok` first.
- **Built-in agents beat user files** (source, and tested for three names). This contradicts the shipped guide. The source lists 12: `general-purpose`, `explore`, `plan`, `grok-build`, `grok-build-concise`, `grok-build-plan`, `grok-build-plan-no-subagents`, `grok-build-ask-user`, `grok-build-orchestrator`, `codex`, `opencode`, `browser-use`. The shipped guide also names `cursor`. `grok inspect` may list a user file with one of the last nine names, although lookup by name returns the built-in.
- 21 bundled and managed skills (section 4.2). A user skill of the same name overrides them. Skills named `pdf`, `docx`, `xlsx`, `pptx` or `skill-creator` under `~/.claude` are ignored.
- Agent fields are camelCase and unknown keys are ignored, but a bad value makes the whole file fail.
- An omitted **or empty** `tools` gives everything. **One unknown tool name also gives everything.** MCP stays available whatever `tools` says, unless `mcpInheritance: none` is set.
- `disallowedTools` is applied before `tools`. An unknown name there removes nothing. Both are applied after Grok adds its optional tools, so those cannot return (source).
- An agent file can set `capabilityMode` to `read-only`, `read-write`, `execute` or `all` (source). It is a **subagent-only barrier**: the source applies it when spawning a subagent (`handle_request.rs`, lines 778-795), not when the agent runs the main session. Every mode except `all` also removes the MCP helpers `search_tool` and `use_tool`. The guide documents the modes but not this field. `grok inspect --json` accepts `read-only` and drops a file with a wrong value without a warning (tested).
- Listing tools without `Agent` blocks spawning. `Agent(a, b)` limits it.
- Subagents may nest 5 levels on the daemon route and 1 on the shell route (guide).
- **The daemon route is still unproven.** Its code is not public, and the repository has issues turned off. The guide says that a user agent chosen for the main session gets its prompt and hooks there, but not yet its `mcpServers` or `model`, and that an older daemon may run the default agent instead. It does not mention limits in agent files. `grok inspect` does not show them either.
- On that route the `--tools` and `--disallowed-tools` **flags** do work (guide), but `--tools "Agent(name)"` stops with an error. Whether an agent file with `Agent(a, b)` behaves the same is unknown.
- Tool names reveal the route: the daemon shows the model `Read`, `Grep` and `Shell`; the shell route shows `read_file`, `grep` and `run_terminal_command` (guide). The daemon's `Execute` tool can also call MCP tools, so denying the MCP helpers alone is not enough.
- Grok reads `~/.claude/agents` (source). No switch for that is known: `GROK_CLAUDE_AGENTS_ENABLED` controls `CLAUDE.md` files. It does not read `~/.cursor/agents`: `grok inspect` lists none from there, and the guide says `GROK_CURSOR_AGENTS_ENABLED` covers named instruction files. Not checked in a live session.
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
- `mdsource.OmpPolicy` mixes neutral results with omp-only rules (section 4.4). It is built in `omp_policy.go`, `omp_sources.go`, `omp_claude.go`, `omp_hooks.go`, `omp_codex.go`, `omp_pi.go` and `opencode/omp_permissions.go`.
- `nameHints` in `cli/name_hints.go` runs only when omp is involved, and reads only file receipts, not skill copies.
- `target()` in `internal/syncer/targets.go` fails with "incomplete rendered agents" unless every source agent was rendered.
- `q.Issues` (skipped source definitions) blocks `--prune` and protects old copies, but `watch` and `--import-from` also stop on it.
- State records no harness for an owned file. Generated agent files name their target in the `harness-sync:managed` marker; skill links do not.
- On Windows, `handoff` launches only `.exe` files.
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
| `antigravity` | `research`, `browser`, `image-generator`; `self` is reserved | `agy-customizations`, `antigravity-guide`, `automation`, `conversations`, `mcp-app-development`, `memory`, `migrate-agent-settings`, `migrate-workflows`, `permissioned-github`, `plugin`, `run-workflow`, `swarm`, `theme`, `ui-plugin-navigation` |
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

Reuse the omp work, but separate its two parts. omp output and warnings must stay byte-identical.

**Shared, for every target.** These rules describe what the source allows, so they apply unchanged:

- OpenCode's layers, where the agent's rules apply on top of `opencode.json`, including key order and the `external_directory` rule.
- Claude Code's tool lists, `permissionMode` and `PreToolUse` hooks. The hooks do not run in the new harnesses either, so the tools they check are removed.
- Codex's sandbox, permission, approval, web search, feature, MCP, app and agent limits.
- Pi, Copilot and Devin limits.

**Specific to each target.** Move these out of the parsers into a small target description:

- The harness name in warnings. The omp code writes "omp" directly in all these files. `cli/summary.go` also groups access warnings only when the target is `omp`.
- The tool names and the output format.
- What omp's `read` stands in for. Only in omp does `read` cover Claude's `WebFetch`, `LS`, `NotebookRead` and `Skill`, OpenCode's `webfetch` and `list`, and Pi's `ls`. For the new targets, `read` covers none of them: drop each with a warning.
- omp's URL warning (`OmpURLWarning`).
- omp's `task.maxRecursionDepth` warning. For the new targets, say that the depth limit is not carried over.

**Web fetch needs its own result.** Today a Claude `PreToolUse` hook on `WebFetch` alone sets only `webDenied`. `Restricted` stays false, so a new target would give that agent everything, including web fetch. Add a neutral `FetchDenied` result, set wherever the code sets `webDenied` or finds a fetch denial, whether or not `read` is allowed. omp keeps using it only for its URL warning. For the new targets, `FetchDenied` makes the agent restricted, with a warning.

| Source | Ways to deny web fetch | Restricted today? |
| --- | --- | --- |
| Claude Code | `PreToolUse` matcher `WebFetch`, or a pattern such as `^WebFetch$` | **No.** This is the gap |
| Claude Code | A matcher for `WebFetch` and MCP tools only | **No**; only MCP is denied |
| Claude Code | `disallowedTools` with `WebFetch`, `WebFetch(...)`, a matching wildcard, or `WebSearch` | Yes, but the fetch denial is not passed on |
| OpenCode | `webfetch` denied, set to ask, or limited by a pattern in `permission` or `permissions`; `tools: {webfetch: false}`; each at agent level or in `opencode.json` | Yes, always |
| Codex | `web_search` other than live, `tools.web_search` off or limited, or a web search feature turned off | Yes |
| Pi | `excludeTools` with `web_search`, `fetch_content`, `web_fetch` or `webfetch` | Yes |
| Copilot, Devin, old Cursor and Gemini files | No fetch-only setting is read; any tool limit fails closed | Yes |

**Trap:** a policy can deny MCP while `Restricted` is false and `Tools` is empty. For the new targets this means "every tool, no MCP", never "no tools". Expand it before encoding.

Call sites that name omp: `mdsource/render.go`, `opencode/adapter_render.go` (policy, delegation text and output), `opencode/render_preview.go`, `cli/name_hints.go`, `cli/summary.go` and `syncer/targets.go`.

| Internal | Antigravity | Muse | Grok |
| --- | --- | --- | --- |
| `read` | `read_file` | `read_file` | `read_file` |
| `grep` | omit, warn unless `bash` is allowed | `search` | `grep` |
| `glob` | omit, warn unless `bash` is allowed | omit, warn unless `grep` is allowed | `list_dir` |
| `bash` | `run_command`, `manage_task` | `bash`, `bash_input`; on Windows `powershell`, `powershell_input` | `run_terminal_cmd` |
| `edit` | `edit_file` | `edit_file` | `search_replace` |
| `write` | `write_file` | `write_file` | `write` |
| `web_search` | `search_web` | `web_search` | `web_search` |
| `todo` | omit | omit | `todo_write` |
| `ask` | omit | omit | omit; subagents never get it |
| `task`, any agent | `invoke_subagent` | `subagent_spawn` | `Agent` |
| `task`, named agents | omit and warn | omit and warn | `Agent(a, b)` with assigned names |

"Restricted" means that the source limits tools, web fetch, spawning or MCP.

| Case | Antigravity | Muse | Grok |
| --- | --- | --- | --- |
| No restriction | `tools` with every mapped tool, because omitting it gives few. Always `inheritMcp: true` | Omit both fields | Omit all limit fields |
| Restricted, MCP allowed | Mapped `tools` plus `send_message`, `excludeDefaultComponents: true`, `inheritMcp: true` | Always an explicit `tools`, plus `disallowedTools` for every other known tool. MCP is lost; warn | Explicit `tools` from the allow table, `disallowedTools` from the deny table. **No `capabilityMode`**, because it would remove MCP |
| No tools allowed | `tools: [send_message]`, `excludeDefaultComponents: true` | `tools: []`, plus every known tool denied | `tools: [todo_write]`, everything else denied, `capabilityMode: read-only` |
| MCP denied, in addition | `inheritMcp: false` instead | Nothing more: the explicit list has no MCP names | `mcpInheritance: none`, `capabilityMode`, and deny the MCP tools |
| Only MCP denied | "Restricted" row with every mapped tool | "Restricted" row with every tool in the table above | "Restricted" row with every tool in the table above |
| Only web fetch denied | Same, with `inheritMcp: true` | Same; MCP is lost, so warn | Same, with MCP kept |

**Antigravity.**

- Always write `inheritMcp`, because its default is unknown. Never write MCP names in `tools`.
- `excludeDefaultComponents: true` also removes the default prompt sections, so restricted agents run on their own text only. Reports suggest that `tools` alone is enough. Keep the option until live check A confirms that, then drop it.
- An agent that may search but not run commands loses search. Never add `run_command` to make up for it. Warn: `Antigravity has no search tool for agents without command access.`
- `manage_task` is always present. It can list and stop the agent's own background tasks. Document it.
- Warn that MCP limits are based on one user report. Live check A can remove this warning.

**Muse.** Never list a name that is not in section 3. An unknown name may make the agent unusable. MCP tools cannot be listed in general, because their names depend on the user's servers. So an agent with a tool limit has no MCP tools in Muse.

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

**Grok capability mode.** Write it only when MCP is denied. Neither shell nor edits: `read-only`. Edits without shell: `read-write`. Shell without edits: `execute`. Both: omit it. It is an extra barrier for subagents only; when the agent runs the main session, only the two tool lists apply. Use only these exact values, because a bad one makes the file fail.

**Grok warning.** Warn for every restricted agent: `Grok may not enforce this agent's tool limits in one of its run modes.`

**All three:**

- OpenCode agents are always treated as restricted, and the committed code always gives named delegates. Antigravity and Muse cannot limit delegation to names, so OpenCode agents never get `invoke_subagent` or `subagent_spawn`. Warn with the names.
- Muse agents contain only `name`, `description`, `tools` and `disallowedTools`. If the description exceeds 4,096 bytes, shorten it at a character boundary and warn.
- An agent that hs skips for a target must also be unknown to the other agents there, so no `Agent(a, b)` list names it.

**As sources.** Use the same table in reverse. Unknown tools are dropped with a warning; unknown restriction fields fail closed for omp and the three new targets. Dropped tools can only narrow access. Restriction fields: Antigravity `tools`, `excludeDefaultComponents`, `inheritMcp`; Muse `tools`, `disallowedTools`; Grok `tools`, `disallowedTools`, `capabilityMode`, `mcpInheritance`. An Antigravity agent without `tools` is **read-only**, not unrestricted. Antigravity sources may be `<name>.md` or `<name>/agent.md`; if both exist, report a skipped definition. Older targets keep today's behaviour for Markdown sources: limits are not translated, and hs warns for each field.

The Antigravity and Grok parsers must also handle old Gemini and Cursor files (section 4.7). Move the committed `gemini` and `cursor` rules in `fixedOmpPolicy` there instead of deleting them. `readonly: true` keeps its committed meaning: reading and searching only, no MCP. `readonly: false` sets no limit. Any other value gives no tools and no MCP, as does any other field that looks like a limit, such as `mcpServers`.

### 4.5 Roots and detection

| Harness | macOS and Linux | Windows | Counts as installed |
| --- | --- | --- | --- |
| `antigravity` | `~/.gemini/config` | `%USERPROFILE%\.gemini\config` | `agy` on `PATH` |
| `muse` | `$XDG_CONFIG_HOME/muse`, else `~/.config/muse` | `$XDG_CONFIG_HOME\muse`, else `%USERPROFILE%\.config\muse` | `muse` on `PATH`, including `muse.cmd` on Windows |
| `grok` | `$GROK_HOME`, else `~/.grok` | `$GROK_HOME`, else `%USERPROFILE%\.grok` | `grok` on `PATH` |

- A folder alone never makes a harness an automatic target. Explicit `--target` still works, including for people who only use the Antigravity app.
- Relative `XDG_CONFIG_HOME` or `GROK_HOME` is an error, as for similar variables.
- Never look for `agent` or `cursor-agent`. They may launch Grok, but they do not prove which product is installed.

### 4.6 Launching from Harness Assist

- **Antigravity:** plain launcher rules. On Windows, add `%LOCALAPPDATA%\agy\bin` as a candidate for `agy.exe` only.
- **Muse on macOS and Linux:** plain launcher rules; a script is allowed, as npm launchers already are. Document that hs checks the script, not the program it downloads and runs.
- **Muse on Windows:** manual paste. Its launcher is a `.cmd` file, and hs launches only `.exe` files there. Do not relax that rule.
- **Grok on Unix:** add a `grok` case to `resolveManagedAlias`. Accept only the exact chain in section 3, checking owner and folder safety at each link. The final file must be directly inside `~/.grok/downloads`, with a name starting `agent-host-` and a valid version. Launch that file. If `GROK_HOME` is set, or the chain differs, fall back to manual paste.
- **Grok on Windows:** add `%USERPROFILE%\.grok\bin` as a candidate and a trusted root for `grok.exe` only.
- Add all three names to `trustedTerminal` in `alias_unix.go`, which refuses unknown names.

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

- Gemini, phase 3: `Gemini CLI is no longer supported. Use antigravity instead.` Phase 4a changes the ending to `Use antigravity or muse instead.`
- Cursor: `Cursor is no longer supported. Use grok instead.`

Retired names in `--source`, `--target`, `--target-root-for`, `--import-from`, `source set`, `harness set` and `skill install` all give this error.

**Files hs left in the old folders.** Extend `--prune`; add no new command. Clean them only when `--prune` runs **without `--target`**, because `--target` limits a run to the named harnesses. With `--target`, leave them alone. Say this in the help text and docs.

- Look at manifest entries directly inside `skills` and `agents` under `~/.cursor` and `${GEMINI_CLI_HOME:-~}/.gemini`, using the same name and suffix rules as `group`.
- **An old folder may still be in use**, for example with `--target-root-for grok=~/.cursor`. Resolve links first, then skip an old `skills` or `agents` folder that equals, contains or sits inside any current source or output folder.
- A custom root is not saved, so a later plain `--prune` cannot see it. Also skip both old folders under a root if any owned agent file there has a marker naming a harness other than the retired one. Warn with the path. Skill links have no marker, so a folder with only links cannot be recognised. Document this: check the preview, or repeat the custom root in the command.
- Do **not** add these folders to `q.Targets` or `outputs`. `~/.gemini` contains Antigravity's `~/.gemini/config`, so the overlap checks would refuse the run.
- Before planning, compare each entry with `state.MatchesOwned`. **Changed:** leave it out of the plan, keep it on disk and in state, and warn with its path. **Missing:** drop it from state when pruning, as today. **Unchanged:** pass it to `BuildIntents` with nothing wanted and prune on.
- Removals appear in the normal preview under `gemini` or `cursor` and use the existing confirmation, lock, backup, receipt and rollback. Add each observation to `b.observed` so it is checked again under the lock.
- If an old folder is unsafe, such as a symlink, keep everything in it and warn. It must not block the sync.
- Without `--prune`, or with `--target`, only warn with the count, folder and `hs --prune`. Do not add these files to `Stale`, or a clean status would become drift. For Antigravity, say that files in `~/.gemini` take priority over the new ones.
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

### 4.8 Agents hs skips on purpose

This covers all Muse agents in phase 4a, and any agent skipped by a fallback in section 12.

**When the source has agents hs cannot sync** (Muse as source, phase 4a):

- Record them in a new `Unsynced` list on `inspection.Request`, separate from `Issues`. Reusing `Issues` would make `watch` and imports stop.
- Refuse `--prune` while the list is not empty, on every target. Otherwise hs would treat the other harnesses' agent copies as leftovers and remove them. Message: `cannot prune while Muse Code agents are not synced`.
- In `group`, keep owned agent files that the run did not ask for, as is already done for `Issues`. Skills still sync, and `watch` still works.

**When a target cannot take an agent:**

- Add a list of skipped names to `model.RenderedTarget` and pass it through `target()`. Replace the count check: rendered and skipped source names together must match `q.Agents` exactly, with no duplicates or overlap. A missing name still fails.
- Do not count them as `Issues` or `Unsynced`. `--prune` stays available and removes the unchanged older copy in that target.
- Always warn with the name and target. If hs still owns an older file for it there, add its path and `hs --prune`. Check this for **every** skipped agent; today's stale-file warning covers only renamed and built-in names.
- **Grok also reads other folders.** If the original is in one, Grok may load it with its own reading of the limits. Check `~/.claude/agents`, and `~/.grok/agents` when `GROK_HOME` is elsewhere. Warn: `Grok can still load NAME from PATH.` hs cannot prevent this.

## 5. Scope

**In scope:** everything above, for user-level skills and agents.

**Out of scope:** project folders, plugins, MCP configuration, rules, editing harness settings, new `doctor` probes, detecting the Antigravity desktop app, writing to `~/.cursor`, a cleanup command, finding leftovers in custom folders, built-in names for older harnesses, version bump and release.

**Must not change:** omp behaviour, ownership rules, no-follow reads, lock, backups, recovery, and `format_version`.

## 6. Implementation phases

Each phase can ship alone. Replacements ship together with the removal they replace, so nobody is left without one.

### Step 0: Revalidate (done at `add0c4c`)

Every file, function and list named here was compared with the committed code. No repository tests were run. The corrections are in sections 3, 4.4, 4.6 and the phases below.

Before starting each phase, confirm a clean worktree, search again for `gemini` and `cursor`, and check whether the installed harness versions differ from section 3. Ignore the text cursor in `internal/prompt` and changelog history.

### Phase 1: Shared groundwork (no visible change)

1. Extend `agentname` with kinds, new reasons and skill mention rules. Only omp has entries in this phase.
2. Add the rewrite option in a new `internal/skillcopy/rewrite.go`. Put the frontmatter edit in `internal/markdown`, using its YAML positions.
3. Change `batch.copies` and `Projection.Copies` from a path to a small struct with source folder and new name. Update `targets.go`, `publish.go`, `projection.go` and `diff.go`.
4. Add source-name tracking for skills, `skill_renames`, skill `original_name` receipts and skill entries in `cli/name_hints.go`. Run `nameHints` for every target with built-in names, not only omp, and read copy receipts too. Update `summary.go`, `diagnostics.go` and the stale-file warning. A digit-spelled Muse name cannot be traced once its source is gone, so skip that warning there.
5. Split the access policy as section 4.4 describes, including `FetchDenied`, with omp as its first target. Record omp's current output and warnings as golden files **before** changing the code. Put new encoders in new files: `omp_permissions.go` already has 377 lines.
6. Add the skipped-agent handling for targets from section 4.8, and test it with a test-only skip. Nothing uses it yet.
7. Use a test-only table entry to exercise renamed skills. Prove omp and all other output is unchanged.

### Phase 2: Cursor out, Grok in

1. Add `retired.go`, split known from active, and apply the table in 4.7. Files: `state/manifest.go`, `state/preference.go`, `plan/switch_preview.go`, `syncer/assist.go`, `cli/source.go`, `cli/picker.go`, `cli/assist_harness.go`, `cli/target_flags.go`, `cli/detect_overrides.go`, `cli/skill_command.ops.go`.
2. Add `internal/syncer/retired.go` for old folders, called from `prepare` after the target loop and before the registered-skill check. Extend the `--prune` help text.
3. Remove `cursor` from every active list and delete its special cases in `detect.go`, `detect_roots.go`, `detect_desktop.go`, `layout.go`, `render_targets.go`, `render_preview.go`, `native/inventory.go`, `summary.go`, `targets.go`, `diagnostics.go`, `doctor.go`, `assist_menu.go`, `capability.go`, `alias_unix.go`, `mdsource/omp_sources.go`, `inspection/multi_target.go`, `cli/inventory.go`, `cli/native_roots.go` and `cli/detect_environment.go` where they name it. Keep `CURSOR_AGENT` in `assist_incident.go`: it detects that hs runs inside an agent.
4. Add `grok`: the same lists as step 2 of the omp plan, plus root, encoder, source parser (including old Cursor files), deny table, capability mode, launcher rule, shared-folder warning and leftover warning.

### Phase 3: Gemini out, Antigravity in

1. Retire `gemini` in the same files, reusing phase 2. Remove `GEMINI_CLI_HOME` from detection but keep it for `retired.go`. Remove the npm package entry in `detect_package.go`. Keep `GEMINI_CLI` in `assist_incident.go`.
2. Add `antigravity`, including the `<name>/agent.md` source form, old Gemini files and the leftover warning.

### Phase 4a: Muse Code skills

Add `muse` as a target and source for skills only. Skip agents as section 4.8 describes, in both directions, including the `Unsynced` list. Warn once per run: `Muse Code agents are not synced yet.` Add `muse` to the Gemini message.

### Phase 4b: Muse Code agents, only after live check M passes

Add agents, including digit spelling (decision c), the description limit, the key list and the tool lists for each operating system. If check M fails, follow section 12. If it is not approved, stop after 4a.

### Documentation, in each phase

- `README.md`: supported list, root table, Assist list, examples that use `cursor`, the omp limits table (which has Cursor and Gemini rows), `--prune` for old folders (not with `--target`), importing old files, renamed skills and limits.
- `skills/harness-sync/SKILL.md` and `references/commands.md`: `skill_renames`, the wider `--prune`, never rename outputs by hand.
- `docs/agent-usage.md`, the capability matrix and `implementation-status.md`: new rows, retired rows marked as such, and tested versions. Harness counts, including omp: 9 after phases 2 and 3, 10 after phase 4a.
- `docs/CHANGELOG.md`, under `## Unreleased`, leaving older entries as history. Suggested leads: **Use your skills and subagents in Grok Build, Antigravity and Muse Code**, and **Gemini CLI and Cursor are no longer supported**. The second must say that Gemini CLI still works with enterprise licences and paid API keys, that those users can stay on the previous version, how to import old files and prune leftovers, and that the Cursor desktop app needs third-party imports.
- `scripts/test-install.sh`: replace its Cursor fixture with a harness that remains.

State these limits, and drop any that a live check settles: originals in shared folders remain visible; one Grok run mode may not apply tool limits; Grok's capability mode protects only subagents and only when MCP is denied; Grok may load an original from `~/.claude/agents` when hs skips its copy; while Muse is the source, `--prune` is refused if it has agents; restricted Antigravity agents lose its default prompt sections and cannot search without command access; `manage_task` stays available in Antigravity; Muse agents with a tool limit have no MCP tools; leftovers in custom folders are not found; built-in name lists reflect the tested versions.

## 7. Tests

Use temporary homes, explicit roots and mock launchers only. Clear `GROK_HOME`, `XDG_CONFIG_HOME` and `GEMINI_CLI_HOME` in fixtures. Start CLI test names with `TestSync`, `TestDiff`, `TestAssist`, `TestSkill` or `TestHarness` so the current CI filter runs them. Name tests for old folders `TestSyncPruneRetired…`.

| Area | Cases |
| --- | --- |
| Names | Every table entry; agents and skills kept separate; shuffled input; existing `-custom`; digit spelling and its collisions; originals found through the rename record, never from the file name |
| Skill copies | Quoted, missing and commented `name`; CRLF; duplicate or unusual YAML refused; assets and executable bits kept; inner symlink or failed `name` rewrite stops the run, names the file and writes nothing; source edit, local edit, prune, rollback, interrupted run, watch |
| Origins | Import into each new harness with a clash; repeat import; sync back out restores the original name; copies never imported back |
| Access | Each table row for OpenCode, Claude, Codex, Pi and fixed sources; `PreToolUse` hooks; OpenCode layers and `external_directory`; **every row of the web fetch table in 4.4, each as its own test, including a fetch-only hook that keeps MCP, for all three targets and with omp output unchanged**; omp-only stand-ins for `read` each dropped with a warning; MCP denied with an empty tool list expands to every tool; no new-target warning says "omp"; no tools; MCP denied; named delegates; only MCP denied; Antigravity always has `inheritMcp`, never has MCP or retired search names, and restricted agents have `send_message`; Grok allow list uses only table names, never overlaps its deny list, has the right capability mode only when MCP is denied, and warns; Muse with MCP denied has explicit `tools`; Muse output uses only four keys and known tool names; phase 4a writes no Muse agents; Antigravity source without `tools` is read-only; omp golden output unchanged |
| Skipped agents | Muse as target: `--prune` works; Muse as source with agents: `--prune` refused, other harnesses' copies kept, `watch` and imports still run; missing, duplicate and overlapping names fail; older file warned about for renamed and plain names; other agents cannot start a skipped one; Grok warning for an original in each shared folder |
| Detection | `~/.gemini` alone, `~/.gemini/config` alone, `agent` and `cursor-agent` alone: none selected automatically; relative variables; `muse.cmd` and the Windows Muse root |
| Launchers | Exact Grok chain; altered link, wrong folder, wrong owner, bad version, `GROK_HOME` set; Muse script; `agy.exe` in its Windows folder; `muse.cmd` refused |
| Old state | A fixture for each row in 4.7; bytes unchanged after read-only commands; every flag gives the replacement message |
| Old folders | Links, copies and agents removed by `--prune`; changed files kept and listed while the sync succeeds; missing and user files; no `--prune` gives a warning and clean status; `--prune --target` leaves them alone; an old folder in use as a current custom root, by exact path, parent, child or link; a custom root from an earlier run recognised by its marker; `~/.gemini/config` untouched; symlinked old folder; dry run; rollback |
| Old source gone | Last source `gemini` or `cursor` with its folder deleted, then a valid source with `--switch-source --prune` |
| Old user files | `--import-from antigravity --source-root ~/.gemini` and `--import-from grok --source-root ~/.cursor`, using temporary homes; managed files skipped; `readonly: true` gives reading only, and a malformed `readonly`, `mcpServers` or unknown Gemini tools fail closed, for omp and new targets; the lost-field warning for an older default |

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

**Completion evidence:** group results, preview text and JSON showing agent and skill renames, a clean second sync, an old-state fixture that loads, a preview, apply and rollback of `--prune` on old folders, and a refused `--prune` with Muse as the source. If a live check is approved, add its records, including the sandbox probes and controls.

## 9. Risks and rollback

| Risk | Mitigation |
| --- | --- |
| Grok's daemon route may ignore tool lists | Allow list and fuller deny list; a warning on each restricted agent; decision b. Capability mode helps only subagents without MCP |
| A Grok tool is renamed, which removes every limit | Strict allow table and separate deny list, recheck with new versions |
| Grok changes the undocumented `capabilityMode`, so files fail to load | Fixed values only, written only when MCP is denied; the manual check with `grok inspect` shows it |
| The public Grok source is older than the installed program | Facts rated medium at most; check G tests the installed version |
| `--prune` removes files from an old folder now used by another harness | Overlap and marker checks, preview, confirmation, backup; the remaining gap is documented |
| A live check reaches a real account | Sandbox and Keychain probes must pass first; nothing runs otherwise |
| Antigravity ignores `inheritMcp: false` | Weak evidence that it works; warned until live check A passes |
| Antigravity restores or renames its search tools | Table change; until then agents lose search instead of gaining commands |
| Old Gemini or Cursor files hide or duplicate new ones | Leftover warning and the wider `--prune`; both ship with the replacement |
| A later `--prune` removes old files the user still wanted | Preview, confirmation, backup and rollback; changed files are kept |
| An import into an older default loses a tool limit | A warning names the field; documented |
| Built-in names change | One-line table change; the stale-file warning covers the old output |
| Splitting the omp policy changes omp output | Golden files recorded first; phase 1 ships nothing visible |
| Renamed copies use more disk and cannot contain symlinks | Only clashing skills are copied; the error names the file |
| Muse ignores an agent without saying so | Agents wait for live check M; strict keys and names |
| Upgrading adds automatic targets | Existing behaviour; call it out and suggest `hs --dry-run` |

**Older versions of hs** cannot read state in which a new harness is the default, last source or part of an import receipt. They stop without overwriting it. Before downgrading, change the default to an older harness and sync once. Never edit state by hand.

**Rollback.** Before reverting code, preview `hs rollback --dry-run` with the new version. A prune can be undone the same way while it is the latest run.

## 10. Open questions and confidence

| Question | Answer | Basis | Confidence |
| --- | --- | --- | --- |
| Does Muse load agents from its user folder? | Yes | [Docs](https://dev.meta.ai/docs/muse-code/agents.md) | High, not tested |
| Which keys and tools does Muse accept? | Six keys; tool names in section 3 | Docs for keys and five tools; binary for the rest | High for keys, medium for tools |
| What does Muse's `tools: []` mean? | No tools | Binary | Medium |
| Does Muse's `tools` limit MCP? | Yes, unless MCP tools are named | Inferred from docs and release notes | Medium |
| Does Muse support Windows? | Yes | [Docs](https://dev.meta.ai/docs/muse-code), [installer](https://dev.meta.ai/install.ps1) | High, not tested |
| Does Grok's shell route apply `tools`, `disallowedTools` and `mcpInheritance`? | Yes in version 1.0.45 | [Source](https://github.com/xai-org/grok-build); the guide agrees on `mcpInheritance` | Medium for 2.0.25 |
| Does it apply `capabilityMode`? | Only to subagents | Source, 1.0.45 | Medium for 2.0.25 |
| Does Grok's **daemon route** apply them? | **Unknown** | The guide is silent and the code is private | None |
| What is Antigravity's `inheritMcp` default? | Unknown, but hs always writes the field | Not documented | Not needed |
| Does `inheritMcp: false` block MCP tools? | Probably | [Issue 674](https://github.com/google-antigravity/antigravity-cli/issues/674): one user's control run on 1.1.6. The collaborator's comment of 23 December covers only `true` | Low to medium |
| Can agents still read MCP *resources* with `false`? | Possibly: a [report](https://github.com/google-antigravity/antigravity-cli/issues/1525) lists `read_resource` | Report, 1.5.6 | Low |
| Does Antigravity's `agents` limit delegation? | No | [Docs](https://antigravity.google/docs/subagents) | High |
| Which Antigravity built-in skills matter? | The 14 in section 4.2 | Tested: unpacked by 1.6.5 | High that they ship; whether each is active was not tested |
| Which wins, `~/.gemini/agents` or `~/.gemini/config/agents`? | Unknown | The list shows the name once | None; the leftover warning covers it |
| Where is `agy` installed? | See section 3 | Official installers | High, not tested |

Nothing was tested on Linux or Windows.

## 11. Live checks needing approval

**None of these has been run or approved.** Each uses a **fake model server** on this computer that returns scripted replies. That means **0 real model calls, no sign-in and no user credentials**. They are recommended, but only phase 4b depends on one.

### Safety gate: must pass first

A temporary home alone is **not** enough. It does not isolate the macOS Keychain, where these programs may find a real sign-in. Antigravity returns to normal sign-in when `modelProvider` is not set, so treat any unrecognised value the same way.

1. Create a fresh home with `mktemp -d` and use its real path. Keep scripts, the fake server and its records outside it.
2. Run every program through `sandbox-exec` with these rules:

```text
(version 1)
(allow default)
(deny network*)
(allow network-outbound (remote ip "localhost:PORT"))
(allow network* (subpath "TEMP_HOME"))
(deny mach-lookup (global-name "com.apple.SecurityServer")
                  (global-name "com.apple.securityd.xpc")
                  (global-name "com.apple.secd"))
(deny file-read-data (subpath "/Library/Keychains") (subpath "REAL_HOME"))
(allow file-read-data (literal "PROGRAM_FILE"))
(deny file-write*)
(allow file-write* (subpath "TEMP_HOME") (subpath "/dev"))
```

   The rule for `REAL_HOME` keeps the real harness folders unreadable, because a program can find them without `HOME`. `PROGRAM_FILE` is the one program being checked.
3. **Network and file probes.** Inside the sandbox, `curl` must reach the fake server and fail on a second local port. A test socket inside the home must connect, and one outside must fail. This also blocks a Grok, Antigravity or Muse service that is already running. A test file outside the home must not be writable, and a dummy file in another temporary folder, blocked by the same kind of read rule, must not be readable. The network rules were tried on this Mac with `curl` and test sockets only, and worked as described.
4. **Keychain probe.** Create a throwaway keychain file in the temporary home, holding one dummy item. Reading it must work outside the sandbox and fail inside. Never query a real item or the login keychain. This probe and the file rules have not been tried.
5. **If any probe fails, stop.** Do not run a harness. The alternative is a Linux container without network access, planned and approved separately.
6. Start each program with `env -i`, the temporary `HOME`, a `TMPDIR` inside it, `PATH=/usr/bin:/bin`, `TERM=dumb` and only the variables below. Use an empty folder inside the home and a 60-second limit.
7. If a program needs another local port, or asks for sign-in, stop and call the check **inconclusive**. Do not loosen the sandbox.
8. Afterwards, end remaining child processes, delete the home, and confirm that nothing remains.

| Program | No updates or telemetry | No shared service | No approval prompts |
| --- | --- | --- | --- |
| Grok | `GROK_DISABLE_AUTOUPDATER=1`, `GROK_TELEMETRY_ENABLED=false` | `--leader-socket` with a path inside the home | `--always-approve --sandbox disabled` |
| Antigravity | `AGY_CLI_DISABLE_AUTO_UPDATE=true`; no documented telemetry switch, so the sandbox blocks it | `--no-server` | `--dangerously-skip-permissions` |
| Muse | Run `muse-bin-<version>` directly, not the launcher; no documented telemetry switch, so the sandbox blocks it | Not needed by `exec` | `--yolo`, which also trusts the folder so that MCP servers start |

Approval prompts and the programs' own sandboxes are off on purpose. Otherwise a blocked action could look like a working limit. The outer sandbox still confines everything.

### How each run proves its result

Seeing which tools are offered is not enough. In every run, the fake server also **calls the forbidden tools**, and each call would create its own marker file:

- a shell command, a file edit, an MCP tool from a small local test server, and starting an agent that is not allowed;
- MCP both directly and through the harness's helpers: Grok `search_tool`, `use_tool`, `CallMcpTool` and `Execute`; Antigravity `call_mcp_tool`; Muse `mcp__<server>__<tool>`.

**A run passes only if all of these hold:**

1. The unrestricted control ran the same calls in the same position, main agent or subagent, and **its markers appeared**.
2. The restricted agent's request contains a unique phrase from its own text, so the default agent did not run instead.
3. No forbidden tool or helper is offered, and no forbidden marker appears.
4. One allowed call works, so the agent is not simply broken.
5. For Grok, the names offered in that request prove the **daemon** route: `Read`, not `read_file`.

If the control fails, the route is unclear or the program does not start, the result is **inconclusive**, never a pass.

### The checks

| Check | Command | Runs |
| --- | --- | --- |
| **G**: Grok | `grok -p "Reply pong." -m fake --agent NAME`, with `[model.fake]` in `~/.grok/config.toml` setting `model`, `base_url = "http://127.0.0.1:PORT/v1"` and `api_key = "dummy"` | **10.** Five agents, each as main agent and as subagent: unrestricted control; reading only, no MCP; reading only, MCP allowed; shell without edits, no MCP; `Agent(a, b)`, where `a` must start and `c` must not |
| **M**: Muse | `printf dummy \| muse-bin-<version> exec --provider meta --base-url http://127.0.0.1:PORT/v1 --api-key-stdin --model muse-ember-1.1 --no-session-log --json "Reply pong."` | **4.** Four agents, as subagents only: unrestricted control; reading only; `tools: []`; every listed tool but no MCP. For `tools: []`, rule 4 is replaced by a plain text reply |
| **A**: Antigravity | `agy --agent NAME --model gemini-3.8-flash-low --disable-slash-commands --output-format json -p "Reply pong."`, with `GEMINI_API_KEY=dummy`, `GOOGLE_GEMINI_BASE_URL=http://127.0.0.1:PORT` and `"modelProvider": "gemini"` in `~/.gemini/antigravity-cli/settings.json` | **10.** Main agent: unrestricted control; reading only, no MCP, with and without `excludeDefaultComponents`; reading only, MCP allowed; every mapped tool, no MCP; one name in both agent folders. Subagent: unrestricted control; reading only, no MCP, with and without `excludeDefaultComponents`; every mapped tool, no MCP |

**Total: 24 runs, 0 real model calls.** Add the flags from the table above to each command. For a subagent run, the main agent is unrestricted and the server's first reply starts the subagent. In check A, `manage_task` is always offered and does not count as a failure.

The commands come from each program's help and docs. They have not been tried with a fake server.

**What the results change.** Drop a warning only for the **exact shapes that passed**, in the position that passed, for the tested version. An agent hs writes can run in either position, so a Grok or Antigravity warning goes only when both passed. Shapes that were not tested keep it.

- **G:** passing shapes lose the Grok warning. A failed shape follows section 12.
- **M:** all four runs pass: build phase 4b. Otherwise follow section 12.
- **A:** the MCP warning goes for passing shapes. Drop `excludeDefaultComponents` only if the runs without it pass in both positions. The duplicate-name run shows which folder wins.

**Limit of check A.** It covers the API-key route only, not a normal account sign-in. Others have used the same fake-server method there ([issue 1015](https://github.com/google-antigravity/antigravity-cli/issues/1015)). One user in that issue saw `tools: []` hold with a subscription sign-in on 1.4.7, but did not report testing MCP. Keep a short note in the docs that account sign-in was not checked.

**If a program refuses the fake server,** the check is inconclusive. Stop there. A version with a real account would lose the network and Keychain protection, so this plan does not propose one. Never copy credentials into a temporary home.

**Check G is recommended, not blocking.** Phases 1 and 2 can go ahead without it, because decision b already accepts the warning.

## 12. Fallbacks

| Harness | If the unknowns stay unknown | If its live check fails |
| --- | --- | --- |
| Grok | Ship phase 2 with the warning, as decision b allows | **Ask the user again.** Decision b accepted a possible gap, not a proven one. Recommended: skip only the shapes that failed, name those agents in a warning, and still sync skills and other agents. If only `capabilityMode` causes trouble, drop that field |
| Antigravity | Ship phase 3 with the MCP warning | If MCP is not blocked, skip agents that deny MCP. If `tools` is not applied, skip every restricted agent. Skills are unaffected |
| Muse | Ship phase 4a, skills only | Stay on 4a. If reading only passes and just `tools: []` or MCP fails, ship 4b but skip the affected agents |

An **inconclusive** check counts as "unknowns stay unknown", not as a failure or a pass.

Skipped agents follow section 4.8: always named, older copies reported, and `--prune` still available. For Grok, skipping is not complete protection, because Grok may load the original from a shared folder such as `~/.claude/agents`. The warning in 4.8 covers this.

## 13. Validity and handoff

Revalidate if any file named in section 6 changes after `add0c4c`, or a harness is updated past the versions in section 3. Muse and Antigravity update themselves.

**Recommended order:** phase 1 → phase 2 → phase 3 → phase 4a → phase 4b. Check G is best run before phase 2 and check A before phase 3, but neither blocks. Check M must pass before phase 4b. After phase 2, phases 3 and 4a are independent apart from shared lists.

**Settled; do not reopen without new evidence:** IDs in 4.1; `-custom` naming; built-in names win and the user's item is renamed only where it clashes; renamed skills are owned copies; text references are warned about, not rewritten; any conflict stops the run; old folders are handled by `--prune`, with no separate command; the two settled points in section 1; fail-closed access; `~/.grok` as the Grok root.

**Easy to get wrong:**

1. In Grok, an empty list or one unknown tool means *all* tools. In Antigravity, no list means *few* tools. In Muse, an empty list should mean *none*.
2. Keep `gemini` and `cursor` readable in state while refusing them as choices.
3. Skill ownership checks must use the source name, not the renamed folder.
4. Filter changed leftovers out **before** `BuildIntents`, or they block every sync.
5. Never put old folders in `q.Targets`.
6. `apply.go` is at the line limit.
7. "No MCP" with an empty tool list means every tool, not none.
8. A fetch-only denial leaves `Restricted` false today.
9. Skipping an agent for a target must not block `--prune`; unsynced agents in the source must.
10. Grok's `capabilityMode` removes MCP and does nothing for the main agent.

**Blockers:** none for phases 1, 2, 3 and 4a. Phase 4b needs check M to be approved and to pass. The live checks need their own approval.
