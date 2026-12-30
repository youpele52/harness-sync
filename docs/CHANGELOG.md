# Changelog

See what changed in harness-sync, which features are available in the latest download, and what you can try from the checkout.

## What's new?

- **[Get help with a failed sync](#get-help-with-a-failed-sync):** Use Harness Assist with OpenCode, Claude Code, Codex, Pi, Cursor, Gemini CLI or GitHub Copilot CLI. Where supported, copy a diagnostic prompt and open your preferred CLI in one step.
- **[Check changes before syncing](#check-changes-before-syncing):** Find invalid definitions and compare planned changes with the files already on your computer.
- **[Resolve conflicts and undo changes](#resolve-conflicts-and-undo-changes):** Review local edits and preview what a rollback would restore.
- **[Keep your tools in sync](#keep-your-tools-in-sync):** Watch your source for edits and update harness-sync without reinstalling it manually.

## Unreleased

### Use Your Skills and Subagents in Grok Build

- **Sync with Grok Build:** Use `grok` as a destination or source, or import from it. Harness Assist can open it too, where supported.
- **Keep Grok's own agents and skills:** If yours has the same name as one that ships with Grok, it is added alongside with a `-custom` name, only in Grok. For example, your `code-review` skill becomes `code-review-custom`. The preview lists every rename.
- **Keep access limits:** Tool, MCP and delegation limits that harness-sync recognizes are kept or narrowed. They have not been tested in a running Grok session, and one of Grok's run modes may ignore them, so each restricted agent has a warning.
- **Check before your first sync:** An installed `grok` becomes an automatic destination after you upgrade. Run `hs --dry-run` first. See [Grok Build](../README.md#grok-build) for shared folders and other limits.

### Use Your Skills and Subagents in Antigravity

- **Sync with Antigravity:** Use `antigravity` as a destination or source, or import from it. Harness Assist can open `agy` too, where supported.
- **Keep Antigravity's own agents and skills:** Yours are added alongside with a `-custom` name where the names clash. For example, your `research` agent becomes `research-custom`.
- **Know what changes:** Agents without command access cannot search in Antigravity, and agents limited to named agents cannot start others. The summary names agents with reduced access.
- **Treat limits with care:** Access limits are kept or narrowed but have not been tested in a running session. The evidence that MCP limits work is one user's report, so each agent with one has a warning. See [Antigravity](../README.md#antigravity).

### Use Your Skills in Muse Code

- **Sync skills with Muse Code:** Use `muse` as a destination or source for skills, or import them. Harness Assist can open it too, except on Windows.
- **Know that agents stay behind:** Muse Code agents are not synced yet, because it does not say whether it loaded one. harness-sync names each agent it leaves out.
- **Keep Muse Code's own skills:** If yours has the same name as one of its 28, it is added alongside with a `-custom` name. For example, your `doctor` skill becomes `doctor-custom`.
- **Keep agents from an earlier source:** If you make Muse Code your source, agents already in your other harnesses stay as they are. `hs --prune` is refused while Muse Code has agents of its own. See [Muse Code](../README.md#muse-code).

### Gemini CLI and Cursor Are No Longer Supported

- **Choose another harness:** Commands and settings that name `gemini` now point you to `antigravity` or `muse`, and `cursor` to `grok`. Your old settings, history and backups still load.
- **Stay if you need to:** Gemini CLI still works with an enterprise licence or a paid API key. If you sync to it or to Cursor, stay on v0.1.2.
- **Clean up old files:** `hs --prune` without `--target` now also removes unchanged files that harness-sync left in `~/.gemini` and `~/.cursor`. Preview with `hs --dry-run --prune`. Files you changed are kept, and you can undo the cleanup with `hs rollback`. If you used Cursor or Gemini CLI as your default source, you may need to move your originals first, because harness-sync never moves them for you. It tells you when that is the case; see the [upgrade steps](../README.md#if-cursor-or-gemini-cli-was-your-default-source).
- **Expect a different result from `hs --prune`:** If your source also holds copies that harness-sync wrote, `hs --prune` used to stop with an error and exit code 3. It now exits 0, cleans only the old Cursor and Gemini CLI folders, removes nothing from your other harnesses and lists what it kept. Until you clean up, files in `~/.gemini` can take priority over the new ones in Antigravity.
- **Bring your own files along:** Move them by following the [upgrade steps](../README.md#if-cursor-or-gemini-cli-was-your-default-source). You can import them instead only if harness-sync never synced to your new default; the steps show how.
- **Keep using the Cursor desktop app:** Turn on third-party imports in its settings so that it can read `~/.grok/agents`. harness-sync does not test this.

### Sync With Oh My Pi

- **Use your skills and subagents in Oh My Pi:** Sync to `omp`, use it as your source or import from it. Harness Assist can open it too, where supported.
- **Keep omp's own agents:** Agents that ship with omp stay available. If yours has the same name, it is added alongside with a `-custom` name, only in omp. For example, your `reviewer` becomes `reviewer-custom`. The preview lists every rename.
- **Keep access limits:** Tool, MCP and delegation limits that harness-sync recognizes are kept or narrowed in omp, and the summary names each affected agent. Limits in unsupported fields or in most tools' separate settings files are not carried over. A Claude Code or Copilot CLI hook that checks every tool before use leaves the omp agent without tools, because the hook does not run there. omp's `read` tool can still open URLs unless you set `fetch.enabled: false`. See [Oh My Pi](../README.md#oh-my-pi) for the full list.
- **Avoid folder clashes with Pi:** If Pi and omp share a folder, automatic sync skips omp and tells you how to separate them.
- **Check before your first sync:** An installed `omp` becomes an automatic destination after you upgrade. Run `hs --dry-run` first. The same guide explains how to return to an older version.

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
