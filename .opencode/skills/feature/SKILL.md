---
name: feature
description: Plan and implement a new capability or change to existing behavior through the project's human-approved feature workflow. Use when the user asks to add behavior, change existing behavior, build a new capability, or start a concrete feature; loading is not approval.
---

# Feature workflow

Follow the concrete change workflow and hard limits in root `AGENTS.md`, and read `GLOSSARY.md` when present. Loading this skill is not approval for implementation.

1. Inspect relevant code, tests, documentation, and domain language. Use the `AGENTS.md` Interview method, including the question picker and its Dig deeper option, to clarify users, behavior, edge cases, and acceptance criteria.
2. Write a proportionate plan before editing. Include acceptance criteria, test approach, likely files/seams, and relevant risks. Every feature includes testing: code changes need automated red-green tests; docs/config-only changes use deterministic checks where available plus the manual smoke checklist. Recommend `/testing` only if the skill is installed and a focused test-infrastructure assessment would help; ask before using an optional helper.
3. Wait for explicit approval of the plan before editing files or creating plan-dependent documentation. Then record the approved task in the local tracker as described in `AGENTS.md`; ask before initializing missing planning files.
4. Implement sequentially with small red-green TDD slices within the approved scope. Mirror remaining Slices into harness session todos when available, and update the tracker at checkpoints.
5. Update a useful root `TESTING.md` when the approved work changes testing guidance or setup. Run the required checks, complete the read-only worktree review and handoff required by `AGENTS.md`, and always provide test results, a manual smoke-test checklist, and a suggested Conventional Commits message. Never run Git-mutating or database migration commands.
6. Update the tracker completion entry only after the user confirms completion.

Treat prototypes as early feature work. Do not create a separate prototype branch or bypass the feature plan and approval gates.
