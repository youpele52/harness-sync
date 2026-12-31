# Command examples

Preview an explicit offline destination or an import into the saved default:

```sh
hs --source claude-code --target droid --dry-run
hs validate --source opencode --target kiro
hs --source opencode --target kiro --dry-run
hs --import-from kiro --dry-run
```

Kiro requires V3. Both routes use independent skill copies. If all definitions are withheld, or a requested prune would act on incomplete input, exit 3 stops the batch. Correct the input before restarting watch.

These examples are previews unless explicitly marked. Replace names and paths only after inspecting `hs detect --json` and `hs source show --json`.

In the human `hs detect` table, Installed means a launcher or desktop candidate was found, not that native support was verified. Undetected harnesses have no displayed config path. Use `--verbose` for checked locations.

```sh
hs version
hs detect --json
hs source show --json
hs validate
hs --dry-run --json --source claude-code --target opencode
hs --status --json --source claude-code --target opencode
hs inventory --report
hs diff --json --source claude-code --target opencode
hs --import-from opencode --dry-run --json
```

Preview Oh My Pi, Grok Build, Antigravity or Muse Code and check `agent_renames` and `skill_renames` before applying:

```sh
hs --dry-run --json --source claude-code --target omp
hs --dry-run --json --source claude-code --target grok
hs --dry-run --json --source claude-code --target antigravity
hs --dry-run --json --source claude-code --target muse
hs --dry-run --json --source muse --target omp
```

A renamed agent appears as `{"target":"omp","source_name":"reviewer","name":"reviewer-custom","reason":"native_agent","destination":"..."}`. Entries in `skill_renames` have the same fields, with the reason `native_skill`. Other reasons are `reserved_name` and `original_name`, which restores the name an import changed. A `remove` operation for the old name can come with a rename, without `--prune`; `hs rollback` restores that file. `hs diff --agent reviewer` finds the renamed file. `hs doctor --deep --omp-sha256 SHA256` runs omp in a temporary profile; use it only with a digest the user trusts and their approval.

Preview the removal of files left in the old Cursor and Gemini CLI folders, or an import of the user's own files from there:

```sh
hs --dry-run --prune --json
hs --import-from grok --source-root ~/.cursor --dry-run --json
hs --import-from antigravity --source-root ~/.gemini --dry-run --json
```

The first command covers every selected destination too. With `--target`, the old folders are left alone. An import stops if `hs` already wrote an item with that name into the default, or if the default is the harness named in the command. If `errors` then has a second line about the user's own skills or agents, they have to be moved first; the README has the steps. Do not move them without approval.

To apply, repeat the reviewed preview without `--dry-run`, only after the user authorizes those exact inputs and destinations. Check the result; never infer that a failed command changed nothing.

In a source checkout, use `just` recipes instead of copying repository commands into an installed environment. `just dry-run --json`, `just detect --json`, and `just status --json` are previews/reads. `just sync` writes by default. `hs skill install --target NAME --dry-run` previews installation; actual skill installation requires an explicit confirmation. `hs skill update` and `hs skill uninstall` affect only verified registrations and require confirmation. Do not use any command absent from `hs --help` for this installed version.

## Watch and rollback

Watch is a live writer, not a background-safe preview. Inspect `hs watch --help` first. Use `hs watch --dry-run` only when explicitly supported, keep the same approved source and fixed destinations, and stop with Ctrl+C before changing inputs manually. Do not start a second writer, infer authorization from a saved watch scope, or allow watch to expand targets. `hs watch --status` is read-only when available; stop and inspect any paused or failed state.

For history, use `hs rollback --list` before `hs rollback --dry-run`. Review run IDs, eligibility, and the complete affected range. A preview is not permission. Only use a specific rollback or recovery operation after the user authorizes it; stop when any receipt, backup, marker, or current destination differs from the recorded evidence.

## Installer upgrades

Use `hs update --check --json` to check the installation method. `hs update` rebuilds a Go installation from its trusted checkout; for a verified curl installation it downloads and installs the latest stable binary after size and SHA-256 verification. Check `hs update --auto status` for the automatic update policy. Automatic updates default to on after an interactive sync that made changes, never during a JSON or preview run. Do not upgrade without explicit authorization. Stop active watchers first. Installers newer than v0.1.0 use `HS_UPGRADE=1` to verify the existing binary and refresh only unchanged registered skills. Use the correct installation and state directories. Check `hs version --json` and `hs skill status --json` afterward. A failed refresh can leave a successfully updated binary. Never delete a receipt, replace a modified skill, or run an unrelated sync to repair an upgrade.

## Troubleshooting without a second agent

`hs harness show --json` reports the effective assistance preference separately from the sync source. Use `hs assist --list --json` and `hs assist show ID --json` only for the requested incident, on the same host and with the original `--state-dir`. `hs doctor --assist --json` returns current in-memory advice. `hs assist --portable` prints a summary suitable for user review, not permission to transmit it. A missing or expired ID is not a reason to search another user's state directory. Never use a handoff to suppress the original exit status.
