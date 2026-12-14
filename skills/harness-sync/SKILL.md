---
name: harness-sync
description: Preview, synchronize and check portable skills and subagents across local harnesses with hs.
---

# Harness sync

Prefer curl for installation. From a checkout, use `just help`, `just detect --json`, `just dry-run --json`, `just sync` and `just status --json`. Use `hs` directly after installation.

Read `docs/agent-usage.md` and `hs --help` before acting. A bare `hs` writes, including in JSON mode. Start with `hs detect --json` and `hs --dry-run --json`. Confirm source, target paths and conflicts. Apply only as authorized, then check `hs --status --json`. Do not infer native activation from file creation. Do not run the legacy Python writer alongside Go or automatically prune, install extensions, migrate ownership or clear interrupted state.
