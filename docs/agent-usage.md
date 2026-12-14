# Using hs as an agent

Prefer curl for installing a published release. In a checkout, use direct recipes: `just detect`, `just source show`, `just dry-run`, `just sync`, `just status` and `just import-from HARNESS --dry-run`. Append `--json` for machine output. Use `just --list` to find build, test and packaging recipes. Installed users do not need Just.

`hs` and `hs sync` **write by default**, including with `--json` or `--report`. Use a trusted executable and a consistent `--state-dir`. Do not run both Python and Go writers.

1. Run `hs source show --json` and `hs detect --json`. If `source` is empty, require an explicit `--source HARNESS` or ask the user to select a default. JSON and non-interactive sync never choose one. A candidate is not proof of activation. Never infer consent from discovery.
2. Use `hs --dry-run --json` with the intended targets, source and options. Check `targets`, `status`, `operations`, `stale`, `conflicts`, `warnings` and `errors`. Never treat `no_targets` as a clean sync. Check for skipped adapters and unsupported tool policies.
3. Only on authorization, run the same invocation without `--dry-run`. Source switches, migration, pruning and Pi package installation require specific consent. Normal sync recognizes verified matching Python outputs without `--migrate-python`. Do not request explicit conversion just to clear a conflict. Use the [migration guide](../README.md#migration) before changing writers. Never auto-retry a partial sync.
4. Check `completed` and `backup`. Run `hs --status --json` with the same source, paths and targets, without bootstrap, migration or prune. Exit 3 requires investigation. Read [recovery instructions](../README.md#reliability-and-recovery) if there is an interrupted run. Verify recognition separately in each harness.

The sync report is version 1. `planned` means a preview, `synced` means the file operations were verified, `clean` means no drift in checked outputs, and `stale` means ownership records need review. A failed operation may have changed a file even if it is not in `completed`. Do not remove pending markers, stages or backups automatically.

`hs inventory --report` and restricted `--inspect-target` diagnostics are non-authorizing and do not use the normal apply contract. Their experimental publication blockers refer to a stricter protocol. For actual sync use `hs --dry-run`.

To bring independent definitions into the saved default, preview `hs --import-from HARNESS --dry-run --json`. Require approval before applying without `--dry-run`. An import copies rather than links, skips generated outputs and cannot be combined with prune, source switching or migration. Do not retry a conflict by changing the default or deleting an existing definition.
