# Failure and recovery

Do not remove state markers, stages, backups, receipts, or journal files. First preserve the complete command, exit code, JSON report, and `hs --status --json` output for the same scope. Do not retry a partial write or run another writer while state may be pending.

For an interrupted operation, use `hs rollback --list` and `hs rollback --recover --dry-run` only if those commands are present in this build's help. Recovery continues from recorded steps, so an interrupted recovery can be run again. An interrupted undo of a finished run still needs manual review. Read the full range and eligibility explanation. A dry run is not authorization. Apply rollback only with explicit user approval; do not combine recovery and a target rollback, and do not manually restore files while watch or another writer might be active.

If the status is blocked, evidence is missing, a backup is modified, or the destination identity differs, stop and retain all evidence. Report the exact blocker and ask the user to choose a recovery path. A skill copy that is modified or unregistered is foreign/user-owned: preserve it. An update failure must not prompt repeated writes.

`rolled_back` after a sync failure means compensation ran; the original operation still failed. `recovery_required` means evidence was retained. A backup of a skill link preserves its target, not a version of the original directory. For a verified, completed change, `hs rollback --to RUN_ID --dry-run` previews restoration to the state after that run. Never cross a missing or unverified generation. Only after explicit authorization for the exact range, replace `--dry-run` with `--yes`. Inspect `hs diff --json` afterward; restored outputs can differ from the current source.
