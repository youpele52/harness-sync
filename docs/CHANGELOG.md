# Changelog

See what changed in harness-sync, which features are available in the latest download, and what you can try from the checkout.

## What's new?

### More harnesses

- **[Try Factory Droid and Kiro CLI V3](#preview-factory-droid-and-kiro-cli-v3):** Choose either tool to preview, sync or import compatible skills and agents. Neither joins automatic sync.
- **[Sync agents with Muse Code](#sync-agents-with-muse-code):** Bring your agents along with your skills. The preview flags delegation limits Muse can’t enforce.
- **[Sync with four more harnesses](#sync-with-four-more-harnesses):** Use your skills in Antigravity, Grok Build, Muse Code and Oh My Pi. All but Muse Code also support agent sync in v0.1.4.

### Better experience

- **[Read terminal reports at a glance](#read-terminal-reports-at-a-glance):** See what changed, which warnings matter and what to do next.
- **[Read the guide in your terminal](#read-terminal-reports-at-a-glance):** `hs skill` formats headings, lists and examples. Pipe the output for raw Markdown.
- **[Get help with a failed sync](#get-help-with-a-failed-sync):** Copy a diagnostic prompt for your preferred coding assistant.

### Safety and reliability

- **[Keep MCP restrictions in Grok Build](#safer-agent-syncs-to-grok-build):** harness-sync skips agents whose MCP limits Grok can’t enforce.
- **[Prevent helpers from bypassing MCP limits](#disable-delegation-for-antigravity-agents-without-mcp-access):** Antigravity agents without MCP access can no longer delegate after you sync them again.
- **[Keep syncing after a restart](#keep-syncing-after-a-restart):** A changed disk number no longer blocks syncing, undoing changes or updating harness-sync.

## v0.1.5 (31 December, 2026)

### Read Terminal Reports at a Glance

- **See what happened:** Terminal reports separate the result, conflicts, warnings and next steps. Set `NO_COLOR` to keep the layout without color.
- **Review Muse Code permissions:** Read the delegation warning once, then see which agents it affects and which helpers each was meant to use.
- **Read the guide in your terminal:** `hs skill` and `hs skill --full` format headings, lists and examples. Pipe either command to get the original Markdown.

### Preview Factory Droid and Kiro CLI V3

- **Choose where to sync:** Select **Factory Droid** or **Kiro CLI V3** explicitly to preview, sync or import compatible agents and skills. Neither is added to automatic sync.
- **Keep your settings:** Your harness keeps its own defaults and overrides. The preview names items left out because their limits cannot be verified. Skills travel as independent copies.
- **Check before relying on an agent:** These checkout previews verify files, not whether the harness loads an agent or enforces its permissions.

### Sync Agents With Muse Code

- **Take your agents with you:** Sync, watch and import agents as well as skills in either direction. Muse keeps its built-ins, and names like `python3-expert` become `python-three-expert` only in Muse.
- **Check delegation before syncing:** Muse can start helpers even when your original agent cannot. The preview names affected agents. They still sync.
- **Preview cleanup:** With Muse as your source, `hs --dry-run --prune` now shows which unchanged agent copies would be removed from other harnesses.

### Disable Delegation for Antigravity Agents Without MCP Access

- **Keep helpers from using blocked servers:** If an agent cannot use MCP, harness-sync now disables delegation in Antigravity. Otherwise a helper could use its own MCP access on the agent’s behalf. Sync again to update unchanged copies.

### Safer Agent Syncs to Grok Build

- **Call agents by their actual names:** Grok's background service treated quotation marks as part of synced agent names. Sync again to update unchanged copies.
- **Keep MCP restrictions from being lost:** Grok Build 2.0.25 let a read-only subagent call an MCP server even when access was denied. Harness-sync now skips affected agents when syncing or importing into Grok. Skills and other agents still sync. Check the warnings for [older copies and shared originals](../README.md#grok-build) that Grok can still load.

## v0.1.4 (31 December, 2026)

### Keep Syncing After a Restart

- **Sync again without extra steps:** After a restart, v0.1.3 and earlier could stop every sync with `source changed`, even though you had changed nothing. Cleanup, undo, recovery, imports, updates and changes to the operating skill could stop too. This happened because macOS can give your disk a new number when it starts, and harness-sync took your files for different ones. It now ignores that number. Linux can do the same and gets the same fix, but we have only seen the problem on macOS.
- **Keep what you have:** Your settings, history and backups work as they are. harness-sync still refuses to overwrite files that you edited, moved or replaced.
- **Upgrade with the curl command if you are affected:** `hs update` may stop with `installed hs, its receipt or state directory changed`, and automatic updates may stop without a message, because your old version does the check. Run the [upgrade command with `HS_UPGRADE=1`](../README.md#verified-upgrades) instead. If a sync was interrupted before the restart, [recover it first](../README.md#updating-hs). Upgrade before you try `--switch-source`.

## v0.1.3 (30 December, 2026)

### Sync With Four More Harnesses

- **Use more of your tools:** Sync your skills and subagents with **Antigravity** (`antigravity`), **Grok Build** (`grok`), **Muse Code** (`muse`, skills only) and **Oh My Pi** (`omp`). Each can be a destination or your source, and you can import from it. Harness Assist can open them too, where supported.
- **Preview your first sync:** After you upgrade, harness-sync includes any of these tools that it finds installed. Run `hs --dry-run` first to see what would change.
- **Know that Muse Code agents stay behind:** Only skills are synced for now, because Muse Code does not say whether it loaded an agent. harness-sync names each agent it leaves out.
- **Keep access limits, with care:** In Antigravity, Grok Build and Oh My Pi, the agent limits that harness-sync recognizes are kept or made stricter, and the summary names agents with reduced access. Some limits cannot be carried over. None have been tested in a running Antigravity or Grok session, so do not rely on them for security.
- **Read the details for your tool:** See [Antigravity](../README.md#antigravity), [Grok Build](../README.md#grok-build), [Muse Code](../README.md#muse-code) and [Oh My Pi](../README.md#oh-my-pi) for folders, limits and known gaps.

### Keep Both When Names Clash

- **Keep the tool's version and yours:** Every supported tool comes with agents or skills of its own. If yours has the same name, harness-sync adds it with `-custom` at the end, so neither one is lost. For example, Oh My Pi has its own `reviewer` agent, so yours becomes `reviewer-custom` there. The [README](../README.md#when-names-clash) shows examples for each tool.
- **Keep your name everywhere else:** Only the tool with the clash gets the new name. Your original and your other tools still use `reviewer`.
- **See every rename first:** `hs --dry-run` lists them. For example, a `code-review` skill becomes `code-review-custom` in Claude Code and Grok Build, and an `explore` agent becomes `explore-custom` in OpenCode.
- **Let old files move over:** Earlier versions could hide a tool's own agent or skill behind yours. Your next sync replaces those files with the `-custom` ones. The preview shows each change, and `hs rollback` undoes it. A file you edited stays where it is, with a warning.
- **Check text that uses the old name:** harness-sync warns when it finds a skill or agent that still mentions a renamed one. It does not find every mention.
- **Watch for shared folders:** Some tools also read folders such as `~/.claude/skills`, so OpenCode may list both `run` and `run-custom`. In Grok Build, an original there can still replace the built-in skill. harness-sync warns you and shows the path.

### Gemini CLI and Cursor Are No Longer Supported

- **Choose another harness:** Commands and settings that name `gemini` now point you to `antigravity` or `muse`, and `cursor` to `grok`. Your old settings, history and backups still load.
- **Stay if you need to:** Gemini CLI still works with an enterprise licence or a paid API key. If you sync to it or to Cursor, stay on v0.1.2. If you installed harness-sync with curl, run `hs update --auto off` before your next sync, because v0.1.2 can otherwise update itself.
- **Clean up old files:** `hs --prune` without `--target` now also removes unchanged files that harness-sync left in `~/.gemini` and `~/.cursor`. Preview with `hs --dry-run --prune`. Files you changed are kept, and you can undo the cleanup with `hs rollback`. If you used Cursor or Gemini CLI as your default source, you may need to move your originals first, because harness-sync never moves them for you. It tells you when that is the case; see the [upgrade steps](../README.md#if-cursor-or-gemini-cli-was-your-default-source).
- **Expect a different result from `hs --prune`:** If your source also holds copies that harness-sync wrote, `hs --prune` used to stop with an error and exit code 3. It now exits 0, cleans only the old Cursor and Gemini CLI folders, lists what it kept and removes nothing else from your other harnesses, except old files that [get a new name](#keep-both-when-names-clash). Until you clean up, files in `~/.gemini` can take priority over the new ones in Antigravity.
- **Bring your own files along:** Move them by following the [upgrade steps](../README.md#if-cursor-or-gemini-cli-was-your-default-source). You can import them instead only if harness-sync never synced to your new default; the steps show how.
- **Keep using the Cursor desktop app:** Turn on third-party imports in its settings so that it can read `~/.grok/agents`. harness-sync does not test this.

### Clearer Imports and Safer Syncs

- **Know what an import leaves behind:** The import summary names access limits that were not carried over to your source, so you can check those agents before you use them.
- **See what blocks an import:** If an earlier import already uses the same name, the error now tells you which item it is, where it came from and what to rename.
- **Keep unfinished files out of your tools:** If writing an item fails partway, harness-sync now clears the unfinished copy from your coding tool's folder, where it could have been loaded by mistake.
- **Recover after a forced stop:** If harness-sync is closed in the middle of a sync, `hs rollback --recover` can now finish or undo it, whichever step it had reached. You can run it again if recovery is stopped too. An interrupted undo still needs a manual check.
- **Keep links from the older Python tool working:** If your OpenCode folder contains linked skills, harness-sync still recognizes the agents that its older Python version set up, instead of stopping with a conflict.
- **Find renamed items by their original name:** `hs diff --agent reviewer` and `hs diff --skill code-review` also show the `-custom` versions.
- **Check what Oh My Pi can load:** On macOS and Linux, `hs doctor --deep --omp-sha256 SHA256` lists the synced files that load in a temporary omp profile, without using your own omp settings. Replace `SHA256` with the trusted checksum of your omp program.
- **Prepare before going back to v0.1.2:** It stops with an error if one of the new tools is your default source, last source or preferred assistant. Choose another source and assistant and run a sync first. If you have imported to or from a new tool, stay on the newer version.

## v0.1.2 (18 December, 2026)

### Get Help With a Failed Sync

- **Get AI-assisted troubleshooting:** Harness Assist turns sync diagnostics into a prompt you can send to OpenCode, Claude Code, Codex, Pi, Cursor, Gemini CLI or GitHub Copilot CLI. Ask your assistant what likely went wrong and what to try next.
- **Open your preferred CLI in one step:** Run `hs doctor --assist` and choose **Copy prompt and open**. When both actions are available, harness-sync copies a sanitized prompt and opens an empty session in your home folder. You paste, review and send it yourself.
- **Choose who helps:** Your saved sync source doubles as your troubleshooting harness. Use `hs harness set` to choose another assistant without changing where you maintain your files. Use `hs harness reset` to follow your source again.
- **Keep control of what you share:** Review the prompt before copying, or open an unsent draft where supported. If copying fails, harness-sync displays the prompt instead of opening a session.

### Review Diagnostics Across Computers

- **Revisit a failure:** Use `hs assist --list` to find up to ten recent reports from the past seven days. Read-only checks such as `hs doctor --assist` keep their reports in memory rather than adding them to history.
- **Work over SSH:** On a direct SSH connection, the copy action can request access to the client clipboard and open the CLI on the remote computer. Delivery is unconfirmed, so check what you paste before sending.
- **Ask for advice elsewhere:** Use `hs assist --portable` to review a self-contained summary. The other computer doesn't need access to your local report or an installation of harness-sync.

### Terminal and Reliability Fixes

- **Read the picker more easily:** Added space around the choices and keyboard shortcuts, and fixed the cursor position after cancellation.
- **Find more installed CLIs:** Fixed macOS account lookup and recognized supported installer links for Claude Code, Pi, Cursor CLI and Devin CLI on Unix systems.
- **Save simultaneous failures on Windows:** Fixed a race that could drop a diagnostic when multiple commands tried to create the first history lock at the same time.

## v0.1.1 (15 December, 2026)

### Check Changes Before Syncing

- **Find setup problems:** Run `hs doctor` to check local sync health and `hs validate` to find invalid definitions or features that may not transfer between tools.
- **See what would change:** Use `hs diff` to compare planned updates with existing files without writing anything.

### Resolve Conflicts and Undo Changes

- **Review local edits:** Use `hs sync --resolve` to decide how to handle conflicts instead of overwriting independent work.
- **Preview an undo:** Run `hs rollback --dry-run` to see what would be restored. Failed writes can roll back automatically when harness-sync can verify that recovery is safe. Backups from v0.1.0 still require manual recovery.

### Keep Your Tools in Sync

- **Watch for edits:** Run `hs watch --dry-run` to preview changes as you work. Run `hs watch` to apply them while the command stays open.
- **Update harness-sync:** Check for updates with `hs update --check` or install one with `hs update`. Verified curl installations enable automatic stable updates by default after an interactive sync that made changes, at most once a day. Turn them off with `hs update --auto off`.
- **Give your coding assistant an operating guide:** Read the bundled instructions with `hs skill` or register a copy with `hs skill install`. Upgrades refresh unchanged copies and preserve local edits.

## v0.1.0 (14 December, 2026)

### Share Skills and Subagents Across Eight Coding Tools

- **Choose where to maintain your originals:** Pick a source on first use and sync compatible definitions to OpenCode, Claude Code, Codex, Pi, Cursor, Gemini CLI, GitHub Copilot CLI and Devin Local.
- **Preview your first sync:** Run `hs detect` to see which tools are installed and `hs --dry-run` to review the plan before applying it.
- **Bring work back to your source:** Import independent definitions from another harness without switching your default. Matching definitions managed by the previous Python tool are recognized without a separate migration step.

### Install Without a Development Environment

- **Get started with curl:** Added prebuilt downloads for macOS, Linux and Windows on x86-64 and ARM64. The installers verify the download and leave your harness files untouched until you run a sync.
