---
name: discovery
description: Run a read-only, question-led assessment of a project's architecture, dependencies, structure, maintenance, risks, product opportunities, scope, scaling, or deployment direction. Use when the user says ideate, brainstorm, or grill an idea, asks what the project should become or improve, wants an open-ended assessment, or asks where to go next; read-only and never implements changes.
---

# Project discovery

Discovery helps the user understand the project as it stands and explore promising directions. It is not a feature, bug, or chore implementation path. Loading this skill starts a read-only assessment; it is not approval to implement anything.

## Process

1. Establish the user's focus and desired breadth. If the request is broad, use the question picker to ask which areas matter before conducting a large review.
2. Inspect relevant files first: source structure, architecture notes, dependency manifests and lockfiles, tests, build/deployment configuration, and project documentation. Read `GLOSSARY.md` when present to understand domain language.
3. Separate direct observations from inferences and hypotheses. Cite repository evidence with paths and line references where available.
4. Ask targeted questions after inspection to resolve gaps in goals, constraints, users, scale, operational needs, and tradeoffs. Use the question picker per `AGENTS.md`, including the required Dig deeper option, and do not invent business context.
5. When current external facts materially affect the answer, research them in-session and cite the sources in the brief. Keep the project read-only. If a research path requires a persistent project artifact, ask before creating it.
6. Synthesize an evidence-backed brief, then ask which candidate the user wants to pursue using the question picker. A selected candidate moves to `/workflow` for classification, grilling, a plan, and approval.

## Lenses

Choose the lenses relevant to the user's question rather than running every possible check by default.

- **Project health:** architecture and module boundaries; directory structure; cleanup opportunities; test and delivery readiness; dependency inventory, apparent usage, duplication, freshness/support, licensing, and known-advisory concerns when evidence is available.
- **Future direction:** grounded feature hypotheses; end-to-end product or tool scope; scaling constraints; deployment and hosting options; operational and delivery tradeoffs.

Label the evidence behind each finding and make assumptions explicit. Feature ideas may be proposed when requested, but connect them to the project and the user's stated goals.

## Brief format

Include only sections useful to the focus:

- **Current picture:** concise description of the relevant state.
- **Findings:** observations and evidence.
- **Opportunities:** candidate directions, clearly labeled as hypotheses when not established.
- **Risks and unknowns:** constraints or questions that could change the conclusion.
- **Priorities:** qualitative rationale using impact/value, effort, risk, and confidence. Do not fabricate numeric scores.
- **Next decision:** identify the choice the user can make and how to continue through `/workflow`.

Discovery is read-only: do not modify code, configuration, documentation, planning files, or dependency versions. Do not create backlog items or implementation plans. Keep the brief in the conversation unless the user asks to save it; get approval before creating any file.
