---
name: workflow
description: Route app and developer-tool work through the approved discovery, feature, bug, chore, testing, and review workflows. Use when the user asks to change, fix, clean up, improve, or evaluate a project, asks what to do next, or describes a concrete change without naming a workflow skill; loading is not approval.
---

# Workflow router

Follow root `AGENTS.md` and read `GLOSSARY.md` when present. Classify the request before choosing a path. Loading this skill is not approval for any work.

1. If the user asks an open-ended question about what the project should become, how it is structured, or what should improve, or uses ideation language such as "ideate", "brainstorm", or "grill an idea", recommend `/discovery`. Ask before loading it. `/discovery` is read-only and never creates implementation plans or backlog entries.
2. If the user asks for an incoming PR readiness review, recommend `/pr-review`. For a review of current worktree changes before commit, recommend `/pre-commit-review`. Ask before loading either unless the user directly requested it.
3. For a concrete change, classify it:
   - Behavior added or changed: `/feature`.
   - Defect or incorrect behavior: `/bug`.
   - Behavior-preserving maintenance: `/chore`.
4. If the distinction is unclear and changes classification, ask a focused question using the question picker.
5. Recommend the matching skill and ask before loading or invoking it, using the question picker with the recommended option first and the required Dig deeper option. If the user approves, load that skill through the harness's skill mechanism; if they decline, continue the same workflow here without repeating the declined recommendation.
6. Once the path is clear, follow the approval, planning, tracker, implementation, testing, review, and handoff rules in `AGENTS.md`. A direct invocation of `/workflow` does not waive those gates, and loading the next skill does not waive plan approval.

Treat `/discovery` as a separate read-only lane. Do not turn an exploratory assessment into an implementation plan or backlog entry unless the user selects an opportunity and starts the concrete workflow.
