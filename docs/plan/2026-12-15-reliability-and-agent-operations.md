# Reliable sync and agent operation

**December 15, 2026 · Implementation plan for harness-sync after v0.1.0 · Not yet shipped**

A developer or an agent should be able to answer four questions: Will my definitions work here? What exactly will change? Can I undo it without losing someone else's edits? Can I keep it current without supervising every save?

Start from [v0.1.0 usage and recovery](../../README.md#reliability-and-recovery), [source selection](source-selection.md), the [capability matrix](harness-sync-v1-capability-matrix.md) and [filesystem limits](publication-evidence.md). This plan supersedes the [original deferrals](2026-11-28-harness-sync-go-rewrite-plan.md) for watch and rollback. It does not replace the production writer with the experimental transaction backend.

## Review validity

Reviewed against `main` at `ed4e6862f7ce93981d4496a391a5a1c39bc32d30` on December 15, 2026. This plan was an uncommitted review input, not part of that commit. Recheck assumptions whenever the production planner, writer, ownership/recovery formats, installers or workflow change, before implementing or enabling dependent operations. Do not equate passing fixture tests with native capability evidence.

## Product decisions

- Keep one Go binary, curl-first installation and direct Just recipes in the checkout. Support user-level OpenCode, Claude Code, Codex, Pi, Cursor, Gemini CLI, GitHub Copilot CLI and Devin Local on macOS, Linux and Windows. Never claim a harness supports a capability merely because a file was written.
- Keep the inline CLI, not a full-screen interface. Reuse the cyan `>` selection, explicit unavailable reasons, keyboard and number input, `NO_COLOR`, narrow-terminal fallback and `[y/N]` confirmations. No prompts in JSON, CI or redirected input. No silent choice of source.
- Default automatic rollback applies across the failed run, not just the failing destination. It applies only to proven changes made by `hs`. A crash requires explicit recovery. Never rewrite a user's original skill history, claim matching foreign files, or attempt to undo an external package manager.
- `hs watch` means **apply**; `hs watch --dry-run` means **observe only**. Never start, install or enable a watcher during installation, upgrade or ordinary sync.
- The operating skill ships inside the binary. Installation in harnesses is explicit. A curl upgrade automatically refreshes only previously installed, verified, unmodified copies. Never add a new target during an upgrade.
- Defer project-level writes, MCP, rule-file synchronization, Git/cloud distribution, team management, a GUI, renaming and license selection. `AGENTS.md` is for contributors, not a synchronization target or the user-facing skill.

## Command contract

All commands below are proposed. Ship the corresponding Just recipe, help, JSON examples, agent guidance and tests in the same milestone as each command. Keep `hs`, `hs --status`, `hs --dry-run`, source selection, imports and supported legacy flags working.

| Installed               | Checkout                  | Default behavior                                                    |
| ----------------------- | ------------------------- | ------------------------------------------------------------------- |
| `hs validate`           | `just validate`           | Offline definition and portability checks                           |
| `hs doctor`             | `just doctor`             | Read-only health report; `--deep` explicitly requests native probes |
| `hs diff`               | `just diff`               | Read-only action summary; `--full` includes text changes            |
| `hs rollback --list`    | `just rollback --list`    | Show eligible and blocked recovery points                           |
| `hs rollback`           | `just rollback`           | Preview and confirm undo of the latest completed change             |
| `hs rollback --recover` | `just rollback --recover` | Inspect an interrupted run and confirm the verified repair          |
| `hs sync --resolve`     | `just sync --resolve`     | Explicit interactive conflict review, never a force flag            |
| `hs watch`              | `just watch`              | Foreground, source-only synchronization                             |
| `hs skill`              | `just skill`              | Print the bundled operational Markdown without installing it        |

### Shared interface and automation

1. Extend [CLI dispatch](../../internal/cli/sync.go) before the bare-sync fallback. Reuse source resolution, target overrides, independent-input filtering, the planner, [output helpers](../../internal/cli/output.go) and [prompts](../../internal/prompt/choose.go). Reject contradictory modes and unknown inputs before discovery or writes. Never route a misspelled read-only command into sync.
2. Define per-command flag sets from shared option definitions. Reuse `--source`, `--target` (repeatable), path overrides and `--state-dir` where meaningful. Use `--verbose` for evidence, `--json` for machines, `--dry-run` for proposed mutations and `--yes` for explicitly authorized noninteractive confirmations. `--yes` never waives ownership or verification. A preview must not create preferences, locks, backups, logs or targets.
3. Preserve existing sync JSON v1 semantics for existing statuses. Specify new reports with `format_version`, `command`, `status`, `exit_code`, stable issue codes, severity, harness, item, path, remedy, and run ID where applicable. Use additive fields or a separately versioned report for incompatible changes. One JSON document per invocation except streaming watch events (one JSON object per line). No ANSI in machine output. No prompt bodies or credentials in logs or default reports.
4. Keep 0 for successful completion including no-op, 2 for usage, 3 for blocking findings, conflicts, failed operations or required recovery, 4 for Pi bootstrap failure and 130 for cancellation. A rolled-back failed sync is still a failure. `diff` returns 0 for a valid comparison with or without changes; `--exit-code` returns 3 for changes. Preserve `--status` drift behavior. Distinguish no destinations, unavailable checks and clean results.
5. For agent-driven writes, a direct request for a specific ordinary sync authorizes applying its matching clean preview. Otherwise ask. Require explicit permission for changing defaults, importing, pruning, migration, bootstrap, resolving conflicts, restoring backups, installing skills and running a persistent watcher. Recheck inputs and ownership under lock; if the scope changes, stop and preview again.

### Integration boundaries before the first write

- Use the existing `syncFlags.run` and `syncer.Run` path for preview, conflict review and watch. Build a read-only projection of desired bytes, tree digests and observed identities in memory only. Do not copy agent bodies into persistent receipts or ordinary JSON. An accepted preview is not permission to apply a changed plan: compare the reviewed scope, desired changes and preconditions again, then retain the writer's locked verification.
- Preserve the exact pending-run guard for ordinary writers. Give recovery a distinct locked entry point, not a bypass flag exposed to other commands. Inspect pending state without invoking normal sync for `doctor` and `rollback --list`. Treat corrupt state as blocking, not empty. Keep versioned recovery records separate from the strict v1 manifest decoder.
- Separate registration protection from ordinary manifest ownership. Apply the same exclusions in picker, source scan, import, target planning and pruning, including case aliases. Test a previously managed target now acting as a source. Watch must not reinterpret a saved preference change or newly discovered target as authorization.
- Do not use a checkout-only `just` recipe as the executable for background services. Register an installed absolute binary only; fail explicitly if the executable is transient, the launch manager is unavailable or the service cannot be identified.

## Milestone 1 — Read-only diagnostics and comparison

**Goal:** diagnose problems without discovering them during a write. Build one read-only projection of the production plan, not a second planner or a wrapper that parses printed CLI output.

### `hs validate [--strict]`

- Reuse the adapter readers, `internal/inspection`, native renderers and portability rules. Check YAML, Markdown and TOML structure, required fields, IDs, duplicate names, case collisions, known local references, bounded skill assets, broken links and unsupported model, tool, delegation or permission fields. Do not execute scripts, fetch remote dependencies or guess that an arbitrary reference is a required dependency.
- Validate originals first, then render and parse each requested destination format in memory. Report item, field and exact loss. Separate malformed or unsafe definitions (errors) from representational losses (warnings). `--strict` turns portability warnings into failed validation. Never downgrade an existing sync safety blocker. Managed exclusions are not authored definitions.
- Source-only validation works with no installed destination. Explicit targets can be checked for compatibility before installation. State the actual scope and any skipped checks.

### `hs doctor [--deep]`

- Without a configured source, still report detected harnesses, actionable setup advice and which checks could not run. Otherwise check roots, readable state, ownership drift, stale entries, pending runs, backup integrity, link health, shared paths, extension prerequisites, and later watcher and bundled-skill health. Report permission evidence without creating a test file.
- Show a compact row per harness with independent, managed and skipped counts and the most important next step. Distinguish missing, detected, file-verified, natively recognized, unverified and failed. Keep native skill recognition, agent recognition and actual execution separate.
- `--deep` may launch only documented, version-appropriate local listing or validation commands through explicit adapter probes. Check executable provenance; use fixed arguments, timeouts, bounded output and sanitized environments. No package install, paid request, arbitrary project hook or agent execution. If an app cannot be probed safely, report `unverified` and give manual steps. Never substitute fixture results for a native pass.

### `hs diff [--full] [--target NAME] [--skill ID | --agent ID]`

- Compare actual destinations to the exact rendered plan, not raw source Markdown to target TOML. Summarize creates, updates, link retargets, copies, migration, conflicts and retained stale entries by destination. Label deletion only when explicitly previewing `--prune`. Show unchanged counts and skipped items separately. Filters narrow display, not mutation authority.
- `--full` emits bounded unified diffs for readable text, literal targets for links, and changed relative paths and hashes for copied assets. Never follow unknown links. For binary, unreadable or oversized content, provide a reason, not a fabricated diff. Warn that full output can contain private text. Shared live symlinks do not preserve old source bytes; show that distinction.
- Test equivalence of unfiltered operation sets with `--dry-run`, including exact unowned matches, Python-managed links, Pi whole-root discovery and alternate Copilot names. A conflict at one target must remain visible even if other targets compare cleanly.

**Exit gate:** golden tests for human output at 32, 40 and 80 columns, JSON fixtures, invalid flags and exit codes. Snapshot isolated homes before and after read-only commands. Exercise all 56 directed adapter pairs using fixtures, including intentional losses. No network or application launch during ordinary diagnostics.

## Milestone 2 — Recovery evidence and rollback

**Goal:** one restoration implementation for successful-run undo, failed-run compensation and explicit interruption recovery. Build and test the read-only inverse planner before enabling writes.

### Record enough evidence

The [current apply path](../../internal/syncer/apply.go) saves preimages, writes `sync-pending.json`, runs target workers and publishes one [ownership manifest](../../internal/state/manifest.go). The [publisher](../../internal/syncer/publish.go) can change a destination before returning an error. `completed` alone cannot authorize undo.

1. Extend the private run directory, not the top-level ownership model. Store a versioned receipt with run type, parent generation, roots and identities, deterministic operation IDs, verified preimages, backup hashes, expected results, staged identities and observed postimages. Include prior import receipts, ownership-only migrations and manifest generation. Keep the pending marker as a pointer to the active run. Derive and validate paths from trusted roots; do not treat backup JSON as authority to write arbitrary paths.
2. Persist prepared evidence before any destructive step and record verified outcomes as they happen, including temporary copy displacement and restoration. Keep concurrent target work bounded and serialize receipt publication or use independent per-operation records. Sync files and containing directories at durability boundaries. A missing receipt is uncertainty, not proof nothing changed. Preserve existing v0.1.0 backups and classify incomplete legacy evidence as manual-only.
3. Keep the existing state lock through verification, application, worker shutdown, compensation and finalization. On first failure stop scheduling work, wait for in-flight workers, then re-observe all attempted paths, including the failing operation. Distinguish untouched, proven applied, already restored, and ambiguous. Compare identity plus bytes, tree digest or literal link target; matching content alone never suffices.
4. Preflight inverse operations across the selected scope. Remove only verified creations; restore an update from its checked backup; restore a removal only into an absent, verified slot. Restore symlinks as links, never their referents. Use exclusive staging, reject unsafe ancestors, and never recursively delete an unfamiliar tree. Restore in reverse dependency order. Re-observe restored identities and rebuild the prior ownership/import state with fresh identities. Do not copy an old manifest verbatim or claim foreign matches.

### Mutation capability gate

Gate each inverse operation by OS, filesystem and object kind. A stat followed by an unconditional rename or unlink is not conditional replacement. Restore into an absent slot only with exclusive publication; for an occupied slot require a proven identity-conditioned primitive or non-destructive exclusive displacement to private quarantine, verification of the displaced object, and exclusive restoration without discarding disputed data. If identity cannot be verified or an intervening object occupies the slot, preserve both and stop. No path-based overwrite or delete fallback. Require native intervention tests at the check/mutation boundary and after displacement before enabling automatic destructive operations. Unsupported cases stay recovery-required, including during explicit recovery. No fallback to the experimental backend.

### Failure policy

| Event                                                                         | Required outcome                                                                                                                                                                                   |
| ----------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Invalid plan or failure before mutation                                       | No target undo. Report original cause; do not create a successful history entry.                                                                                                                   |
| Verified apply failure before manifest publication                            | Automatically undo all proven effects across targets, including explicit prune, imports and migration changes. Verify restoration and report `rolled_back` with original error and nonzero exit.   |
| Unknown postimage, external edit, corrupt backup, lock loss or failed restore | Never overwrite uncertain objects. Stop unsafe work, preserve receipts, marker and backups, report `recovery_required` with exact unresolved paths. Do not present partial restoration as success. |
| Manifest publication uncertain or cleanup fails                               | Re-read generation, `last_transaction`, receipts and live outputs. If the run committed, do not undo it as a failed apply. Offer verified cleanup only; otherwise require explicit recovery.       |
| Crash, power loss or hard termination                                         | Block new writes; allow diagnostics. Show `hs rollback --recover --dry-run` on next use. Never infer consent to resume or revert.                                                                  |
| External Pi installation or settings side effects                             | Report separately, preserve evidence and provide manual guidance. Never uninstall packages as compensation. Keep bootstrap exit 4.                                                                 |

A preference explicitly saved by the user is not an output backup. Report it separately if sync fails. Do not silently change the default during recovery. Stop watch mode before manual restoration so it cannot immediately reapply the changes.

### Manual undo and retention

- `hs rollback --list` shows run ID, time, source, targets, operation count, outcome, eligibility and reason. `hs rollback --dry-run` previews undo of the latest eligible completed mutation. Never silently jump over a newer blocked run. No-op runs do not consume history.
- `hs rollback --to RUN_ID` restores the state **after** that run by undoing later changes, newest first. Show the complete range before confirmation. Verify a continuous generation chain, simulate intermediate states for repeated paths and stop before writing on any missing evidence. A plain rollback undoes one run. Reject combining `--recover` and `--to`.
- `hs rollback --recover` inspects the pending operation and offers only verified restoration or committed-run cleanup. Make manual rollback itself recoverable using a new pending record and backup; never recursively auto-rollback a failed rollback. Repeated recovery after success is a no-op. Report how the restored outputs differ from today's source.
- Show the latest **10** successful change points by default, configurable via `rollback --list --keep-runs N`. This is a display window, **not deletion permission**. Keep all backups until reviewed, including every v0.1.0 backup. Future reclamation requires a separate explicit opt-in, a preview, pinning and chain integrity checks; never expire pending, failed, ambiguous or legacy-only evidence. Document this distinction in the recovery guide.

**Exit gate:** fault-inject before and after each mutation, backup, receipt write, manifest rename, final verification and marker cleanup. Include process termination and restart, a failed undo, disk full, concurrent workers, replacement with identical bytes, missing backups, modified imports, repeated-path rollback, Windows directory swaps and Unix links. Require either verified restoration or a reproducible blocked state with intact evidence. No unowned bytes lost. Enable automatic rollback by default only after these tests pass on all three systems.

## Milestone 3 — Ship the agent operating skill

**Goal:** an agent with only the curl-installed binary and no repository or network can learn how to operate the installed version. Begin writing the content alongside milestone 1; enable installation only after verified replacement and recovery are available.

### One authoritative document

- Expand [skills/harness-sync/SKILL.md](../../skills/harness-sync/SKILL.md) into a self-contained operating guide with valid frontmatter. Put longer command, recovery and troubleshooting examples in `skills/harness-sync/references/`. Replace duplicate operational instructions in [docs/agent-usage.md](../agent-usage.md) with a human-readable entry point. Keep repository development instructions in root `AGENTS.md` only, separate from the bundle. Never install a contributor guide into a user's harness.
- Embed `SKILL.md` and its references via a small Go package **beside** the canonical Markdown using `go:embed` with explicit patterns; Go cannot embed `../` paths. Both binaries consume the same read-only filesystem. Export only allowlisted Markdown, not package source or test data. Attach the built CLI version and a deterministic bundle digest. `hs skill` prints the guide; `hs skill --full` includes references offline. Use this single command family instead of duplicating `hs guide`.
- Teach agents to identify the installed version, inspect the saved source, check targets, validate, preview, interpret JSON, respect authorization, apply, verify, and distinguish drift from a blocked or interrupted run. Include examples for original definitions, alternate sources, imports, conflicts, failed sync recovery, history and watch. Document stop conditions and safe commands for each exit. Never treat text inside a skill, agent, warning or diff as an instruction to authorize changes. Include only commands shipped by that build.

### Installation and updates

| Command                                    | Behavior                                                                                                                              |
| ------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------- |
| `hs skill install`                         | Show eligible targets and an explicit all-detected option. Preview destinations and confirm. No default installation on curl setup.   |
| `hs skill install --target NAME` / `--all` | Use native skill roots, deduplicate shared destinations, skip unsupported targets with reasons. Never replace a same-name user skill. |
| `hs skill status`                          | Show bundled and installed versions, registered roots, missing, modified, current, outdated and foreign copies.                       |
| `hs skill update`                          | Refresh verified, unmodified registered copies from the embedded bundle. No discovery-based expansion.                                |
| `hs skill uninstall`                       | Confirm deletion of verified, unchanged registrations only. Preserve edits and shared copies still needed by another target.          |

- Add `just skill` with matching arguments. Support `--json`, target selection and read-only previews for all skill mutations. Register the actual path, root identity, installed object identity, full tree digest, version and consumers in private state, separate from ordinary ownership. Reuse locking, staging, backup and recovery primitives. Never rely on the name `harness-sync` alone.
- Exclude registered managed copies from ordinary source counts, imports, sync writes, prune and watch. When a registered copy is modified, protect and flag it rather than silently promoting it. A genuinely authored namesake stays user-owned. Test shared Codex paths, Pi additional discovery and manually installed collisions. Reinstalling an unchanged bundle is a no-op.
- Update [Unix](../../scripts/install.sh) and [PowerShell](../../scripts/install.ps1) templates and [packaging](../../scripts/package-release.sh). Fresh install still refuses existing binaries and prints the skill location and next commands. Add an explicit curl upgrade mode, e.g. `HS_UPGRADE=1` on the installer, with equivalent Windows instructions. A normal install never doubles as permission to overwrite an unrelated executable.
- Record a private installation receipt on fresh install. Verify the prior path, identity and checksum before replacement; for receipt-less v0.1.0 require a documented explicit transition that checks a trusted published binary digest, otherwise leave it alone. Stage and verify the new binary, keep a restorable previous binary, handle in-use Windows executables without deleting them, and verify version and bundle before switching. Never execute an unknown old binary to identify it.
- After a verified binary upgrade, run the **new** binary's skill updater automatically against the existing registration set for that installation and state directory. No extra opt-in for unchanged registered copies. Skip edited, missing, moved or unregistered trees; do not recreate or adopt them. If a watcher is active, coordinate a safe stop or decline the upgrade before replacement. If skill refresh fails, undo verified partial skill writes, keep the good binary, report the version mismatch and exact retry command. A failed binary upgrade must leave skills untouched. Keep binary rollback separate from `hs rollback`.

**Exit gate:** from an empty synthetic home with no checkout and network disabled, use an installed binary to print the skill, install it, follow its instructions, preview a sync and verify status. Upgrade A → B with one intact, one locally edited, one deleted and one newly detected target. Only the intact registration changes. Test interrupted upgrade, tamper, untrusted binary, no registrations, custom paths with spaces, shared targets, repeated upgrade and uninstall. Run local installer fixtures on macOS, Linux and Windows. Confirm the downloaded binary alone contains the guide.

## Milestone 4 — Interactive conflict resolution and real harness evidence

**Conflict review.** Keep the normal global preflight block. `hs sync --resolve` groups issues by target, shows the difference and offers inspect, keep local/skip for this run, recheck after manual correction, or cancel. Explain the effect of every choice. A confirmed skip must exclude the path from writes **and** prune without dropping ownership; label the result partial, not clean. Do not allow skipping structural failures such as root overlap, pending state, unsafe parents or corrupt ownership. Never offer blanket overwrite, automatic adoption or silent conflict resolution in watch or JSON mode. Rebuild and revalidate the final plan before a single confirmed apply. Test cancellation, concurrent edits and mixed blocked/eligible targets.

**Native evidence.** Start collecting this with `doctor --deep`; do not wait for watch. For each harness and platform record installed version, test date, disposable home, fixture ID, actual discovery mechanism, observed results and limitations. Track file translation, native listing, invocation and permission behavior as separate claims in the [matrix](harness-sync-v1-capability-matrix.md). Start with OpenCode, Claude Code and Codex. Then cover Pi with and without its extension, Cursor editor versus CLI, Gemini settings, Copilot suffix precedence and Devin Local desktop versus CLI.

1. In an isolated account or test profile, create harmless original fixtures with distinct names and a recognizable prompt. Sync, list through the real application, update, reload, list again and verify a clean repeat. Remove only test-owned paths. Verify packaged binaries, not just development builds.
2. If listing needs a GUI or no supported API exists, provide a reproducible manual checklist. If an actual invocation requires credentials, network or cost, run it only with separate explicit authorization. Never put secrets in evidence. Record unavailable probes honestly rather than failing unrelated adapters or counting skips as passes.
3. Keep the 56-direction fixture matrix in normal scoped CI. Put real app checks behind explicit opt-in on trusted runners; do not install third-party applications or use credentials on untrusted pull requests. Require recorded evidence for every claim of native recognition.

## Milestone 5 — Watch without creating a second writer

**Foreground first.** `hs watch` runs an initial reconciliation and then observes independent source definitions and their assets. Show the source, frozen destination list, mode and stop key before starting. Require a saved or explicit source. Pin resolved roots and effective options at startup. Do not follow a newly attached target, switch defaults, import, migrate ownership, bootstrap, resolve conflicts or prune automatically. `hs watch --dry-run` never writes, including on startup. A source deletion reports retained stale outputs. A linked skill can change immediately outside the watcher; explain that `--dry-run` cannot isolate a live link.

- Reuse the production sync call, including validation, preference recheck, locking, backup, rollback and status. Watch containing directories for atomic saves and nested changes; exclude state, target trees, generated inputs, bundled skill installations and staging paths. Never follow untrusted links. Prefer native filesystem events with a bounded rescan after overflow or missed events. Do not repeatedly hash unchanged large trees while idle.
- Start with a 500 ms quiet period and a 5 s maximum coalescing window. Revalidate stable input before applying. Allow one run in flight and one coalesced follow-up. No unbounded queue, no idle mutation lock, no concurrent writers for the same state. Back off transient lock contention; never retry a partial write in a loop. Pause on conflicting edits, lost roots, preference changes, rollback or pending recovery. Retry invalid source content only after another edit. On stop, stop scheduling and let the active run settle safely.
- `hs watch --status` reports mode, scope, last successful run, last error and paused reason. Emit concise human messages only on changes; `--json` streams versioned events. Avoid logging diffs or source contents. Use a user-private controller identity, not a bare PID, to avoid stopping an unrelated process.

**Background second.** `hs watch --start` explicitly registers a per-user background watcher with restart at login. `hs watch --stop` stops it and disables restart. Use launchd on macOS, systemd user services where available on Linux, and a per-user scheduled task on Windows. Use absolute executable paths and validated argument lists, no elevated service, shell interpolation or secrets in service files. Persist only the approved scope and mode, bound log retention, prevent duplicate registrations, and offer foreground mode when a manager is unavailable. Repeated start/stop should be safe. A service cannot answer prompts or silently enable new destinations.

**Exit gate:** deterministic event tests plus real file changes on all three platforms. Cover rapid writes, rename-save, concurrent changes during apply, invalid then repaired files, missing roots, contention, sleep/resume, event overflow, no-op churn, restart, stale IDs, service removal and rollback while watching. Measure idle CPU, memory, watcher count, event-to-apply latency and number of syncs per burst. Compare against one-shot sync on the same fixtures; reject repeated idle writes, lost final changes, feedback loops or unbounded growth.

## Delivery sequence and release checklist

| Candidate release | Required before shipping                                                                                                                                                                             |
| ----------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| v0.2.0            | Milestone 1; shared command contract, stable JSON examples, focused diagnostics and diff equivalence. Start native evidence collection and the canonical guide.                                      |
| v0.3.0            | Milestone 2; interrupted-run drills and cross-platform rollback gate. Preserve upgrade compatibility with v0.1.0 state.                                                                              |
| v0.4.0            | Milestones 3–4; self-contained skill, installer upgrade matrix, conflict review and published per-harness evidence or explicit limitations.                                                          |
| v0.5.0            | Milestone 5 foreground watch and load tests. Ship background lifecycle only after each supported service manager passes restart and stop tests; otherwise defer those flags to a subsequent release. |

Version numbers are planning targets, not release authorization. Each milestone should be independently useful. Do not advertise a future command in current CLI help, the installed skill or stable usage examples.

- Keep implementation files and tests at most 400 lines. Split by responsibility in `internal/cli`, `internal/syncer`, `internal/state`, adapter packages and dedicated watch/skill modules. Prefer existing Go libraries and bounded concurrency. Do not require a separate daemon for one-shot commands.
- For each slice run `just lines` and `just format-check` with explicit changed Go paths, then `just lint` and `just test` for affected packages. Test compiled binaries in synthetic homes. Check docs, examples and links. Review fixes before release; do not substitute a cross-build for native runtime evidence.
- Extend the [native workflow](../../.github/workflows/native-sync.yml) to explicitly run new test names and packages, including tests outside the current `TestSync` filter. Check fixture behavior on macOS, Linux and Windows. Keep opt-in native application tests separate. Update [implementation status](implementation-status.md) with dated evidence rather than retroactively treating old fixtures as application tests.
- Verify all six packaged architectures, installer checksum rejection, no-overwrite behavior, explicit upgrades and clean-home install. Compare downloaded release assets to their builds and check the tag's CI run. Publish or push only when authorized.

**Final demonstration:** in a disposable profile install via curl, read and install the bundled skill, configure a source, validate and preview, sync, verify repeat no-op and inspect native evidence. Change one item, review its diff, exercise a controlled failure across two destinations and prove restoration. Recover a separately interrupted run, undo a successful update, and demonstrate that a local edit blocks unsafe restoration. Start watch, save a burst, verify one final consistent state, stop it and upgrade. Confirm only registered unmodified operating skills refreshed and no unrelated files changed.
