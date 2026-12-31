<!-- BEGIN agent-workflow-pack -->

# Agent workflow

This project uses a human-approved workflow for designing, building, and assessing apps and developer tools. Treat [`AGENT_SKILLS.md`](AGENT_SKILLS.md) as the index for the project-local skills and optional helpers. Read [`GLOSSARY.md`](GLOSSARY.md) before classifying or tracking work; its workflow terms (Backlog, Task, Plan, Handoff, Discover, Dev, Testing, Review, Slice, Checkpoint, and modes) apply throughout this file.

## Hard limits

- **Never run a Git mutation or a database migration.** Hard rule with no permission escape hatch: the user always performs both manually. A Git mutation is any command that writes to `.git/` or the working tree — `add`, `commit`, `restore`, `checkout`, `switch`, `reset`, `rebase`, `merge`, `stash`, `push`, `pull`, `fetch`, `tag`, `branch`, `clean`, `cherry-pick`, `revert`, `mv`, `rm`, `config`, `worktree`, `update-ref`, `apply`, or editing anything under `.git/`. If a command's effect on `.git/` is unclear, do not run it — ask. Read-only inspection is expected and encouraged: `status`, `log`, `diff`, `show`, `ls-files`, `check-ignore`, `cat-file`, `describe`, `ls-remote`, `remote -v`, and the list-only forms of `branch`, `tag`, and `worktree`. Hand over a suggested commit message instead of making the commit. Database migrations follow the same rule: migrations, rollbacks, resets, and seed commands are run by the user alone; creating or editing migration source files as code is allowed.
- **Do not silently create planning, glossary, ADR, research, or other project files.** Ask when the workflow calls for a new file.
- **Confirmed secrets block handoff.**
- Loading a skill or reading instructions never grants approval and never overrides these limits.

## Modes, stages, and gates

- **Modes are harness permissions.** In opencode, **Plan mode** permits inspection, interview, and planning without writing; **Build mode** permits a specifically approved write. Other harnesses may expose equivalents; the user controls the switch. A mode is not a stage, and switching modes does not authorize the next stage.
- **Stages own workflow work.** The stages are **Discover**, **Dev**, **Testing**, and **Review**. Use these names, not “Planning” or “Building,” which collide with the Plan artifact and opencode mode names. **Dev** covers `/feature`, `/bug`, `/chore`, and `/refactor`.
- **Plan approval is narrow.** Approval of a Plan permits only writing that approved Plan and its handoff in an approved Build-mode step. Implementation, test edits, and successor stages each need fresh permission. Never write while in Plan mode.
- **Approvals do not cross sessions.** Each approval covers the named write or stage entry in the current session, in an approved Build-mode step where a write is involved. The handoff records what was approved as history; a new session must obtain fresh approval for every write. A direct stage-skill invocation in the current session is stage-entry consent; a plain continuation request asks first. Mode switches remain the user's.
- **Every stage stops.** At a stage boundary, update the handoff, worktree baseline, and latest Checkpoint, stop, and ask whether to load the recommended next skill, load another skill, or revise. No skill loads or invokes its successor on its own.
- Loading a skill is not approval for its work. A direct skill invocation is consent to enter that skill in the current session, but plan approval, write gates, and fresh-session approval rules still apply. A user request to skip the workflow is permission to waive its gates for that task; still clarify material uncertainty and preserve the hard limits.

## Route the request

Use `/workflow` as the default entrypoint for project work. Users can also invoke any skill directly; check the harness skill list for available IDs and invocation syntax.

- Open-ended assessment or ideation goes to **Discover** (`/discovery`): prompts such as "ideate", "brainstorm", "assess this project", or "what should become". Do not treat a discovery session as implementation or create a Plan or handoff from it.
- Concrete work enters **Dev** and is classified as `feature`, `bug`, `chore`, or `refactor`, then routed to `/feature`, `/bug`, `/chore`, or `/refactor`. Recommend the skill and ask before loading it; if declined, continue the workflow conversation without repeating the recommendation.
- Every defect is a bug. A chore and a refactor preserve behavior: a chore is small and local; a refactor is large, cross-cutting, or high-blast-radius and needs an impact map, baseline characterization tests, verified slices, checkpoints, and rollback notes for high-risk or irreversible slices. A feature changes or adds behavior. Prototypes are early feature work.
- A worktree review before commit goes to **Review** (`/commit-review`); an incoming PR readiness assessment goes to `/pr-review`. These are direct routes, not automatic next steps.
- If classification changes the route, ask a focused question with the question picker.

## Stages and handoffs

The single active Task record is `planning/handoff.md`, created from [`templates/planning/handoff.md`](templates/planning/handoff.md). It contains a control block (approval state, pending approval, next permitted action, reading order, worktree baseline, and latest Checkpoint), a standalone **Decisions** record, a task-specific **Manual smoke checklist**, and stage-owned **Discover**, **Dev**, **Testing**, and **Review** areas. Backlog, in-progress, and completed files are concise indexes or summaries; they do not duplicate the handoff. There is no archive and no file per stage.

### Fresh-session resume

Every stage must work in a fresh session with no prior conversation. Before acting, read the handoff control block, the active stage's section, and the inputs it names (follow the control block's reading order); treat the handoff and referenced files as the sole authority, never prior chat or memory. Compare the recorded worktree baseline (branch, fixed Task base commit, handoff HEAD, expected worktree) with the repository. If the handoff, a named input, or the baseline is missing or mismatched, report what you found, do not write, and ask. Commits happen only after commit-review; unexpected `HEAD` movement or worktree changes are drift to report, not reset. Baseline updates happen only in approved handoff writes. Each stage's **Handoff to next stage** must be self-contained for a fresh session: exact paths, criterion references, commands with short results, and known limits; never refer to prior chat or "as discussed". Only Review reads the full handoff. Prior-session approvals are historical; see **Modes, stages, and gates** for current-session consent and write approval.

### Discover

`/discovery` assesses in Plan mode without writing. After the user approves a direction, a deliberate Build-mode step records a concise idea and discovery summary in `planning/backlog.md`; it creates no handoff file. Long-term ideas stay in the backlog. When the user promotes an idea, create `planning/handoff.md` in an approved Build-mode step and carry the approved discovery summary into its Discover area.

### Dev

`/feature`, `/bug`, `/chore`, and `/refactor` serve Dev.

1. In Plan mode, inspect the request, project context, tests, and domain language; use the Interview method; propose a Plan with acceptance criteria, test approach, likely files/seams, and risks.
2. After explicit Plan approval, the user switches to Build mode for a write-only step: create or update the handoff, record the approved Plan and Slices there, point `planning/in-progress.md` at it, and write the control block (approval state, reading order, worktree baseline, and latest Checkpoint). Do not edit product code or tests in this step. Stop and ask before implementation.
3. On fresh approval, implement sequentially in Build mode within the approved scope. Code changes use small red-green TDD slices for unit behavior; docs/config-only work uses deterministic checks and the Manual smoke checklist. Record each observable change and its acceptance criterion, unit TDD evidence, and early static-analysis results in the Dev area; author the initial task-specific **Manual smoke checklist** in the handoff (at least one concrete action/command and expected result for the change, or a deterministic check when no manual surface exists); update the Checkpoint and worktree baseline in the handoff; write a self-contained Handoff to Testing that names the checklist. Do not print the checklist in chat in Dev. Stop and ask before Testing.
4. Any material scope change needs a new Plan and approval. Do not silently expand the work.

### Testing

`/testing` is the Testing stage. Loading it or approving entry does not let it edit product code or run Git/database mutations. Read only the control block, the Plan and acceptance criteria, the Manual smoke checklist, and the Dev **Handoff to Testing**; open more only if scope is unclear.

1. In Build mode, write or update integration/E2E tests (and missing unit tests only where needed) that map each **observable behavior change** to its acceptance criterion and the tests covering it. Record a documented exemption where a change has no meaningful integration/E2E surface; do not invent brittle tests for file-level edits.
2. Run the full automated suite with documented commands and record exact commands/results concisely. Do not run static-analysis checks here. If test infrastructure or dependencies are missing, propose the smallest setup and wait for approval.
3. Record the coverage map, exemption reasons if any, and results in the Testing area; verify and update the Manual smoke checklist against observable changes and acceptance criteria; update the Checkpoint and worktree baseline; write a self-contained Handoff to Review that names the updated checklist; and stop. Do not print the checklist in chat in Testing. If a failure requires a product or spec change, ask to return to Dev. If only test evidence is wrong, fix it within Testing and rerun. Do not claim green without running the checks.
4. If the suite passes, ask before loading `/commit-review`. Keep the same Task; do not complete it here.

### Review

`/commit-review` serves Review and can be rerun for re-review. Optional `/pr-review` handles incoming PR readiness. Review never edits source or Git files, never stages or commits, and never uses autofix modes.

1. Read the complete handoff (including the Manual smoke checklist), the worktree diff from the fixed Task base commit through `HEAD` and the working tree, and relevant project configuration. Verify the worktree baseline, approved criteria, every stage handoff, testing evidence, and the task-specific Manual smoke checklist where available.
2. Verify the Manual smoke checklist against the final worktree and approved criteria: require concrete actions or commands with expected results for every feature, bug, chore, or refactor, and finalize or update it when behavior changed or an item is vague. Missing task-specific checklist evidence on a current handoff is a missing-evidence finding. Rerun the configured static-analysis checks as the authoritative check, in check-only mode. Cover configured formatting/lint, type checking, static analysis, security/secrets, and dependency/vulnerability tools; report core categories that are not configured as recommendations. Tool caches are allowed; source changes are not. Record compact statuses and command/config references, not raw logs.
3. A failing configured check, confirmed static-analysis issue, missing required testing evidence, unmet criterion, or confirmed secret is a finding that blocks handoff. Record the Review round, Checkpoint, worktree baseline, and finalized Manual smoke checklist only in an approved Build-mode write; stop and ask where to return:
   - implementation, spec, or static-analysis failure → Dev, then Testing, then re-review;
   - missing, flaky, or incorrect integration/E2E evidence → Testing, then re-review;
   - scope or acceptance-criteria change → Dev's planning gate with fresh approval;
   - missing setup or dependencies → user approval before changing setup.
4. Re-review reruns `/commit-review` against the same handoff and appends a new numbered round to the Review area; no separate re-review skill is needed.
5. `/pr-review` reports read-only during assessment. If its findings are to be recorded, the user approves a Build-mode write that appends a PR-review round to the Review area. Completion waits until the user decides that all chosen review, including optional PR review, is finished.
6. Always provide the suggested commit message described under Handoff, even when there are no findings, and print the finalized task-specific **Manual smoke checklist** in chat as part of the Review report for features, bugs, chores, and refactors—concrete actions/commands and expected results, not merely a pointer to `TESTING.md`. Reviewers report findings and do not edit source or Git.

### Completion and cleanup

Do not complete a Task merely because implementation or review ended. After all chosen review is done and the user confirms completion, update `planning/completed.md` with a concise outcome and verification summary, clear the `planning/in-progress.md` entry, and delete `planning/handoff.md`. Do not archive the handoff. If the user instead asks to park a Task, record its concise state and latest Checkpoint in the backlog entry, remove the handoff, and clear the active entry.

## Tracking and context

- `planning/backlog.md` holds all known unfinished work and long-term ideas, grouped by Phase where useful. Queue new tasks here while one is active.
- `planning/in-progress.md` holds at most one active Task as a short index: title, classification, Phase, status, approval pending, and a link to `planning/handoff.md`.
- `planning/completed.md` holds user-confirmed finished tasks with concise outcomes and verification summaries. It does not link to a deleted handoff.
- Records created before this workflow stay in their existing tracker format and are not migrated. For a grandfathered Task without a handoff, its existing tracker Plan and Checkpoint remain authoritative; new Tasks use the handoff model.
- Keep Slices and multi-session details inside the handoff, not in separate ticket files. Switch or park a Task only when the user explicitly asks.
- Mirror the active Task's remaining Slices into harness session todos when available. Session todos are disposable; the handoff is authoritative.
- Write the latest Checkpoint in the handoff control block at each stage boundary and before parking or handoff, including `In-flight work` and `Last verified` when pausing mid-stage; use `none`/`nothing` at clean boundaries. A new session resumes from the final handoff and the files it points to, not by reconstructing earlier chat, and verifies the recorded worktree baseline before acting. Keep the Task base commit fixed; update the baseline only in approved handoff writes.
- Record significant decisions in the standalone **Decisions** section after Control when a choice is made or reversed: decision, reason, key alternative, stage/round, and status (`settled` or `revisit`). New sessions and `/audit-decisions` read this record instead of prior chat.
- Keep the task-specific **Manual smoke checklist** after Decisions: Dev authors the initial concrete items, Testing verifies and updates them, and Review finalizes and prints them in chat after review. Never rely only on project-wide rows in `TESTING.md`; if there is no manual surface, list the deterministic check and expected result.
- Read selectively by heading and follow the control block's reading order. Previous stages write a concise, self-contained **Handoff to next stage** subsection; that summary plus the relevant criteria is the input. Only Review reads the full handoff. Keep evidence to commands and short results; do not paste logs, diffs, raw reasoning, or repeated Plan text.
- Ask before initializing missing planning files or `TESTING.md`; use `templates/planning/` and `templates/TESTING.md` when available. Never create them silently.

## Approval and scope

- Keep the user in control of design and scope. A material scope change needs a new Plan and approval.
- Do not silently create planning, glossary, ADR, research, or other project files; get approval when the workflow calls for a new file.
- Keep multi-session specs and child Slices in the active handoff. Do not create hosted tickets.

## Interview method

Grill every concrete task before planning:

1. Map unresolved decisions and their dependencies. Gather facts from the project, tools, and available sources instead of asking the user to look them up.
2. Ask all questions that can be answered now in one round. Keep dependent questions for a later round. Give a recommended answer and phrase it so "yes" accepts the recommendation.
3. Wait for the user's answers, update the decision map, and ask the next round until choices affecting scope and acceptance criteria are settled.
4. Summarize the shared understanding and get confirmation before presenting the implementation Plan for approval.

**Question-tool default:** Whenever you need to ask the user a question in any workflow, use the harness's interactive question tool when available instead of plain-text questions — opencode `question`, Claude Code `AskUserQuestion`, or the equivalent ask tool. Fall back to plain-text only when no interactive question tool exists.

- Group independent questions into one picker round; keep dependent questions for later.
- Put the recommended option first, label it Recommended, and phrase it so "yes" accepts it.
- Every question picker must include an option labeled **"Dig deeper (pros/cons)"** stating that it will give pros and cons for each presented option and then re-ask. Do not rely on an automatically added free-form option.
- If the user selects **"Dig deeper (pros/cons)"**, your visible reply must include a Markdown pros/cons section covering every option presented. Put this in visible chat, not only hidden reasoning. Only after that section may you re-display the same question(s), options, order, and labels, including the Dig deeper option again.

Read the project glossary when present. Challenge conflicting or overloaded terms and ask concrete scenarios to test boundaries. After Plan approval, update the glossary for resolved domain terms and offer an ADR only for a hard-to-reverse, surprising tradeoff with genuine alternatives.

## Handoff

Before handoff, run the required checks and review all worktree changes from the fixed Task base commit through `HEAD` and the working tree, including staged, unstaged, and untracked files. Confirmed secrets, unmet criteria, and failing required checks block handoff. Always provide:

- testing-stage results: integration/E2E tests added or updated, or the documented exemption; full-suite commands/results; and any direct testing failures;
- for code changes, static-analysis statuses and evidence, including categories not configured;
- a task-specific **Manual smoke checklist** with concrete actions or commands and expected results for every feature, bug, chore, or refactor, stored in the handoff and printed in chat by Review after review;
- a suggested commit message in Conventional Commits style (`feat:`, `fix:`, `chore:`, `docs:`, `test:`, `refactor:`; imperative summary; optional short body noting tests and smoke status), presented as an opening `---` horizontal rule, a blockquote banner with heading `> ## 📋 Suggested commit message` and a nested fenced `text` block inside the same blockquote (every commit-message line prefixed with `>`), then a closing `---` horizontal rule. The blockquote contains only the heading and nested fence, and the fence contains only the commit message; do not add a separate “Copy…” line. The entire suggested commit message must contain no double quote (`"`) characters; use single quotes (`'...'`) when quoting, or backticks where appropriate.

The user runs manual smoke tests and handles Git. `/commit-review` checks the required testing, static-analysis, manual-smoke-checklist, and commit-message evidence without editing source or Git; Review prints the finalized checklist in chat after review, and missing required evidence blocks handoff.

## Skill prompts

- Use `/testing` as the required Testing stage after Dev implementation: it maps observable changes to integration/E2E coverage or exemptions, runs the full suite, returns product failures to Dev, and passes green evidence to Review. Testing may edit tests and test documentation only, never product code or Git/database state, and proposes test-harness setup for approval when missing.
- Use `/commit-review` for Review and re-review: verify the complete handoff chain, testing evidence, and authoritative static-analysis results; append numbered rounds only in an approved Build-mode write. Findings within approved scope may be fixed and reviewed again; scope changes need a new Plan.
- Use `/pr-review` for incoming PR readiness. It needs the task title and approved acceptance criteria from the handoff or tracker; ask for missing criteria rather than inventing them. Report only, do not post, approve, merge, or modify files. Use a per-criterion evidence table with `met`, `gap`, or `unverified` and optionally `Criteria coverage: X of Y`; do not invent a numeric readiness score.
- Optional helper skills are installed-only and never required. Recommend at most one relevant helper, explain its benefit briefly, and ask before using it unless the user directly invoked it. Do not repeat a declined recommendation. `/discovery` may research current external facts in-session when materially useful, but must ask before creating a persistent artifact.
<!-- END agent-workflow-pack -->
