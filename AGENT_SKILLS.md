# Project skill routing

The project workflow skills are self-contained and do not require a plugin. Install them into your harness's project skills directory (see the pack README for opencode, Copilot CLI, and Claude Code paths). Use `/workflow` as the entrypoint for project work; load a skill with your harness's mechanism (for example `@skill-id` in opencode or `/skill-name` where slash-command skills are supported). Read [`AGENTS.md`](AGENTS.md) for approval, planning, tracking, testing, Git, and database limits, and [`GLOSSARY.md`](GLOSSARY.md) for workflow vocabulary.

Skills may be loaded automatically when their description matches your request; loading a skill is not approval for its work.

| Skill | Use it for |
|---|---|
| `/workflow` | Route app and developer-tool requests to discovery or a feature, bug, or chore path. |
| `/discovery` | Read-only project-health assessment or future-facing ideation ("ideate", "grill an idea", "assess", "what should improve"). |
| `/feature` | Plan and build a behavior change or new capability. |
| `/bug` | Diagnose and fix any defect, with a regression test. |
| `/chore` | Make a behavior-preserving maintenance change. |
| `/testing` | Assess test infrastructure and propose task-specific tests, seams, and setup. |
| `/pre-commit-review` | Read-only review of all worktree changes against `HEAD`, with a suggested commit message. |
| `/pr-review` | Read-only incoming-PR readiness review against approved criteria and evidence. |

These are project workflows, not a catalog of every installed plugin. To check availability, use your harness's skill list or commands (for example Copilot CLI `/skills list` or `copilot skill list`; Claude Code `/skills`; opencode's skill picker or `@skill-id` mention). Skill availability and plugin names vary across machines.

For optional helper skills that are installed in your harness, check availability and use the exact available name or plugin-qualified name. Ask before invoking an optional helper unless the user directly called it or approved its use. If the skill is unavailable or declined, proceed with the project workflow when possible.

Optional helper skills — **only if installed in your harness** (names vary by plugin/harness):

| Skill | Suggest it when |
|---|---|
| `grill-with-docs` | You want an extended domain interview; the local Interview method works without it, and glossary/ADR edits still wait for plan approval. |
| `domain-modeling` | Terminology, a glossary, or an architectural decision needs clarification. |
| `tdd` | The user wants explicit test-first implementation or integration tests. |
| `diagnosing-bugs` | A bug is intermittent, regressed, or resists a first-pass diagnosis. |
| `code-review` | A committed diff could benefit from a supplementary Standards/Spec review; the local `/pr-review` works without it. |
| `research` | Current external facts need source-backed investigation; it may create a Markdown artifact, so ask before using it. |
| `wayfinder` | The effort is too large or foggy to plan in one session; adapt its decisions to the local Markdown tracker. |
| `improve-codebase-architecture` | Vague cleanup may benefit from identifying deepening opportunities. |
| `retro` | A substantial build or troubled session merits a process retrospective. |
| `pr` | The user asks for a pull request body. |
| `prototype` | A throwaway implementation would answer a specific design question; treat it as early feature work. |
