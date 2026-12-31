# Using harness-sync as an agent

For installed users, run `hs skill` to read the self-contained operating guide shipped with that exact binary. `hs skill --full` also prints offline command and recovery references. The embedded guide is authoritative for safe operation; do not rely on contributor instructions or a checkout that may not be present.

In JSON reports, `agent_renames` lists agents that need a different name in one target, such as `reviewer-custom` in Oh My Pi and Pi. `skill_renames` does the same for skills, such as `code-review-custom` in Claude Code and Grok Build. This applies to every harness. `operations` can then include a `remove` for the unchanged file that an earlier `hs` wrote under the old name, even without `--prune`. Warnings that contain `access reduced` name agents with fewer tools than the source in Antigravity, Grok, Muse Code or omp.

Muse Code syncs and imports agents and skills in either direction. Check `agent_renames` for built-in names and spelled-out digits. Review `warnings` for agents whose delegation limits Muse cannot enforce: these agents are still synced. With `muse` as the source, preview `--prune` before removing unchanged agent copies missing from Muse.

`cursor` and `gemini` are no longer accepted as harness names; use `grok` instead of `cursor`, and `antigravity` or `muse` instead of `gemini`. Old settings and records still load, and a `note` or `notes` field says when they name a retired harness. If the user's originals are still in the old folder and block a sync or import, `errors` has a second line that names that folder and where to move `skills` and `agents`. `hs` never moves them. `kept` lists files that `--prune` or `--status` left alone because the source also holds copies that `hs` wrote, so it cannot tell whether they are still wanted. A prune that only kept such files has the status `stale` and exit code 0.

In a source checkout, use `just --list` to discover current recipes and see the root `AGENTS.md` for contributor workflows. Avoid duplicating repository-development policy in the installed skill.
