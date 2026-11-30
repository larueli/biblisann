# Working with AI agents

Tool-neutral rules are in `AGENTS.md`. This page explains roles, models, parallel work and switching tools (Claude Code and Codex).

## Roles and model mapping

Role instructions are written once in `docs/agents/roles/`. The files in `.claude/agents/` and `.codex/agents/` are thin wrappers that point to them and set the model.

| Role | Job | Claude Code | Codex |
|------|-----|-------------|-------|
| planner | Plans a slice, drafts ADRs, splits tasks. No feature code. | `opus` | `gpt-6.2-sol`, high effort |
| implementer | Builds one task, tests first, small diff. | `sonnet` | `gpt-6.1-terra`, medium effort |
| security-reviewer | Read-only review of risky changes. | `opus` | `gpt-6.2-sol`, high effort |
| explorer | Read-only repo search and summaries. | `haiku` | `gpt-6-luna`, low effort |
| docs-writer | User and developer docs, i18n docs. | `sonnet` | `gpt-6.1-terra`, medium effort |

These are the five repository-defined roles, in addition to any built-in agents the tool provides:

- **Explorer** (`explorer`): read-only repository searches, architecture questions and impact analysis; returns concise findings with file locations. Use for a broad search, not a quick lookup.
- **Planner** (`planner`): plans a slice or non-trivial feature, updates the roadmap and handoff, and drafts ADRs. It does not implement feature code.
- **Implementer** (`implementer`): implements one defined roadmap task, including tests, documentation, handoff and checks. Assign a bounded task and ownership of files when others work concurrently.
- **Security reviewer** (`security-reviewer` in Claude, `security_reviewer` in Codex): read-only review of a diff or package, with severity, locations, fixes and a verdict. `AGENTS.md` requires this review before merging changes to auth, authorization, MCP, safe HTTP, secret handling, the Dockerfile, deployment or GitHub workflows.
- **Docs writer** (`docs-writer` in Claude, `docs_writer` in Codex): maintains developer and user documentation, verifies documented behavior, and keeps translations aligned when applicable.

### Launching a subagent

Start Claude Code or Codex in the checkout you want to use and ask the main agent in natural language. For example:

```text
Use the explorer subagent to identify where library permissions are checked. Report file locations; make no edits.
```

```text
Use the security reviewer subagent to review the current diff before merging. Report findings with file locations.
```

Give the subagent a specific goal, relevant context and expected result; for parallel editing, assign non-overlapping files. The main agent launches it, receives its result and integrates the work. Availability, permissions and whether delegation is automatic depend on the tool and session; explicitly naming the role is the clearest way to request it. A subagent has its own context, but normally works in the session's checkout. It does not automatically create a separate worktree. Subagents consume usage themselves, even when they reduce the main conversation's context.

Tier equivalence used here (a judgment by price and positioning, not a benchmark result):

| Claude | Codex |
|--------|-------|
| Fable | `gpt-6.2-astra` |
| Opus | `gpt-6.2-sol` |
| Sonnet | `gpt-6.1-terra` |
| Haiku | `gpt-6-luna` |

Notes:

- The top tier (Fable, Astra) is not a default seat. Escalate to it for the hardest work: the OAuth authorization server, the permission model, the data model, and a second security review of `internal/auth` and MCP authorization (`codex -m gpt-6.2-astra`).
- There is no plain `gpt-6.2` ID. GPT-6.2 exists as `gpt-6.2-astra` and `gpt-6.2-sol`. Terra is still on the 6.1 generation (`gpt-6.1-terra`, Codex CLI 0.159.0 or later) and Luna on the 6 generation (`gpt-6-luna`). Run `/model` in Codex to see what your account offers.
- If a Terra task fails review twice, rerun it on Sol instead of iterating.
- Re-check the equivalence after the first slice by comparing review findings per model, and adjust the wrapper files if it does not hold.
- Model IDs change often. Check the project config and wrappers when updating this table.

## Parallel work and optional worktrees

An agent can work in the checkout where it starts. For parallel sessions that edit different tasks, separate worktrees and branches isolate their changes:

```bash
NAME=0-config make task                  # creates ../biblisann-wt/0-config on branch feat/0-config
NAME=0-config AGENT=claude make task     # creates it and starts claude there (or use codex)
```

Without `AGENT`, start a session yourself in the printed directory. Launch each session in its intended worktree. Worktrees share Git history but have separate files and branches. Coordinate changes to shared files and integrate the branches after review. Agents in the same checkout share changes immediately, so assign non-overlapping files and coordinate tests and Git operations.

- Hooks installed by `make hooks` live in the shared Git directory and apply to every worktree.
- After merging, remove a worktree you created with `git worktree remove ../biblisann-wt/<name>` and, if appropriate, `git branch -d feat/<name>`. Never delete a worktree you did not create.

## Typical flow for one task

1. **Plan** (planner, once per slice): tasks in `docs/roadmap.md`, ADRs for new decisions.
2. **Implement** (implementer): one branch, tests first, `make check` green, handoff updated.
3. **Review** (security-reviewer for risky paths, and a review by the *other* tool for anything non-trivial, see `docs/prompts/review.md`).
4. **Human merges** after reading the diff.

## Claude Code

- `.claude/settings.json` sets `opusplan`: Opus plans, Sonnet executes.
- Subagents have their own context; give them a self-contained brief. The wrappers restrict tools for some roles, including the read-only explorer and reviewer. Claude Code supports nested delegation subject to tool access and depth limits.
- Worktrees are optional; see "Parallel work and optional worktrees" above.
- Claude Code also has `claude --worktree <name>` (`-w`), gives each desktop-app session its own worktree, and lets a custom subagent set `isolation: worktree` in its frontmatter. Use the last one only for parallel subagents that edit disjoint files.

## Codex

- `.codex/config.toml` sets the default model and agent limits. Project config is only loaded for trusted projects.
- Custom agents are `.codex/agents/*.toml` with `name`, `description`, `developer_instructions`, optional `model` and `model_reasoning_effort`. Sandbox and approval settings are inherited from the parent session; set them there. The role wrappers request read-only behavior where appropriate; they do not independently enforce a separate sandbox.
- Use subagents selectively: each adds context and can increase token usage. The project config sets a concurrency limit of four; it is a ceiling, not a request to start four agents. Session settings and available tooling can impose other limits.

For current Claude Code behavior, see the [subagent documentation](https://code.claude.com/docs/en/sub-agents).

## Switching tool when a usage cap is hit

1. Get `make check` green or stash the work, commit on the feature branch.
2. Update `docs/HANDOFF.md` (done, in progress, next, gotchas).
3. Start the other tool in the same worktree with `docs/prompts/switch-tool.md`.

## Cost control

- Codex defaults to low reasoning effort in this project; increase it for difficult tasks. The configuration alone cannot establish token usage.
- Keep the expensive model for planning and review. Do not let it grind through implementation.
- Prefer many small tasks with a clear checklist to one long session.
- Use the explorer for broad searches when a separate context is worthwhile; handle small searches directly.
