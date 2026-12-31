# harness-sync (hs)

**Write your skills and subagents once. Use them across your AI coding harnesses.**

When you use several coding tools, improving a skill in one place can leave an outdated copy everywhere else. Agents are harder to share because each tool expects its own file layout and metadata.

`hs` lets you choose where you maintain the originals. It discovers local destinations, shares portable skills and translates compatible agents into the formats each tool expects. If you create something in another tool, you can import it into your default without switching your workflow.

Supported harnesses: **OpenCode, Claude Code, Codex, Pi, Grok Build (`grok`), Antigravity, Muse Code (`muse`), GitHub Copilot CLI, Devin Local and Oh My Pi (`omp`)**. [Cursor and Gemini CLI are no longer supported](#cursor-and-gemini-cli-are-no-longer-supported). See [native formats and limitations](#select-destinations) for extension requirements and differences between tools.

## Install with curl (recommended)

Install the prebuilt `hs` binary on macOS, Linux or Windows, on x86-64 or ARM64. No Go installation, repository checkout or administrator privileges needed.

The curl installers download the [latest stable release](https://github.com/youpele52/harness-sync/releases/latest). See the [changelog](docs/CHANGELOG.md) for what’s included. To try unreleased features, [run from the checkout with Just](#run-from-the-checkout-with-just). Check `hs version` and `hs --help` before using a release binary.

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
- **Upgrades:** Normal installation never overwrites an existing `hs`. See [verified upgrades](#verified-upgrades) for the new installer.
- **Pin a release:** Replace `latest/download` with `download/vX.Y.Z` using an actual tag. Individual binaries and `SHA256SUMS` are also available on the release page.

### Verified upgrades

Available in installers packaged **after v0.1.0**. The original v0.1.0 installer cannot upgrade itself. Stop `hs watch` and other writers first. Use the same `HS_INSTALL_DIR` as before. If you use a custom `--state-dir`, set `HS_STATE_DIR` to that absolute directory for both installation and upgrades; keep passing `--state-dir` to normal CLI commands.

macOS and Linux:

```sh
curl -fsSL https://github.com/youpele52/harness-sync/releases/latest/download/install.sh | HS_UPGRADE=1 sh
```

Windows PowerShell:

```powershell
$installer = curl.exe -fsSL https://github.com/youpele52/harness-sync/releases/latest/download/install.ps1
if ($LASTEXITCODE -eq 0) {
    $env:HS_UPGRADE = '1'
    try { & ([scriptblock]::Create($installer -join "`n")) }
    finally { Remove-Item Env:HS_UPGRADE -ErrorAction SilentlyContinue }
}
```

The installer checks the downloaded binary's checksum before running it. It verifies the old binary against a private receipt in `.hs-install` beside `hs`, or against the published platform checksum for an original v0.1.0 binary. Unknown binaries, modified installations and downgrades are refused. Previous binaries are retained under `.hs-install/previous-*`; preserve that directory if an upgrade is interrupted.

An upgrade also refreshes unchanged, registered operating skills in that state directory. It does not install into new harnesses, recreate deleted skills, overwrite local edits or sync your other definitions. Check `hs --version` and `hs skill status` afterward. If skill refresh fails, the new binary stays installed. Inspect the error, then retry `hs skill update` or rerun the verified upgrade.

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

Use `just` directly in the checkout. These recipes run local code; `just update` specifically targets the installed binary. After installing with curl, use `hs` from any directory.

| Task                          | Development                        | Installed                          |
| ----------------------------- | ---------------------------------- | ---------------------------------- |
| Discover harnesses            | `just detect`                      | `hs detect`                        |
| Preview changes               | `just dry-run`                     | `hs --dry-run`                     |
| Sync                          | `just sync`                        | `hs`                               |
| Check status                  | `just status`                      | `hs --status`                      |
| Get help with a failure       | `just assist`                      | `hs assist`                        |
| Show assistance preferences   | `just harness show`                | `hs harness show`                  |
| Review recent incidents       | `just assist --list`               | `hs assist --list`                 |
| Check health                  | `just doctor`                      | `hs doctor`                        |
| Validate originals            | `just validate`                    | `hs validate`                      |
| Compare outputs               | `just diff`                        | `hs diff`                          |
| Review conflicts              | `just sync --resolve`              | `hs sync --resolve`                |
| List recovery points          | `just rollback --list`             | `hs rollback --list`               |
| Monitor edits without writing | `just watch --dry-run`             | `hs watch --dry-run`               |
| Read the operating guide      | `just skill`                       | `hs skill`                         |
| Choose a default              | `just source set`                  | `hs source set`                    |
| Show the default              | `just source show`                 | `hs source show`                   |
| Clear the default             | `just source reset`                | `hs source reset`                  |
| Inspect the source            | `just inventory`                   | `hs inventory`                     |
| Preview an import             | `just import-from codex --dry-run` | `hs --import-from codex --dry-run` |
| Check for an update           | `just update --check`              | `hs update --check`                |
| Update the installed CLI      | `just update`                      | `hs update`                        |
| Automatic curl updates        | `just update --auto status`        | `hs update --auto status`          |
| Show version                  | `just version`                     | `hs --version`                     |
| Show help                     | `just help`                        | `hs --help`                        |

**`just sync` can write files.** Use `just dry-run` first. Both versions use the same configuration by default. Pass options directly to the recipe, for example `just dry-run --source opencode --target claude-code`. Run `just --list` for all development commands.

### Updating hs

`hs update` targets the running executable. `just update` targets the installed `hs` on PATH (or a single installation in the Go or default local bin directory), **not** the temporary development executable. These commands are newer than v0.1.0. Use the checkout recipe to inspect an older installation. `hs skill update` only refreshes the operating skill.

- **Go:** `hs update --check` verifies the installed Go package and checkout. `hs update` rebuilds from that checkout into the configured Go bin directory. It does not pull Git commits or change branches. Update your trusted checkout first. If it moved, pass `--source-dir /absolute/path/to/harness-sync`.
- **Curl:** `hs update --check` compares a verified installation with the latest stable release metadata. `hs update` downloads the matching platform binary from the [official releases](https://github.com/youpele52/harness-sync/releases), verifies its size and SHA-256 against GitHub release metadata, then runs the new binary's [verified installer](#verified-upgrades). Missing checksums, prereleases and downgrades are rejected. `--check` never installs anything.
- **Other methods:** use the original package manager. Unknown or changed executables are not automatically replaced.

**If a curl installation of v0.1.3 or earlier cannot update after a restart,** use the curl command with `HS_UPGRADE=1` from [verified upgrades](#verified-upgrades). `hs update` then stops with `installed hs, its receipt or state directory changed`, and automatic updates stop without a message, because the old version mistakes a new disk number for a changed file. The curl command runs the check in the new version, so it needs a release newer than v0.1.3.

**If a sync was also interrupted before the restart,** the upgrade is refused until you recover that sync. Use a second copy of `hs` for this. On macOS and Linux:

1. Install the new release into another folder:

   ```sh
   curl -fsSL https://github.com/youpele52/harness-sync/releases/latest/download/install.sh | HS_INSTALL_DIR="$HOME/hs-recovery" sh
   ```

2. Preview the recovery with the full path, because `hs` alone still runs the old version:

   ```sh
   "$HOME/hs-recovery/hs" rollback --recover --dry-run
   ```

   If you use a custom state directory, add `--state-dir DIR` here and in the next step. Otherwise `hs` checks the default one and may report nothing to recover.
3. Run the same command without `--dry-run` and confirm.
4. Upgrade the original installation with the `HS_UPGRADE=1` command from [verified upgrades](#verified-upgrades).
5. Delete `~/hs-recovery`, including its hidden `.hs-install` folder.

**Automatic updates are on by default for verified curl installations.** After a successful interactive `hs` or `hs sync` with no options that made changes, `hs` checks at most once a day and installs a newer stable release without prompting. It refreshes unchanged registered operating skills, not user-authored definitions. No inventory or local paths are sent. There is no background job. Go builds, previews, no-op syncs, JSON and CI runs do not trigger this. An offline check or a failed upgrade does not change the sync result.

Use `hs update --auto off`, `hs update --auto on` or `hs update --auto status` to control automatic updates. Set `HS_NO_UPDATE_CHECK=1` to suppress them for one process. Manual `hs update` still works when automatic updates are disabled.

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

Interactive summaries group repeated Muse Code delegation warnings by the source rule. Each agent with a named helper list keeps its own list. Use `--verbose` for individual warnings.

Terminal headings use double underlines for titles, single underlines for sections and indentation for deeper guide headings. The hierarchy stays visible without color. Side margins shrink on narrow screens.

Interactive terminals highlight the result, warnings and next steps. Set `NO_COLOR` (even to an empty value) for the same layout without color. Redirected output, automation and dumb terminals use plain text. Pipe `hs skill` or `hs skill --full` to get the original Markdown instead of the terminal view. For scripts, use `--json` or `--report` where supported.

Terminal tables use bold headers. On narrow screens, rows stack with labels so you can still read each value without scrolling sideways.

`just detect` shows one row per harness. **Installed** shows whether a named launcher or desktop app was detected in the locations checked. A config folder alone does not count. **Unknown** means a check was inconclusive. The config path stays blank for undetected harnesses and is hidden on narrow terminals. **Automatic** means eligible for automatic selection, not verified support. **Manual only** means you must select the target explicitly.

Sync previews and status group changes by destination. When everything matches, the command succeeds with **Up to date**. Add `--verbose` for per-file plans, full conflict lists and detection evidence. Use `--json` for automation. A preview never writes files.

```sh
just detect --verbose
just dry-run --verbose
just status --json
```

## Harness Assist

Starting with v0.1.2, a failed operation can offer help from your preferred harness. Run `hs harness show` to check your preference or `hs doctor --assist` to review current issues. From the checkout, use `just harness show` or `just doctor --assist`.

Your saved source is also your preferred troubleshooting harness. A one-time sync or import never changes that preference. `hs harness set` lets you pick a different assistant even if it has no independent definitions. `hs harness set codex` chooses one directly; `hs harness reset` follows the saved source again. Neither command changes the sync source. `hs harness set --method display` puts display first; alternatives are `auto`, `prefill`, `copy-launch` and `copy`. A preference never grants permission to launch or share anything.

| Action                                               | Command                                                         |
| ---------------------------------------------------- | --------------------------------------------------------------- |
| Review the latest failure                            | `hs assist` or `hs assist --last`                               |
| Try another assistant once                           | `hs assist --harness opencode`                                  |
| Display the prompt or copy without launching         | `hs assist --print` or `hs assist --copy`                       |
| Get advice on current health without saving a report | `hs doctor --assist`                                            |
| Review a local report                                | `hs assist show ID --json`                                      |
| Prepare text for another computer                    | `hs assist --portable`                                          |
| Disable future recording or re-enable it             | `hs harness set --history off` or `hs harness set --history on` |
| Clear only diagnostic reports                        | `hs assist --clear` (confirm or pass `--yes`)                   |

**You send the prompt.** Select **Copy prompt and open** once to copy a sanitized line and start your preferred CLI in your home folder, even for an unsaved `hs doctor --assist` report. This is the default when both actions are available. Paste it yourself after any login or trust prompts. Review expanded text before sharing.

Grok Build uses `grok`, never a generic `agent`; Devin Local offers `devin` explicitly as Devin CLI, not Desktop. If copying fails, the menu shows the prompt without launching. An unconfirmed SSH clipboard request still opens the CLI.

A clipboard may be synchronized by your OS; `hs` never reads your previous clipboard. If a launch fails there is no automatic second attempt. A verified draft opens unsent. Clipboard or display remains available when a client, version or home-folder launch is unverified. Never assume a detected executable is suitable for a handoff. Check `hs doctor` for availability.

The initial native draft adapter is restricted to verified OpenCode Desktop 2.6.0 on macOS. Terminal candidates are OpenCode, Claude Code, Codex, Pi, Antigravity (`agy`), Muse Code, Copilot CLI, Grok Build and Oh My Pi. On macOS and Linux, `grok` opens only through the exact links its own installer creates in `~/.grok`. If they differ or `GROK_HOME` is set, it stays on copy/display. The `muse` launcher there is a script that downloads and starts another program. `hs` checks the script, not that program. On Windows it is a `.cmd` file, so Muse Code stays on copy/display. An `omp` launcher that is a link, as some package managers install it, stays on copy/display. Devin Local uses manual handoff until a verified desktop route can select the user's home. Unknown or unsafe installations stay on copy/display. A launch is not a successful repair: the original exit code remains unchanged.

**Machine boundary.** If you SSH from A to B and run `hs` on B, the installation, saved settings and report belong to B. The launch uses B's user home. Direct SSH terminals may offer an explicit OSC 52 client-clipboard request; delivery is unconfirmed. Use display and manual paste when forwarding is unavailable, including ambiguous tmux sessions. For advice on A, transfer only the reviewed portable summary. A does not need `hs` to read that text and cannot use B's ID to fetch its files. Use `--state-dir` consistently. A non-default state root or uncertain local executable uses a self-contained summary instead of a lookup command.

**Privacy.** Failed writes, including conflicts during a requested sync, can retain up to ten sanitized reports in the selected state's private `.assist` directory. Reports expire after seven days and are purged during subsequent history writes. Disabling history does not delete existing reports. Previews and diagnostics keep advice in memory; no-op runs, routine drift and cancellations do not create reports. History is separate from rollback evidence. The report uses fixed categories and selected harness names, not raw stderr, prompts, diffs, tokens or local paths. The original CLI report may still contain private data. Use the `assistance` field rather than sharing the entire output.

Agents should invoke operations with `--json` and set `HS_AGENT=1` when using a terminal. Machine and nested callers get no automatic handoff, clipboard change or recursive launch. See [the operating skill](skills/harness-sync/SKILL.md).

## Inspect before changing files

These commands are available starting with v0.1.1. Each accepts `--json`. They do not select a source interactively: configure one or pass `--source NAME`.

- `hs doctor` reports discovery, independent and managed counts, local problems, interrupted runs and drift. `hs doctor --deep` adds application-specific verification steps. File checks cannot prove agent invocation. By default neither command launches an application. To opt in to a local Claude Code user-agent listing, pass `--deep --claude-sha256 SHA256` with the independently trusted digest of the installed executable. This runs `claude agents`, not a model prompt. The application can read its own configuration; prefer an isolated profile. Unknown listing formats remain unverified. For Oh My Pi, `--deep --omp-sha256 SHA256` lists the synced files that load in a temporary, isolated profile. It does not reflect your omp settings and is unavailable on Windows.
- `hs validate` checks the original definitions, skill trees and known prerequisites. Add `--target codex` or repeat `--target` to render and parse selected translations offline. `--strict` treats portability warnings as failures. Validation does not execute skill scripts.
- `hs diff` uses the ordinary preview planner. `--full` includes private prompt text, literal link targets or changed asset hashes. Avoid sending this output to shared logs. Filter by `--agent NAME` or `--skill NAME`; conflicts still block and remain visible. `--exit-code` returns 3 for differences. `--prune` here previews removals, never performs them.

Use `hs sync --resolve` in a terminal to inspect a local conflict, leave that path untouched, recheck after a manual edit or cancel. It shows the remaining changes before confirmation. Skipped conflicts still return 3 and are not adopted or marked clean. Structural failures, source switches, migration, bootstrap and pruning cannot be bypassed this way.

## Watch a source

`hs watch --dry-run` previews initially and after source saves without creating state. **`hs watch` applies changes immediately** and again after edits. Use `--target` to narrow the destinations. Each run pins its initial source and destinations, coalesces rapid edits and uses the ordinary writer. It never imports, prunes or installs packages. Removing an original leaves stale destinations for explicit review. Unix links can reflect edits instantly, even without a watcher.

Keep the foreground process open. Press Ctrl+C to stop; allow any active sync to finish. `hs watch --status` checks the applying watcher's heartbeat, not read-only previews. `--json` emits one event per line. Stop the watcher before undo or upgrade. If the watcher reports a conflict or an interruption, inspect `hs doctor` and `hs diff` before restarting. No background service is installed.

## Give an agent the operating guide

`hs skill` prints the bundled Markdown. `hs skill --full` adds offline references. Installing the executable alone does not install a skill into a harness. To register a copy, use `hs skill install` interactively, or preview `hs skill install --target claude-code --dry-run` and repeat without `--dry-run` to confirm. `--all` selects detected eligible destinations. Check `hs skill status`, refresh registered copies with `hs skill update` or remove unchanged copies with `hs skill uninstall`. Use `--yes` only when an automated change has been explicitly authorized. Keep the same `--state-dir` for registration and sync.

Registered copies are not user-authored definitions. Local edits are preserved, not silently published as your own work. The [operating guide](skills/harness-sync/SKILL.md) is distinct from repository development instructions.

## Select destinations

**Checkout preview: [Factory Droid and Kiro CLI V3](#factory-droid-and-kiro-cli-v3)** require explicit selection. Neither joins automatic sync or watch, even with its launcher installed.

Automatic selection uses named launchers on `PATH` and desktop metadata candidates. An old configuration directory or a generic `agent` executable alone does not qualify. `hs detect --json` exposes `automatic_candidate`; it does not certify authenticity, native recognition, permissions or delegation. The source is always excluded. Use a trusted `PATH` and review the selected destinations. Explicit targets do not require a launcher and can create missing directories.

```sh
hs --dry-run --target claude-code --target codex
hs --target claude-code --target codex
hs --status --target claude-code --target codex
hs --dry-run --target-root-for grok=/absolute/grok --target-root-for pi=/absolute/pi
```

Repeat the same selection for every command. With a single `--target`, `--target-root DIR` overrides its root. With named overrides and no `--target`, only the named targets are selected. `--target-skills-root DIR` selects a separate skill directory for an explicit Codex target. Use absolute paths. On Windows, use native paths and run `hs.exe` from PowerShell.

| Harness       | Default user root                      | Agent output                                                |
| ------------- | -------------------------------------- | ----------------------------------------------------------- |
| `opencode`    | `~/.config/opencode`                   | `agents/*.md`                                               |
| `claude-code` | `~/.claude`                            | `agents/*.md`                                               |
| `codex`       | `~/.codex`                             | `agents/*.toml`                                             |
| `pi`          | `~/.pi/agent`                          | `agents/*.md` for pi-subagents                              |
| `grok`        | `$GROK_HOME` or `~/.grok`              | `agents/*.md`                                               |
| `antigravity` | `~/.gemini/config`                     | `agents/*.md`                                               |
| `muse`        | `$XDG_CONFIG_HOME/muse` or `~/.config/muse` | [Markdown agents](#muse-code) |
| `copilot`     | `~/.copilot`                           | `agents/*.agent.md`                                         |
| `devin-local` | `~/.config/devin` or `%APPDATA%\devin` | `agents/*.md`, Desktop recognition unverified               |
| `omp`         | `~/.omp/agent`                         | `agents/*.md`                                               |
| `droid`       | Factory user root under the OS home | Markdown in the personal droids collection; explicit only |
| `kiro`        | Absolute `KIRO_HOME` or Kiro user root under the OS home | V3 Markdown output; reads Markdown and inline JSON; explicit only |

Skills are directories containing `SKILL.md` and supporting assets under `skills/`. Codex uses the shared `~/.agents/skills` instead. On macOS and Linux, skill directories are symlinks. Windows uses verified copies without needing Developer Mode. `--copy-skills` opts into copies for new skills elsewhere. Existing outputs retain their mode. Rerun sync to refresh copies and rendered agent files. Unsupported or incomplete definitions and translation losses are reported. Do not assume hooks, tool permissions, models or automatic delegation transfer.

Pi uses its native `skills/` directory. When Pi settings already point to the source directory, `hs` leaves that entry alone and avoids duplicating those skills. It warns because existing discovery can expose excluded skills. A `pi-subagents` package reference enables agent preparation, not proof of loading. Otherwise agents are skipped unless `--prepare-pi-agents` or `--bootstrap` is explicit. `hs --target pi --bootstrap` can install `npm:pi-subagents@0.65.0`, backs up settings first and checks the package and offline doctor. Normal sync never installs anything.

### Factory Droid and Kiro CLI V3

These checkout adapters work offline. Preview each destination before applying. Personal definitions can also affect IDE sessions. A clean preview means the eligible files match, **not** that the CLI has loaded them or enforced their permissions.

```sh
hs --source claude-code --target droid --dry-run
hs validate --source opencode --target kiro
hs diff --source opencode --target kiro
hs --import-from kiro --dry-run
```

- **Respect native defaults and existing user overrides.** `hs` writes definitions, not permission rules, model choices, hooks, project configuration or approval settings. It does not activate a CLI engine. Edited outputs and competing profiles block replacement. Harness Assist offers copy/display only. Install the operating skill explicitly with `hs skill install --target droid` or `--target kiro`; `--all` does not add either registration.
- **Factory Droid:** A plain `worker` becomes `worker-custom`. Mission helpers are reserved, not imported. Custom droids cannot delegate or ask questions. On export, only Oh My Pi and Antigravity can currently receive plain droids with both capabilities removed. A skill disabled in either personal settings layer stays out. `hs` does not rename a skill to get around a disable.
- **Kiro CLI V3:** Use a matching name and filename with an inline prompt. Migrate legacy profiles in Kiro first. A competing JSON profile blocks Markdown publication and restoration. An explicit absolute root takes priority over `KIRO_HOME`. If `KIRO_AGENT_CONFIG_DIR` is set, specify the relevant root explicitly. Resolve that override before importing into a saved Kiro default. `hs` never upgrades a profile or enables inherited resources.
- **Both directions:** Skills are verified copies on every OS, never live links. Plain skills and compatible agents can transfer. Unverified limits, including a strict read-only tool list, can withhold an agent. Manual-only, nested, command-bearing or permission-bearing skills can also be withheld. Existing copies stay put and may still run. Check warnings for shared folders and native overrides.
- **OpenCode agents:** Use an explicit `subagent` or `all` mode for custom agents you intend to share. Built-in overrides, primary-only agents and agents without a mode stay in OpenCode. Their files alone cannot establish that another harness may invoke them with the same limits.
- **Imports and undo:** Syncing back to the original folder leaves imported originals alone, even if they were renamed on import. Use a separate destination folder for each harness. If an old copy conflicts with a withheld item, resolve the warning before syncing again.
- **Incomplete input:** If every item for a selected route is withheld, the whole batch stops with exit 3. With some eligible items, ordinary sync or import can proceed, but `--prune` is blocked. Correct the source and restart a stopped watch. Before undoing changes, stop watch and preview `hs rollback --dry-run`. Use the same build for recovery: older versions may not understand new receipts or saved harness names.

### When names clash

Every harness comes with agents or skills of its own. If yours has the same name, `hs` keeps both: yours becomes `NAME-custom`, only in that harness. If that name is taken, it uses `-custom-2` and so on. Your source and other destinations keep the original name. The preview lists every rename, and `--json` has them in `agent_renames` and `skill_renames`.

| Harness       | Checked version       | Its own agents, for example               | Its own skills, for example      |
| ------------- | --------------------- | ----------------------------------------- | -------------------------------- |
| `opencode`    | 2.6.7                 | `build`, `plan`, `general`, `explore`     | `opencode`, `report`             |
| `claude-code` | 2.1.358               | `general-purpose`, `statusline-setup`     | `code-review`, `run`, `simplify` |
| `codex`       | 0.180.0               | `default`, `worker`, `explorer`           | `imagegen`, `skill-creator`      |
| `pi`          | `pi-subagents` 0.65.0 | `reviewer`, `scout`, `worker`, `oracle`   | `council-mode`, `pi-subagents`   |
| `grok`        | 2.0.25                | `explore`, `plan`, `general-purpose`      | `code-review`, `pdf`, `loop`     |
| `antigravity` | 1.6.5                 | `research`, `browser`, `image-generator`  | `memory`, `theme`                |
| `muse`        | 1.5.5                 | `general-purpose`, `workflow-subagent`    | `doctor`, `plan`, `git`          |
| `copilot`     | 1.0.129               | `explore`, `task`, `code-review`          | `pr-stack`, `github-pr-media`    |
| `devin-local` | 3000.18               | None that can clash                       | `devin-cli`, `upload-secrets`    |
| `omp`         | See [below](#oh-my-pi) | `scout`, `reviewer`, `task`, `sonic`     | None                             |

- **Old files are replaced automatically.** If an earlier `hs` wrote your item under the harness's name, the next sync removes that file and writes the `-custom` one. The preview shows both steps, the old file is backed up, and `hs rollback` undoes them. A file that changed since `hs` wrote it stays, with a warning. Verified links from the older Python tool are replaced too. Any other link into your source stays, with a warning, because `hs` cannot tell who made it.
- A renamed skill is always a copy, even where other skills are links. Rerun sync to refresh it. If its `name:` line cannot be rewritten safely, the error names the file. A skill that `hs` already synced keeps its old name instead, with a warning.
- `hs` warns when your text mentions a renamed skill. It does not change that text.
- Some harnesses also read the folders of others. OpenCode, for example, reads `~/.claude/skills` and `~/.agents/skills`, so it can list both `run` and `run-custom`.
- Names of plain commands do not count. A `plan` skill keeps its name in Claude Code. So do `explore` and `plan` agents, because Claude Code loads them beside its own `Explore` and `Plan`.
- Later versions of a harness may add names that `hs` does not know yet.

### Oh My Pi

**omp keeps its own agents.** Yours get a `-custom` name there [when names clash](#when-names-clash).

- `hs` updates recognized agent references in OpenCode sources and warns about mentions it leaves alone. It does not rewrite text from other sources or scan skills, so check skills that mention a renamed agent.
- omp ships no skills of its own, so skills are never renamed there. omp also reads shared folders such as `~/.agents/skills`. A skill there with the same name but different content appears under a prefixed name.

**Recognized limits are kept or narrowed.** For omp, `hs` reads these fields:

| Source      | Fields                                                                                                                                         |
| ----------- | ---------------------------------------------------------------------------------------------------------------------------------------------- |
| OpenCode    | `tools`, `permission` and `permissions`, in the agent and at the top level of `opencode.json`                                                  |
| Claude Code | `tools`, `disallowedTools`, `permissionMode` and `PreToolUse` hooks                                                                            |
| Pi          | `tools`, `excludeTools`, `allowedAgents`, `allowNestedSubagents`, `maxSubagentDepth` and `extensions`                                          |
| Codex       | `sandbox_mode`, `default_permissions`, `permissions`, `approval_policy`, `web_search`, `tools`, `features`, `mcp_servers`, `apps` and `agents` |
| Grok Build  | `tools`, `disallowedTools`, `capabilityMode`, `mcpInheritance`, `permissionMode` and hooks; `readonly` in old Cursor files                     |
| Copilot CLI | `tools`, `agents`, `github`, `hooks` and tool limits in `mcp-servers`                                                                          |
| Antigravity | `tools`, `inheritMcp` and `mcpServers`; `mcp_servers` in old Gemini CLI files                                                                  |
| Muse Code   | `tools` and `disallowedTools`                                                                                                                  |
| Devin Local | `allowed-tools`, `tools` and `max-nesting`                                                                                                     |

Where omp cannot enforce a limit, `hs` removes the affected tools or MCP servers, or all of them if the field is unclear. `ask` and pattern rules count as denied. A `PreToolUse` hook removes the tools it matches, so one that covers every tool leaves the agent with none. For Copilot CLI, any such hook does this. The summary names the agents with reduced access, and `--verbose` gives the reasons.

These gaps remain:

- Other fields are not checked. `--verbose` lists them as not translated. Examples are Claude Code's `PermissionRequest` hooks and `mcpServers`.
- Limits set outside the agent file are not read, except in `opencode.json`. This includes Claude Code's `settings.json` and Codex's `config.toml`.
- Some denials have no separate omp tool, such as Claude Code's `Skill` or `LS`. `hs` warns and keeps `read`.
- When OpenCode's `external_directory` is denied or set to `ask`, `hs` removes `bash`, `edit` and `write`. `read`, `grep` and `glob` can still reach folders outside the project. A `*` rule alone does not count as an `external_directory` limit.
- omp's `read` tool can also open URLs, even for an agent that was denied web access. `hs` warns about this. Set `fetch.enabled: false` in omp to turn it off for all agents.
- omp adds extension and custom tools to every agent. `hs` cannot limit them per agent.
- Your omp setting `task.agentMcp` replaces a synced agent's MCP limit.
- Synced agents can delegate further only if you raise `task.maxRecursionDepth`, which defaults to 1.
- Settings such as `skills.enabled`, `skills.ignoredSkills` and `task.disabledAgents` can hide synced items.

**Choosing the folder.** `hs` follows `OMP_PROFILE`, `PI_PROFILE`, `PI_CONFIG_DIR` and `PI_CODING_AGENT_DIR` from your environment. It warns if one of omp's user `.env` files may select another folder, without showing the value. Project `.env` files are not checked. Use `--target-root-for omp=DIR` to choose the folder yourself.

`PI_CODING_AGENT_DIR` applies to both Pi and omp. If they share a folder, automatic sync skips omp and explains why. Selecting both explicitly is an error. Set `OMP_PROFILE` to give omp its own folder. Syncing omp into the shared folder would change the files Pi uses.

An `omp` launcher on `PATH` makes omp an automatic destination. After upgrading `hs`, run `hs --dry-run` first. If you stop syncing an agent, omp still loads the old file until you run `hs --prune`.

**Going back to an older hs.** Versions without omp support stop with an invalid-state error if omp is your default source, your last source, your preferred assistant or part of an import. They do not overwrite the state. Before downgrading, choose another default and assistant, then run a sync with it. If you imported to or from omp, keep the newer version. Never edit the manifest by hand.

### Grok Build

`hs` was checked against Grok Build 2.0.25. An installed `grok` becomes an automatic destination, so run `hs --dry-run` first after upgrading.

**Grok keeps its own agents and skills.** Yours get a `-custom` name there [when names clash](#when-names-clash).

- Grok also reads skills from `~/.agents`, `~/.claude` and `~/.cursor`. An original there still replaces Grok's own skill. `hs` warns with the path. Set `GROK_CLAUDE_SKILLS_ENABLED=false` or `GROK_CURSOR_SKILLS_ENABLED=false` to stop this. No setting is known for `~/.agents`.
- Grok also reads agents from `~/.claude/agents`. A synced agent in Grok's own folder comes first. If `hs` ever has to leave an agent out of Grok, it warns when Grok can still load the original. No setting is known that stops this.

**Agents with MCP restrictions are skipped.** In Grok Build 2.0.25's background service, a read-only subagent blocked shell commands and direct writes but could still call a local MCP server even with MCP explicitly disabled. `hs` skips agents whose translated policy would have to block MCP, including agents with a Claude Code tool allowlist. It still syncs skills and other agents.

Check the warnings for older copies and shared originals. Preview `hs --dry-run --target grok --prune` before removing unchanged copies with `hs --target grok --prune`. This does not remove shared originals or disable MCP servers in Grok.

For other agents, `hs` reads the same fields as for [Oh My Pi](#oh-my-pi). Each restricted agent gets a list of allowed tools and a list of denied ones:

- A restricted agent never gets Grok's web fetch, even if the source allows it. No agent gets a tool for asking you questions.
- An agent that may not list folders, such as one denied Claude Code's `LS`, also loses `glob`, because Grok uses one tool for both.
- An agent with MCP access but no mapped tools keeps the to-do list, because Grok treats an empty list as every tool.
- Limits on how deep agents can delegate are not carried over.
- A named delegation list can prevent delegation entirely. The background service rejected even an allowed helper in our test.

`hs` warns for every restricted agent. The background service did not support selecting a main agent with `--agent`. Do not rely on synced limits as a security boundary.

`GROK_HOME` selects another folder and must be an absolute path. As with omp, choose another default source and assistant and run a sync before you go back to an older `hs`.

### Antigravity

`hs` was checked against Antigravity 1.6.5. Its folder is `~/.gemini/config`. An `agy` launcher on `PATH` makes it an automatic destination, so run `hs --dry-run` first after upgrading. The folder alone is not enough. If you only use the Antigravity app, select it with `--target antigravity`.

**Antigravity keeps its own agents and skills.** Yours get a `-custom` name there [when names clash](#when-names-clash).

**Other folders can hide synced skills.** Antigravity also reads skills and agents from `~/.gemini` and `~/.gemini/antigravity-cli`, and skills from `~/.agents`. Skills in the first two come before the ones `hs` writes. For same-name main agents, the synced folder won in Linux tests on 1.6.5 and 1.6.7. `hs` warns with the path.

**Limits are kept or narrowed.** `hs` reads the same fields as for [Oh My Pi](#oh-my-pi) and always writes the full list of tools. Antigravity gives an agent without a list only a few. What an agent can lose there:

- **Search:** Antigravity has no working search tools. An agent that may not run commands can read files but not search or list them. `hs` never adds command access to make up for it.
- **Delegation:** `hs` disables delegation when an agent blocks MCP access or allows only named helpers. Agents with MCP access can still delegate if their source allows unrestricted delegation.
- **Other tools:** No agent gets a tool for web fetch, to-do lists or questions from `hs`. If the source lists one by name, `hs` warns.
- **Default instructions:** A restricted agent runs on its own text, without the sections that Antigravity adds to other agents.

**MCP limits do not carry over to helpers.** In isolated Linux tests with Antigravity 1.6.5 and 1.6.7 and a local Gemini API substitute, `inheritMcp: false` blocked direct MCP calls. Resource tools remained visible but refused access. A helper could still use its own MCP servers, so `hs` also removes `invoke_subagent` from agents that block MCP. Run `hs --dry-run --target antigravity` to preview updates to existing copies. Subscription sign-in was not tested. Do not rely on a synced limit as a security boundary.

**As a source,** Antigravity agents can be `agents/NAME.md` or `agents/NAME/agent.md`. If both exist, `hs` skips that agent and tells you. An agent without `tools` counts as read-only. If `inheritMcp` is missing, the agent gets no MCP servers, because the default is not documented.

### Muse Code

Muse combines filename and content search in one tool. If your agent is allowed only one kind of search, `hs` leaves out both rather than grant the other. When a skipped source definition makes a renamed agent ambiguous, `hs` stops before replacing its last good copy. Fix the skipped definition and preview again.

Sync, watch or import user-defined agents and skills in either direction. `hs` reads [Muse Code agent definitions](https://dev.meta.ai/docs/muse-code/agents/) from the user configuration, not project or command-line overrides. With `muse` as your source, `hs --prune` can now remove unchanged agent copies missing from Muse. Preview with `hs --dry-run --prune` before cleaning up.

**Your Muse settings still apply.** `hs` leaves permissions, hooks and agent capacity alone. Muse resolves same-name definitions in this order: managed policy, `--agents`, trusted project, user (where `hs` syncs), plugins, built-ins. If you edit a synced agent, normal sync reports a conflict rather than overwriting your changes.

**Agent files alone cannot enforce delegation limits.** By default, even an agent with `tools: []` can start helpers. `hs` syncs these agents and warns by name when a ban, named helper list or depth limit cannot be enforced through the file. If that limit is essential, check your Muse policy or select other destinations with `--target`. In isolated Muse Code 1.5.5 tests, helpers inherited the tested read, write, shell and MCP restrictions. An explicit tool list can also remove MCP access.

`hs` was checked against Muse Code 1.5.5, which updates itself. An installed `muse` becomes an automatic destination, so run `hs --dry-run` first after upgrading. On Windows, the folder is `%USERPROFILE%\.config\muse` unless `XDG_CONFIG_HOME` is set. A relative `XDG_CONFIG_HOME` is an error.

**Muse Code keeps its own agents and skills.** Yours get a `-custom` name there [when names clash](#when-names-clash). Muse accepts only lowercase letters and hyphens in agent names, so `python3-expert` becomes `python-three-expert` there. Muse Code also reads skills from `~/.agents/skills`, `~/.claude/skills` and `$CODEX_HOME/skills`. If your original is there too, `hs` warns with the path. A Muse Code setting can turn these folders off; see its documentation.

### Cursor and Gemini CLI are no longer supported

Use `grok` instead of `cursor`, and `antigravity` or `muse` instead of `gemini`. Options and settings that name the old harnesses stop with that message. If one was your default source, [follow these steps first](#if-cursor-or-gemini-cli-was-your-default-source).

Gemini CLI itself still works with an enterprise licence or a paid API key. If you still sync to it or to Cursor, stay on `hs` v0.1.2. If you installed it with curl, run `hs update --auto off` before your next sync, because v0.1.2 can otherwise update itself.

**Remove what `hs` left behind.** Run `hs --dry-run --prune`, then `hs --prune`. Without `--target`, this also cleans `skills` and `agents` in `~/.cursor` and `~/.gemini`. If `GEMINI_CLI_HOME` is set, `hs` also looks for `.gemini` there. It removes unchanged files that `hs` wrote, after a backup, and `hs rollback` can restore them. Files you changed are kept and listed. Your own files, settings, sign-in and history are never touched, and neither is `~/.gemini/config`.

- If you use one of these folders for another harness, repeat that option in the prune command. `hs` skips folders in use, but it cannot recognize a folder that holds only skill links.
- If `hs` would refuse to clean up, for example because it skipped a source file, the warning says what to change first.
- If your source also holds copies that `hs` wrote earlier, `hs --prune` cleans only these old folders. In your other harnesses it removes nothing except old files that get [a new name](#when-names-clash), lists what it kept there, and reports the paths as `kept` in `--json`.
- If `hs` finds no launcher for any harness, for example because you only use the Antigravity app, plain `--prune` cleans nothing. The warning then gives a complete command to copy. For Antigravity it looks like this:

  ```sh
  hs --prune --target-root-for "antigravity=$HOME/.gemini/config"
  ```

- `hs` does not find leftovers in a custom folder. Remove those by hand.
- An operating guide installed there is removed with `hs skill uninstall --target cursor` or `--target gemini`.

#### If Cursor or Gemini CLI was your default source

Move your originals to the harness that reads the same files: Antigravity for `~/.gemini`, Grok for `~/.cursor`. `hs` cannot import them into a harness that already holds its copies, and it moves nothing itself.

1. Stop `hs watch` if it runs, then move only `skills` and `agents`. Settings, sign-in and history stay where they are. On macOS and Linux, for Gemini CLI:

   ```sh
   from=~/.gemini to=~/.gemini/config
   mkdir -p "$to"
   for name in skills agents; do
     if [ -e "$to/$name" ] || [ -L "$to/$name" ]; then
       echo "Already there, not moved: $to/$name"
     elif [ -d "$from/$name" ]; then
       mv "$from/$name" "$to/$name"
     fi
   done
   ```

   For Cursor, change the first line to `from=~/.cursor to=~/.grok`. If you set `GEMINI_CLI_HOME` or `GROK_HOME`, use those folders instead.

   In PowerShell (not tested yet), for Gemini CLI:

   ```powershell
   $from = "$HOME\.gemini"; $to = "$HOME\.gemini\config"
   New-Item -ItemType Directory -Force -Path $to | Out-Null
   foreach ($name in 'skills', 'agents') {
     if (Test-Path -LiteralPath "$to\$name") { "Already there, not moved: $to\$name" }
     elseif (Test-Path -LiteralPath "$from\$name") { Move-Item -LiteralPath "$from\$name" -Destination "$to\$name" }
   }
   ```

   For Cursor, use `$from = "$HOME\.cursor"; $to = "$HOME\.grok"`.

2. If a folder was "already there", move the items inside it one by one. Where both folders have an item with the same name, compare them and keep the one you want.
3. Run `hs source set antigravity`, or `hs source set grok` for Cursor.
4. Run `hs --dry-run --switch-source`, then `hs --switch-source`. This points your other harnesses to the new place. A harness that `hs` does not select by itself still has links to the old folder, which no longer work. Name each one that you synced to before, for example:

   ```sh
   hs --switch-source --target claude-code
   ```

5. If another harness has skills or agents of its own, bring them into your new default. Preview first, then repeat without `--dry-run`:

   ```sh
   hs --import-from claude-code --dry-run
   ```

   This skips the copies that `hs` wrote, and the originals stay in Claude Code. It stops if your new default already has an agent or skill with that name; rename one of them first. Run `hs` afterwards to sync the imported items.
6. Run `hs --dry-run --prune`, then `hs --prune`. `hs --status` should then report no changes.

An Antigravity agent without `tools` counts as read-only, so add `tools` to agents that need more.

**If you still use Gemini CLI or Cursor,** copy instead: replace `mv` with `cp -R`, or `Move-Item` with `Copy-Item -Recurse`. You then have two sets, and `hs` syncs only the new one. Repeat every edit in the old folder. This matters most for `~/.gemini/skills`, because Antigravity prefers a skill there over the one in `~/.gemini/config/skills`.

**Importing instead of moving** works only if `hs` never synced to your new default. If it did, the import stops with "cannot import over managed output", even after you delete the copies by hand.

1. Choose the default, for example `hs source set claude-code`.
2. Preview the import from the old folder:

   ```sh
   hs --import-from grok --source-root ~/.cursor --dry-run
   hs --import-from antigravity --source-root ~/.gemini --dry-run
   ```

3. Repeat the command you need without `--dry-run`. Your originals stay in the old folder.
4. Run `hs --dry-run --switch-source`, then `hs --switch-source`.
5. Run `hs --dry-run --prune`, then `hs --prune`.

Antigravity, Grok, Muse Code and omp translate tool limits from these files. Grok skips agents with MCP restrictions, and Muse agent files cannot enforce delegation limits. For any other default, the import names the limit fields it did not carry over. Check those agents before you use them.

Old Gemini CLI files are read as Antigravity ones, which can narrow them. An agent without `tools` becomes read-only, and old names such as `replace` are left out. Only `tools: "*"` still means every tool.

## Choose a source

After setup, a bare `hs` offers these choices right in the terminal:

```text
What would you like to do?
 > 1) Sync from Claude Code (default)
   2) Use another source once
   3) Import new or updated items into Claude Code
   4) Change my default source
```

Press Enter for the usual sync. A source change that retargets managed outputs needs confirmation. Only independently authored items participate. When a harness also contains copies from an earlier sync, the picker shows the skipped count, and `hs --prune` cleans only old Cursor and Gemini CLI folders. It removes nothing from your other harnesses. A temporary override protects your saved default from becoming a destination. To bring back new work, use import instead.

```sh
hs source show                 # report the saved preference
hs source set                  # choose interactively without syncing
hs source set claude-code      # set directly without syncing
hs --source codex --target grok --dry-run --switch-source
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

Matching skill links, identical files and matching copies are left alone, not claimed for pruning. For Python-generated agent links, `hs` checks the Python v2 manifest, actual link target and generated file. If the current rendering matches, nothing is rewritten. If only your source has changed, `hs` backs up the verified link and replaces it with the updated native agent file. Linked items in your source are left out, as in any sync. A tampered file, unexpected link or changed ownership still blocks writes. The exception is a link under [a name that the harness uses itself](#when-names-clash): `hs` keeps it, warns, and writes yours under the `-custom` name.

New destinations still need real work. For example, Codex's shared `~/.agents/skills` is distinct from Python's `~/.codex/skills`. Old Python caches, stale links, settings and records are not automatically deleted. Never run both writers together.

`hs legacy-inspect --source-root "$HOME/.config/opencode" --home "$HOME"` is an optional read-only diagnostic. `--migrate-python` is only for deliberately converting matching Python agent links and recording matching skills now, rather than leaving them in place. Back up your configuration and review `hs --dry-run --migrate-python --verbose` before doing this.

## Reliability and recovery

Use one state directory for a set of destinations. `hs source show --json` reports it. `--state-dir DIR` must be used consistently. Cooperating writers lock that state directory. A differing unowned file, changed ownership, unsafe parent, source overlap or pending run stops sync. A new disk number alone does not. macOS can assign one after a restart, and Linux is handled the same way. If v0.1.3 or earlier reports `source changed` after a restart, [upgrade first](#updating-hs). `--workers N` controls simultaneous targets, from 1 to 8, default 4. Operations within a target run in order.

Stale managed outputs remain in place, except for old files that a sync [replaces under a new name](#when-names-clash). Review `hs --dry-run --prune` before `hs --prune`. Without `--target`, this also cleans up [old Cursor and Gemini CLI folders](#cursor-and-gemini-cli-are-no-longer-supported). Prune is limited to matching ownership in selected scopes. It is refused if source files were skipped, and cleans only those old folders if the source also holds copies that `hs` wrote. Status never prunes. `--status` exits 3 on drift. Other exits: 0 success, 2 usage, 3 conflict or error, 4 failed Pi bootstrap. `no_targets` is not proof of synchronization.

Before target changes, `hs` saves a private `backups/<run>/changes.json`, previous manifest when present and replaced or removed content. `item-000000` corresponds to the first operation, and so on. Link backups contain the literal target, not a copy of the source. Keep a separate source backup. Backups are retained until you review them.

### Undo and interrupted runs

For new runs the checkout records verified preimages, publication evidence and outcomes alongside backups. On a verified pre-commit apply failure, `hs` attempts to undo the run across destinations. A `rolled_back` sync still exits 3: inspect the original error. If it cannot prove the identity of changed objects, it reports `recovery_required` and keeps the evidence. This is not an all-or-nothing transaction. External Pi package changes, preferences and edits to source files are not reverted. Backups of links preserve the literal link target only.

Stop watch and other writers first. Review these **read-only** commands before confirming any action:

```sh
hs rollback --list
hs rollback --dry-run
hs rollback --to RUN_ID --dry-run
hs rollback --recover --dry-run
```

The list shows ten recent runs by default; `--keep-runs N` changes the display limit, not retention. Ordinary rollback undoes the latest eligible change without jumping past a newer blocker. `--to` restores the state **after** a specified run when every later generation can be verified. For a pending run, use `--recover` instead. It handles a sync that was stopped at any point, and you can run it again if recovery itself was stopped. An interrupted undo still needs manual review. Remove `--dry-run` to review and confirm interactively. Noninteractive mutations require `--yes`; never add it just to silence an error. Verify afterward with `hs diff`.

The new writer keeps displaced objects in the private run backup. Updating or removing an existing object requires a filesystem that supports exclusive moves between the destination and backup directory. If those paths are on different volumes, the operation can be blocked rather than risk overwriting data.

Old v0.1.0 backups lack per-operation receipts and are for manual inspection. Preserve `sync-pending.json`, its backup directory and any `.hs-*` displacement or staging objects if verification is blocked. Do not remove a pending marker or adopt a file by copying an old manifest. Use trusted user-owned local directories and do not run simultaneous writers. See [filesystem limitations](docs/plan/publication-evidence.md).

## Development

Use `just --list` for focused checks. For example, `just test ./internal/syncer` or `just test-native -run '^TestSync' ./internal/cli`. The [reliability plan](docs/plan/2026-12-15-reliability-and-agent-operations.md), [original sync plan](docs/plan/2026-11-28-harness-sync-go-rewrite-plan.md), [capability matrix](docs/plan/harness-sync-v1-capability-matrix.md), [agent guide](docs/agent-usage.md) and [portable skill](skills/harness-sync/SKILL.md) separate tested file behavior from upstream support.

## Preparing release downloads

From the repository root on macOS or Linux, choose a stable `vMAJOR.MINOR.PATCH` tag and a new absolute output directory. For example:

```sh
just package-release v0.1.0 "$PWD/dist-v0.1.0"
just test-install "$PWD/dist-v0.1.0" v0.1.0
```

The first command builds six versioned binaries and generates `SHA256SUMS`, `install.sh` and `install.ps1`. The second tests a local install using a mock download. Neither command creates a tag or publishes anything. For a release, attach all nine generated files directly to the GitHub Release for the matching tag. Do not upload the installer templates from `scripts/`.
