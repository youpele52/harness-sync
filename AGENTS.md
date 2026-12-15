# Developing harness-sync

These are repository instructions. To operate an installed binary, read `hs skill --full` or [the operating skill](skills/harness-sync/SKILL.md).

- Run checkout commands through Just from the repository root. Start with `just --list`. The Go version is pinned in `go.mod`.
- Use isolated temporary homes, explicit state and target roots, and mock launchers for tests. Never run a writing command against a developer's real harness configuration as a smoke test.
- Both executable names use `internal/cli.Main`. Reuse the production sync planner for preview, apply and watch. Keep JSON stable, never prompt in automation, and separate native recognition evidence from filesystem checks.
- Treat receipts, links and configuration as untrusted input. Preserve ownership, no-follow reads, the mutation lock, backups and interrupted-run protections. Do not repair state by deleting markers.
- Keep source and test files within 400 lines. Run `just lines` and `just format-check` with the edited Go paths, then `just lint` and `just test` for affected packages. Verify CLI behavior on supported operating systems; cross-compilation is not native execution.
- Update Just recipes, CLI help, the README and the embedded skill together. See the [reliability plan](docs/plan/2026-12-15-reliability-and-agent-operations.md) for release gates.
