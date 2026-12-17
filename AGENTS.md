# Worktree Guardian Agent Rules

## Purpose

This file defines the repository working rules for humans and AI agents. It is maintained by the user. AI agents must not modify this file unless the user explicitly requests that change.

## Before work

1. Read `PRD.md`, `PROJECT_CONTEXT.md`, `AI_RULES.md`, `TASK.md`, and the relevant architecture or test documents.
2. Inspect the directory structure and run a read-only Git status check.
3. Summarize the requested outcome, feasibility, affected files, risks, and open decisions before making changes.
4. Keep confirmed decisions, proposals, and open questions clearly distinguished.

## Scope control

- Change only files required by the user request.
- Do not claim that a feature is implemented when it is only documented or planned.
- Do not change `PRD.md` or technical decision records unless the user explicitly includes them in scope.
- Do not install dependencies, create branches, create Worktrees, commit, push, or modify remote state unless the user explicitly authorizes the action.

## Git and Worktree safety

- Treat the system Git executable as an external boundary. Pass arguments as structured values and avoid shell string concatenation.
- Never use `git worktree remove --force`, equivalent `-f` forms, repeated force, or forced retries after failure in any product operation or test; do not replace the protected removal flow with direct recursive directory deletion.
- Keep Worktree directory deletion, local branch deletion, and remote branch deletion as independent operations.
- Do not run destructive tests against the user's real repository. Use an isolated Git fixture repository.
- Refuse cleanup when required safety checks cannot be completed or the merge result is not `VERIFIED`. Read-only commands may report `INCONCLUSIVE`; recovery must pass its own Safety checks.
- Preserve Operation Journal and recovery metadata outside the Worktree being removed.

## Documentation and review

- Use `[Confirmed]` only for decisions explicitly confirmed by the user.
- Use `[Proposal]` for design recommendations.
- Use `[Open Question]` for unresolved decisions.
- Record assumptions and residual risks in the relevant document.
- After a requested step, report changed files, verification performed, remaining risks, and the next step.

## Implementation boundaries

- Core Git decisions must be deterministic and independent of an LLM.
- CLI, Core, Safety, Git CLI Adapter, Storage, and future Integration layers must remain separately testable.
- Future MCP and Skills integrations must call the same Core and Safety interfaces as the CLI.
- P0.1 read-only checks must not require cleanup, journal mutation, or recovery modules.
