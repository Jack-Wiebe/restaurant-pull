---
name: pr-review
description: Review an incoming pull request for readiness against its approved criteria and required evidence, reporting Ready or Not ready with a per-criterion evidence table. Use when the user asks to review a PR, check PR readiness, or assess incoming changes; report only and never post, approve, merge, or modify files.
---

# Pull request review

This skill is a read-only readiness assessment, not a PR interaction. Loading it is not approval to post or change anything.

1. Require the task title and approved acceptance criteria, sourced from the local tracker or approved plan. If either is missing, ask for it using the question picker rather than inventing criteria. No planning ID is required.
2. Review the committed diff in two passes: **Standards** (project conventions, maintainability, and sound design) and **Spec** (each approved criterion and its evidence). The local review is complete without any plugin. If `/code-review` is installed and the user approves, it may supplement these passes.
3. Assess evidence for each criterion, including relevant CI, tests, lint/static analysis, commit messages, and manual smoke-test results. Missing required evidence is not a pass and blocks readiness.
4. Report findings with severity and precise references. Then give a readiness verdict:
   - **Ready** only when every approved criterion is met and all required evidence is present.
   - **Not ready** otherwise, listing confirmed blockers and gaps.
   Include a per-criterion table with state `met`, `gap`, or `unverified`, and the evidence or reference for each. Optionally add the factual line `Criteria coverage: X of Y` (criteria met with required evidence out of total criteria). This is a count, not a weighted or subjective score; do not invent a numeric readiness score.
5. Report only. Do not post comments, approve, request changes, merge, or modify files. After merge, suggest any local planning updates for user approval.

Keep this review manual until its rubric has been validated; do not present automation as replacing an unvalidated rubric.
