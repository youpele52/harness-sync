# harness-sync

**Write your skills and subagents once. Use them across your AI coding harnesses.**

When you use several coding tools, improving a skill in one place can leave an outdated copy everywhere else. Agents are harder to share because each tool expects its own file layout and metadata.

`hs` lets you choose where you maintain the originals. It discovers local destinations, shares portable skills and translates compatible agents into the formats each tool expects. If you create something in another tool, you can import it into your default without switching your workflow.

Supported harnesses: **OpenCode, Claude Code, Codex, Pi, Cursor, Gemini CLI, GitHub Copilot CLI and Devin Local**. See [native formats and limitations](#select-destinations) for extension requirements and differences between tools.

## Install with curl (recommended)

Install the prebuilt `hs` binary on macOS, Linux or Windows, on x86-64 or ARM64. No Go installation, repository checkout or administrator privileges needed.

The curl installers download the [latest stable release](https://github.com/youpele52/harness-sync/releases/latest). Until the first release is published, [run from the checkout with Just](#run-from-the-checkout-with-just).

**macOS and Linux**

```sh
curl -fsSL https://github.com/youpele52/harness-sync/releases/latest/download/install.sh | sh
```

**Windows PowerShell**

```powershell
$installer = curl.exe -fsSL https://github.com/youpele52/harness-sync/releases/latest/download/install.ps1
if ($LASTEXITCODE -eq 0) { & ([scriptblock]::Create($installer -join "`n")) }
```

These commands execute a release script. You can download and review it first. It selects the matching binary and verifies its SHA-256 against the digest embedded in that release's installer. Installation does not run a sync.

- **Location:** `~/.local/bin` or `%USERPROFILE%\.local\bin`. Add that directory to `PATH` if needed. Set `HS_INSTALL_DIR` to an absolute directory to choose another location.
- **Upgrades:** The installer refuses to overwrite an existing `hs`. Check which command you are using and move the old binary aside first.
- **Pin a release:** Replace `latest/download` with `download/vX.Y.Z` using an actual tag. Individual binaries and `SHA256SUMS` are also available on the release page.

## Run from the checkout with Just

For development, use [Just](https://just.systems/) and the Go version in `go.mod`. If you already have the checkout, start in its root. Otherwise, clone it first:

```sh
git clone https://github.com/youpele52/harness-sync.git
cd harness-sync
```

Preview the local code without installing it or writing to your harnesses:

```sh
just dry-run
```

Use `just` directly in the checkout. These recipes run the local code, not a previously installed binary. After installing with curl, use `hs` from any directory.

| Task               | Development                        | Installed                          |
| ------------------ | ---------------------------------- | ---------------------------------- |
| Discover harnesses | `just detect`                      | `hs detect`                        |
| Preview changes    | `just dry-run`                     | `hs --dry-run`                     |
| Sync               | `just sync`                        | `hs`                               |
| Check status       | `just status`                      | `hs --status`                      |
| Choose a default   | `just source set`                  | `hs source set`                    |
| Show the default   | `just source show`                 | `hs source show`                   |
| Clear the default  | `just source reset`                | `hs source reset`                  |
| Inspect the source | `just inventory`                   | `hs inventory`                     |
| Preview an import  | `just import-from codex --dry-run` | `hs --import-from codex --dry-run` |
| Show version       | `just version`                     | `hs --version`                     |
| Show help          | `just help`                        | `hs --help`                        |

**`just sync` can write files.** Use `just dry-run` first. Both versions use the same configuration by default. Pass options directly to the recipe, for example `just dry-run --source opencode --target claude-code`. Run `just --list` for all development commands.

### Install from source with Go

If you prefer a locally built binary, run this from the checkout:

```sh
just install-hs
```

This uses Go to install `hs` into `GOBIN` or the `bin` directory under `GOPATH`. Put that directory on `PATH`. Use `just install` for both executable names. Unlike the curl installer, these recipes may overwrite existing binaries.

## First run

The examples below use the installed `hs` command. For development, see the [Just equivalents](#run-from-the-checkout-with-just).

Start in a terminal. `hs` lists detected harnesses with counts of portable skills and agents. Choose the place where you maintain the originals using the arrow keys or a number, then press Enter. There is no built-in default. The `>` marks the current choice. On supported terminals the whole row changes color as you move. Unavailable sources show the reason instead of a number: they are empty, invalid or contain only managed or linked items. Arrow keys skip them.

These commands preview without saving a preference or writing to your harnesses:

```sh
hs --version
hs detect
hs --dry-run
```

**A bare `hs` writes files.** If you already use the Python tool, follow [Migration](#migration) before applying. Otherwise run `hs`, choose your source and confirm the proposed sync. Ctrl+C, Esc or declining cancels before saving.

```sh
hs
hs --status
```

The same planner handles preview, apply and status. Repeating an unchanged sync writes nothing. `hs sync` is equivalent to `hs`. `--json` and `--report` select output format, not a read-only mode. See [implementation status](docs/plan/implementation-status.md) for what has actually been tested.

## Reading the output

`just detect` shows one row per harness. **Automatic** means eligible for automatic selection, not verified support. **Manual only** means you must select the target explicitly. **Not found** applies only to the locations checked. On narrow terminals, the path column is hidden.

Sync previews and status group changes by destination. When everything matches, the command succeeds with **Up to date**. Add `--verbose` for per-file plans, full conflict lists and detection evidence. Use `--json` for automation. A preview never writes files.

```sh
just detect --verbose
just dry-run --verbose
just status --json
```

## Select destinations

Automatic selection uses named launchers on `PATH` and desktop metadata candidates. An old configuration directory or a generic `agent` executable alone does not qualify. `hs detect --json` exposes `automatic_candidate`; it does not certify authenticity, native recognition, permissions or delegation. The source is always excluded. Use a trusted `PATH` and review the selected destinations. Explicit targets do not require a launcher and can create missing directories.

```sh
hs --dry-run --target claude-code --target codex
hs --target claude-code --target codex
hs --status --target claude-code --target codex
hs --dry-run --target-root-for cursor=/absolute/cursor --target-root-for pi=/absolute/pi
```

Repeat the same selection for every command. With a single `--target`, `--target-root DIR` overrides its root. With named overrides and no `--target`, only the named targets are selected. `--target-skills-root DIR` selects a separate skill directory for an explicit Codex target. Use absolute paths. On Windows, use native paths and run `hs.exe` from PowerShell.

| Harness       | Default user root                      | Agent output                                                |
| ------------- | -------------------------------------- | ----------------------------------------------------------- |
| `opencode`    | `~/.config/opencode`                   | `agents/*.md`                                               |
| `claude-code` | `~/.claude`                            | `agents/*.md`                                               |
| `codex`       | `~/.codex`                             | `agents/*.toml`                                             |
| `pi`          | `~/.pi/agent`                          | `agents/*.md` for pi-subagents                              |
| `cursor`      | `~/.cursor`                            | `agents/*.md` for the editor, not home agents in Cursor CLI |
| `gemini`      | `~/.gemini`                            | `agents/*.md`, subject to native feature settings           |
| `copilot`     | `~/.copilot`                           | `agents/*.agent.md`                                         |
| `devin-local` | `~/.config/devin` or `%APPDATA%\devin` | `agents/*.md`, Desktop recognition unverified               |

Skills are directories containing `SKILL.md` and supporting assets under `skills/`. Codex uses the shared `~/.agents/skills` instead. On macOS and Linux, skill directories are symlinks. Windows uses verified copies without needing Developer Mode. `--copy-skills` opts into copies for new skills elsewhere. Existing outputs retain their mode. Rerun sync to refresh copies and rendered agent files. Unsupported or incomplete definitions and translation losses are reported. Do not assume hooks, tool permissions, models or automatic delegation transfer.

Pi uses its native `skills/` directory. When Pi settings already point to the source directory, `hs` leaves that entry alone and avoids duplicating those skills. It warns because existing discovery can expose excluded skills. A `pi-subagents` package reference enables agent preparation, not proof of loading. Otherwise agents are skipped unless `--prepare-pi-agents` or `--bootstrap` is explicit. `hs --target pi --bootstrap` can install `npm:pi-subagents@0.65.0`, backs up settings first and checks the package and offline doctor. Normal sync never installs anything.

## Choose a source

After setup, a bare `hs` offers these choices right in the terminal:

```text
What would you like to do?
 > 1) Sync from Claude Code (default)
   2) Use another source once
   3) Import new or updated items into Claude Code
   4) Change my default source
```

Press Enter for the usual sync. A source change that retargets managed outputs needs confirmation. Only independently authored items participate. When a harness also contains copies from an earlier sync, the picker shows the skipped count and pruning is blocked. A temporary override protects your saved default from becoming a destination. To bring back new work, use import instead.

```sh
hs source show                 # report the saved preference
hs source set                  # choose interactively without syncing
hs source set claude-code      # set directly without syncing
hs --source codex --target cursor --dry-run --switch-source
hs source reset                # clear the preference, not the ownership records
```

For automation, JSON, redirected input or CI, there are no prompts. Set a default or supply `--source HARNESS`. Use `--switch-source` to confirm a change from the last applied source in automation. `--source-root DIR` overrides the input location for that run only. A missing configured source is an error, never a silent fallback. The legacy inventory diagnostics alone retain OpenCode as their default format.

### Bring an item back to your default

For example, if Claude Code is your default and you wrote a new skill in Codex:

```sh
hs --import-from codex --dry-run
hs --import-from codex
```

Review the preview before applying. Imports copy portable skill trees and convert compatible agents into editable definitions. Linked, managed and generated inputs are skipped. A name already in use is protected. A later import can refresh the same item from its original harness if the local copy is unchanged. Imports do not prune or change your default. Run `hs` again to distribute imported items to other destinations. The original harness is not overwritten.

OpenCode inventory expects one `opencode.json` or `opencode.jsonc`, canonical plural `skills/` and `agents/`, and supports a limited set of inline agents. Other sources support portable directory skills and a subset of user profiles. Pi agent inputs require a configured extension reference. Project trees, arbitrary discovery aliases, plugin assets, hooks and MCP are outside this sync path. `hs inventory --report` is source-only. The older `--inspect-target`, `--preview-pi` and `--render-target` modes are separate read-only diagnostics, **not** predictions of production writes. Use `hs --dry-run` for that.

## Migration

**No migration flag is required for normal sync.** Stop any scheduled Python writer before applying changes. Choose OpenCode if it holds your originals, then preview and sync as usual. In a checkout:

```sh
just source set opencode
just dry-run
just sync
just status
```

Matching skill links, identical files and matching copies are left alone, not claimed for pruning. For Python-generated agent links, `hs` checks the Python v2 manifest, actual link target and generated file. If the current rendering matches, nothing is rewritten. If only your source has changed, `hs` backs up the verified link and replaces it with the updated native agent file. A tampered file, unexpected link or changed ownership still blocks writes.

New destinations still need real work. For example, Codex's shared `~/.agents/skills` is distinct from Python's `~/.codex/skills`. Old Python caches, stale links, settings and records are not automatically deleted. Never run both writers together.

`hs legacy-inspect --source-root "$HOME/.config/opencode" --home "$HOME"` is an optional read-only diagnostic. `--migrate-python` is only for deliberately converting matching Python agent links and recording matching skills now, rather than leaving them in place. Back up your configuration and review `hs --dry-run --migrate-python --verbose` before doing this.

## Reliability and recovery

Use one state directory for a set of destinations. `hs source show --json` reports it. `--state-dir DIR` must be used consistently. Cooperating writers lock that state directory. A differing unowned file, changed ownership, unsafe parent, source overlap or pending run stops sync. `--workers N` controls simultaneous targets, from 1 to 8, default 4. Operations within a target run in order.

Stale managed outputs remain in place. Review `hs --dry-run --prune` before `hs --prune`. Prune is limited to matching ownership in selected scopes and refused for incomplete source inventory. Status never prunes. `--status` exits 3 on drift. Other exits: 0 success, 2 usage, 3 conflict or error, 4 failed Pi bootstrap. `no_targets` is not proof of synchronization.

Before target changes, `hs` saves a private `backups/<run>/changes.json`, previous manifest when present and replaced or removed content. `item-000000` corresponds to the first operation, and so on. Link backups contain the literal target, not a copy of the source. Keep a separate source backup. Backups are retained until you review them.

If interrupted, stop other writers. Preserve `sync-pending.json`, the referenced backup directory and any `.hs-*` staging objects. Compare the manifest's `last_transaction` with the pending ID and inspect every affected path. A matching ID can indicate publication before cleanup. Otherwise the previous manifest may still be active and some targets may already have changed. Restore verified backups or move uncertain outputs aside manually. Recreating a file changes its identity, so prefer moving a disputed output aside and letting `hs` recreate it from the source. Never mark a foreign output as owned. Only after reconciling the run, archive the pending marker outside state and rerun `hs --dry-run` and `hs --status`. Pi package changes require separate review.

This is not an all-or-nothing transaction. Use trusted user-owned local directories and do not edit the same objects during sync. Publication is staged and verified, but a directory copy replacement has a brief gap and a process can interfere between a check and a filesystem call. See [filesystem notes](docs/plan/publication-evidence.md).

## Development

Use `just --list` for focused checks. For example, `just test ./internal/syncer` or `just test-native -run '^TestSync' ./internal/cli`. The [implementation plan](docs/plan/2026-11-28-harness-sync-go-rewrite-plan.md), [capability matrix](docs/plan/harness-sync-v1-capability-matrix.md), [agent guide](docs/agent-usage.md) and [portable skill](skills/harness-sync/SKILL.md) separate tested file behavior from upstream support.

## Preparing release downloads

From the repository root on macOS or Linux, choose a stable `vMAJOR.MINOR.PATCH` tag and a new absolute output directory. For example:

```sh
just package-release v0.1.0 "$PWD/dist-v0.1.0"
just test-install "$PWD/dist-v0.1.0" v0.1.0
```

The first command builds six versioned binaries and generates `SHA256SUMS`, `install.sh` and `install.ps1`. The second tests a local install using a mock download. Neither command creates a tag or publishes anything. For a release, attach all nine generated files directly to the GitHub Release for the matching tag. Do not upload the installer templates from `scripts/`.
