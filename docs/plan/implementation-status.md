# Practical sync status

## Factory Droid and Kiro CLI V3 — offline checkout only

Explicit adapters extend the filesystem matrix from 90 to 132 ordered pairs. The matrix checks copied skill assets, expected agent omissions and repeat status. It does not test native execution. Authenticated agent and permission checks are outstanding for both harnesses. Do not release or enable automatic selection on filesystem evidence alone.

## Muse Code skills — December 30, 2026

- `muse` is a source and target for skills only. The filesystem fixtures now cover all 90 directed pairs across ten harnesses, including omp. They do not run the applications.
- Muse Code agents are not synced yet. Muse Code ignores an invalid agent without saying so, and no command lists the ones it loaded. This waits for a live check that is not approved yet.
- Focused tests cover skipped agents in both directions, a refused `--prune`, agents kept after a source switch, imports, watch, roots, detection and shared folders. They ran on macOS. Linux and Windows builds were cross-vetted, not run.
- Muse Code 1.5.5 on macOS listed the renamed skills beside its own 28 with `skills list --json` in a temporary home. This shows recognition only. No session was run.

## Antigravity in, Gemini CLI out — December 30, 2026

- `antigravity` is a source and target. Gemini CLI is retired in the same way as Cursor. The filesystem fixtures still cover all 72 directed pairs across nine harnesses, including omp. They do not run the applications.
- Focused tests cover renamed items, access translation, both agent file layouts, old Gemini CLI state and files, and cleanup that leaves the rest of `~/.gemini` alone. They ran on macOS. Linux and Windows builds were cross-vetted, not run.
- Antigravity 1.6.5 on macOS listed the generated agents with `agy agents` in a temporary home. This shows recognition only, and skills cannot be listed that way. No session was run, so tool and delegation limits are unverified. The evidence for the MCP limit is one user's report.

## Grok Build in, Cursor out — December 30, 2026

- `grok` is a source and target. Cursor is retired: old state loads, new choices are refused, and `--prune` without `--target` cleans the files `hs` left in `~/.cursor`. The filesystem fixtures cover all 72 directed pairs across nine harnesses, including omp. They do not run the applications.
- Focused tests cover renamed agents and skills, access translation, old Cursor state and files, cleanup, rollback and the launcher links. They ran on macOS. Linux and Windows builds were cross-vetted, not run.
- Grok Build 2.0.25 on macOS listed the generated agents and skills with `grok inspect --json` in a temporary home. This shows recognition only. No session was run, so tool limits, delegation limits and `capabilityMode` are unverified. Recognition on Linux and Windows is also unverified. See the [plan](2026-12-30-harness-lineup-plan.md).

## Oh My Pi — December 30, 2026

- `omp` is a source and target. The filesystem fixtures now exercise all 72 directed pairs across nine harnesses. They do not run the applications.
- Focused tests cover renamed agents, imports, shared Pi folders, root selection, access translation and the isolated probe with a mock launcher. They ran on macOS. Linux and Windows builds were cross-vetted, not run.
- Upstream behavior was checked with omp 19.8.12 on macOS while planning. `TestDoctorOmpNativeRecognition` is opt-in; a skipped run is not a pass. Recognition on Linux and Windows remains unverified. See the [plan](2026-12-30-omp-support-plan.md).

## Development checkout — December 15, 2026

The [reliability plan](2026-12-15-reliability-and-agent-operations.md) builds on v0.1.0. This section distinguishes local implementation from published release behavior.

- `doctor`, `validate`, `diff`, interactive `sync --resolve`, the bundled `skill` commands, rollback receipts, inverse planning and foreground `watch` are implemented locally. The extra 56-pair checks compare filesystem behavior, not application execution.
- New rollback receipts support verified undo, including a continuous range of sync/import generations. Old backups remain manual. The ten-run display window deletes nothing. Unsafe or interrupted manual undo can require manual inspection. Displacements are retained privately under the run backup. Exclusive moves require the state backup and affected outputs to be on the same filesystem; an unsupported move fails rather than falling back to destructive copy/delete.
- The operating skill is embedded, with explicit install and receipt-checked updates. The checkout includes explicit `HS_UPGRADE=1` curl upgrades and automatic refresh of registered, unchanged operating skills. Isolated macOS and Linux tests use local release assets. The Windows PowerShell fixture requires native CI. Background watch registration is gated on native restart/stop evidence; no service is installed.
- Runtime checks used isolated macOS and Linux homes. Windows cross-vet and compilation do not establish native runtime support for these changes. Real agent execution and recognition remain unverified. Keep the results below as historical context, not a pass for this checkout.

## Earlier sync baseline

The [simplified plan](2026-11-28-harness-sync-go-rewrite-plan.md) replaces the earlier experiment as the default execution model. [Usage and migration](../../README.md) describe the public commands. The old transaction backend is not used to write targets.

| Area          | Evidence and limits                                                                                                                                                                                                                                                                           |
| ------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Executable    | Installed into a temporary Go bin directory. A bare `hs` discovered synthetic launchers, synced to temporary homes, repeated without writes, then reported clean status on macOS and Linux arm64.                                                                                             |
| Adapter pairs | The Go CLI fixture exercised all 56 directed combinations of the eight harnesses supported at the time using explicit roots. It checks files, source preservation and repeat status. It uses a separate Codex skill directory and explicit Pi agent preparation where needed. It does not run the harness applications. |
| Ownership     | Focused tests cover managed updates, retained stale entries, explicit prune, same-content foreign replacements, cross-target preflight, interrupted publication, state contention and Python migration.                                                                                       |
| Platform      | macOS race tests and unprivileged Linux container fixtures passed. Windows amd64 cross-build and vet passed. The [native workflow](../../.github/workflows/native-sync.yml) includes all three operating systems. Windows runtime and actual application recognition remain unverified.       |
| Pi            | Package management tests use a fake runner. No real extension was installed. Native recognition and desktop version support still need separate checks.                                                                                                                                       |

The production writer uses a lock, a single pending marker, backups and one final manifest. It deliberately does not rely on the experimental journal, approval digests, or automatic recovery. See [filesystem limits](publication-evidence.md). No live cutover or release was performed.
