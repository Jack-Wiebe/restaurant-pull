---
name: pre-commit-review
description: Perform a read-only review of all current worktree changes against HEAD before commit and always suggest a Conventional Commits message. Use when the user requests a pre-commit or working-tree review, or asks whether changes are ready to commit; report only and never mutate files or Git.
---

# Pre-commit review

Review the full worktree against `HEAD`, including staged, unstaged, and untracked files. Follow the hard limits in `AGENTS.md`: use only read-only Git commands and never edit files or perform Git mutations.

- Use `git diff HEAD` for tracked changes and `git status --short` to identify untracked files; read untracked files as part of the review.
- Inspect relevant surrounding code, then compare the changes with the approved plan and acceptance criteria, including required testing evidence and the manual smoke-test checklist.
- Report only. When findings exist, prioritize actionable findings with severity, file and line, why the change is problematic, and the criterion or behavior at risk. Distinguish confirmed blockers from recommendations.
- Confirmed secrets, unmet acceptance criteria, and failing required checks block handoff. Do not report speculative concerns as confirmed facts. If there are no findings, state that and summarize the scope reviewed.
- **Always include a suggested commit message**, even when there are no findings. Use Conventional Commits (`feat:`, `fix:`, `chore:`, `docs:`, `test:`, or `refactor:` prefix, imperative summary, optional short body noting tests and smoke status). Suggest it only; never stage or commit.

Findings within the approved scope may be fixed and reviewed again; a scope change needs a new plan.
