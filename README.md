# harness-sync

Maintain your skills and subagents in one place. `hs` syncs them one way to other local harnesses. OpenCode is the default source. Both `hs` and `harness-sync` are standalone Go binaries. Normal sync does not require Python, Bash, uv, or a running harness.

## Install and run

From this checkout with the Go version in `go.mod`, check for an existing command named `hs` before installing. Go installs into `GOBIN` or the `bin` directory under `GOPATH`. Put that directory on `PATH`.

```sh
go install ./cmd/hs
hs detect
hs --dry-run
hs
hs --status
```

**A bare `hs` writes files.** Use `hs --dry-run` first. The same planner handles preview, apply and status. Repeating an unchanged sync writes nothing. `hs sync` is equivalent to `hs`. `--json` and `--report` select output format, not a read-only mode. Use `just install` to install both binary names.

If you already use the Python tool, read [Migration](#migration) before applying. See [implementation status](docs/plan/implementation-status.md) for what has actually been tested.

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

```sh
hs source show --json
hs --source claude-code --target opencode --switch-source --dry-run
hs source set claude-code
hs --target opencode --switch-source --dry-run
hs --target opencode --switch-source
hs source reset
```

`source set` and `source reset` change only the preference. `--source` overrides it once. `--source-root DIR` selects that harness's configuration location. Changing a previously applied source or root identity requires `--switch-source`. Use independently authored inputs, not a destination with managed outputs. A switch does not remove old files automatically. When changing source, include all affected targets. Use a separate Codex skill root if Pi is the source to avoid writing into Pi's shared discovery surface.

OpenCode inventory expects one `opencode.json` or `opencode.jsonc`, canonical plural `skills/` and `agents/`, and supports a limited set of inline agents. Other sources support portable directory skills and a subset of user profiles. Pi agent inputs require a configured extension reference. Project trees, arbitrary discovery aliases, plugin assets, hooks and MCP are outside this sync path. `hs inventory --report` is source-only. The older `--inspect-target`, `--preview-pi` and `--render-target` modes are separate read-only diagnostics, **not** predictions of production writes. Use `hs --dry-run` for that.

## Migration

Stop Python sync jobs and back up your configuration and Python state before changing writers. Use the same user home and configured roots as the existing installation. For a first cutover, select only the original targets.

```sh
hs legacy-inspect --source-root "$HOME/.config/opencode" --home "$HOME" --json
hs --dry-run --migrate-python --target claude-code --target codex --target pi
```

Review all paths and warnings. Only after approving those changes, repeat the second command without `--dry-run`, then check `hs --status` with the same targets. Use normal `hs` without the migration flag afterward. Never resume the old writer against those targets.

Migration requires the complete Python v2 manifest and existing Claude Code, Codex and Pi roots. It explicitly records matching skill links and replaces matching generated-agent links with native files after checking recorded targets and generated hashes. It does not import unrecorded objects or prove past identity. Old `.codex/skills`, old generated files, stale Python links and Python state are **not removed**. Review leftovers separately. A conflicting new shared Codex destination blocks writes. The legacy report is diagnostic, not consent.

## Reliability and recovery

Use one state directory for a set of destinations. `hs source show --json` reports it. `--state-dir DIR` must be used consistently. Cooperating writers lock that state directory. A foreign file, changed ownership, unsafe parent, source overlap or pending run stops sync. `--workers N` controls simultaneous targets, from 1 to 8, default 4. Operations within a target run in order.

Stale managed outputs remain in place. Review `hs --dry-run --prune` before `hs --prune`. Prune is limited to matching ownership in selected scopes and refused for incomplete source inventory. Status never prunes. `--status` exits 3 on drift. Other exits: 0 success, 2 usage, 3 conflict or error, 4 failed Pi bootstrap. `no_targets` is not proof of synchronization.

Before target changes, `hs` saves a private `backups/<run>/changes.json`, previous manifest when present and replaced or removed content. `item-000000` corresponds to the first operation, and so on. Link backups contain the literal target, not a copy of the source. Keep a separate source backup. Backups are retained until you review them.

If interrupted, stop other writers. Preserve `sync-pending.json`, the referenced backup directory and any `.hs-*` staging objects. Compare the manifest's `last_transaction` with the pending ID and inspect every affected path. A matching ID can indicate publication before cleanup. Otherwise the previous manifest may still be active and some targets may already have changed. Restore verified backups or move uncertain outputs aside manually. Recreating a file changes its identity, so prefer moving a disputed output aside and letting `hs` recreate it from the source. Never mark a foreign output as owned. Only after reconciling the run, archive the pending marker outside state and rerun `hs --dry-run` and `hs --status`. Pi package changes require separate review.

This is not an all-or-nothing transaction. Use trusted user-owned local directories and do not edit the same objects during sync. Publication is staged and verified, but a directory copy replacement has a brief gap and a process can interfere between a check and a filesystem call. See [filesystem notes](docs/plan/publication-evidence.md).

## Development

Use `just --list` for focused checks. For example, `just test ./internal/syncer` or `go test -run '^TestSync' ./internal/cli`. The [implementation plan](docs/plan/2026-11-28-harness-sync-go-rewrite-plan.md), [capability matrix](docs/plan/harness-sync-v1-capability-matrix.md), [agent guide](docs/agent-usage.md) and [portable skill](skills/harness-sync/SKILL.md) separate tested file behavior from upstream support.
