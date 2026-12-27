---
name: chore
description: Plan and carry out behavior-preserving maintenance in an app or developer tool with testing and a smoke checklist. Use when the user asks to refactor without behavior change, clean up, update docs or configuration, or perform maintenance; loading is not approval.
---

# Chore workflow

Follow the concrete change workflow and hard limits in root `AGENTS.md`, and read `GLOSSARY.md` when present. Loading this skill is not approval for maintenance work.

1. Confirm that the requested work is intended to preserve behavior. If behavior should change, reclassify as a feature or bug and get approval for the new path.
2. Inspect the relevant code, tests, project conventions, and any affected dependency or tooling configuration. Use the `AGENTS.md` Interview method, including the question picker and its Dig deeper option, to clarify boundaries and how behavior preservation will be verified.
3. Present a proportionate plan with acceptance criteria, verification checks, likely files/seams, and risks, and wait for explicit approval. Every chore includes testing: code changes add or extend automated tests with red-green TDD; docs/config-only changes use deterministic checks where available plus the manual smoke checklist. Ask before using an optional `/testing` helper if installed; ask before initializing missing planning files.
4. Implement sequentially within the approved scope. Mirror remaining Slices into harness session todos when available, and update the tracker at checkpoints. Avoid unrelated cleanup.
5. Run the relevant checks, then complete the read-only review and handoff required by `AGENTS.md`, always providing test results, a manual smoke-test checklist, and a suggested Conventional Commits message. Never run Git-mutating or database migration commands. Update the tracker completion entry only after the user confirms completion.
