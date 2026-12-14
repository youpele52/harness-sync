# Ship a practical harness sync

**Revised December 14, 2026.** This replaces the earlier release gates. The acceptance test is to install `hs`, run it in a home with supported harnesses, verify the expected skills and agents, and repeat without further changes. No Python, Bash or uv at runtime. Python remains the reference, not a second writer.

## Deliver the working path first

1. Follow the [source selection plan](source-selection.md): ask on first use instead of assuming OpenCode. Share source selection, portable skill classification, translation, target layout and ownership comparisons between preview, apply and status. Select installed candidates conservatively. Show skipped targets and unsupported features. Let users explicitly select targets and override paths. Never write into a source or silently fall back to another one.
2. Link portable skill directories on macOS and Linux. Use verified directory copies on Windows without requiring symlink privileges. Render native Markdown or TOML agents. Keep Pi skills independent of agent support. Only bootstrap a Pi extension on explicit request. Preserve unrelated settings.
3. Lock cooperating writers, preflight every destination, back up changes, publish by exclusive creation or same-filesystem replacement, and verify results. Only update or prune an object matching recorded identity and content or link target. Retain stale items by default. Use bounded target workers. Commit one ownership manifest after success. On uncertainty keep the previous state and evidence, report what needs inspection and stop. No inferred ownership or silent rollback.
4. Provide explicit, read-only Python reconciliation and opt-in migration for matching records. Never modify the Python source, generated cache or manifest. Stop old scheduled jobs before an authorized cutover. Verify the new status and keep backups.
5. Retain all eight harnesses in the [capability matrix](harness-sync-v1-capability-matrix.md), one-run source overrides, persistent source selection and explicit switching. Preserve a documented distinction between file synchronization, installed software, and actual native recognition.

## Reliability acceptance

Use synthetic homes. Check initial sync, asset and agent changes, no-op, drift, source switches, stale items and explicit prune, collisions, missing roots, contention, foreign replacements, interrupted runs and migration. Exercise actual CLI binaries on macOS and Linux and test Windows copies without elevated rights. Cross-compilation is useful but not proof of Windows behavior. Record per-platform limitations rather than declaring untested support. Keep the 400-line source limit, focused formatting, vet, race tests and platform checks.

## Explicit tradeoffs

Assume trusted user-owned local roots and no other writers editing the same files during sync. Use normal OS file operations, check identities immediately before mutation and verify afterward. This is not a database transaction or a defense against hostile local processes. Keep backups and a simple pending-run record. Do not require a hash-linked log, approval IDs, automatic crash recovery, identity-conditional rename syscalls, or certification of unrelated adapters before the first working sync. Earlier [filesystem experiments](publication-evidence.md) explain the remaining race windows. Native tests still matter for each support claim.

See [implementation status](implementation-status.md) for what has actually run. Defer watch mode, cloud sync, MCP, plugins other than explicit Pi bootstrap, instructions, broader project writes and automatic cross-tool rollback.
