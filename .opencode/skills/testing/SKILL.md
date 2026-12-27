---
name: testing
description: Assess a project's test infrastructure and recommend task-specific tests, seams, layers, deterministic checks, and setup before implementation. Use when the user asks to assess testing, test coverage, seams, or test setup, or when a task's test approach is unclear; loading is not approval.
---

# Testing assessment

1. Inspect the existing test commands, frameworks, conventions, and relevant tests. Read the environment rather than restating what its configuration already makes obvious. Read `GLOSSARY.md` when present.
2. For the proposed change, identify the behavior that needs a test, a useful seam, the smallest relevant test layers and deterministic checks, and how to verify the result.
3. Put the task-specific test approach and any required setup into the implementation plan. Every feature, bug, and chore must include testing: code changes get automated red-green tests; docs/config-only changes use deterministic checks where available plus the manual smoke checklist.
4. If the project lacks necessary test infrastructure, propose the smallest setup and wait for approval before changing files or installing dependencies.
5. During implementation, use red-green TDD in small slices. Do not write an entire test suite before implementing behavior.
6. Maintain a useful root `TESTING.md` when the approved work changes project testing guidance or setup.

Use the `AGENTS.md` Interview method (question picker with the Dig deeper option) for any questions. Loading this skill is not approval, and this skill does not waive the project's plan approval, hard limits, read-only review, or Git rules.
