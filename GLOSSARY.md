# Glossary

This glossary defines the shared workflow vocabulary used by agents and project work, plus project-specific domain terms. Read it before classifying or tracking work.

When installing this pack into a project that already has a `GLOSSARY.md`, do not overwrite it: merge the Workflow terms section into the existing glossary. Install it as-is only when the project has no glossary.

## Workflow terms

- **Backlog** — All known unfinished work, recorded in `planning/backlog.md`: phases, tasks, slices, ideas, and follow-ups that are not currently active or completed. Phase headings may group related items; standalone tasks and ideas are allowed. Queued work stays here until it becomes the active task.
- **Phase** — A named collection of related tasks (and related items such as slices or ideas) working toward a milestone. A phase is a grouping, not an active unit: it appears as a heading in the backlog and completed tracker, and an active task records `Phase:` when it belongs to one. At most one Task is active at a time.
- **Task** — One unit of intended work with a single approved Plan and acceptance criteria. Exactly one active Task belongs in `planning/in-progress.md`; queued tasks belong in the backlog; user-confirmed finished tasks are recorded in `planning/completed.md`.
- **Plan** — The approved ordered Slices, acceptance criteria, test approach, likely files/seams, and risks recorded in the active Task entry before implementation begins. Approval of a plan is required before editing.
- **Slice** — The smallest independently verifiable piece of a Task. Slices are listed inline under their Task with a done-when check, status, and any dependency line; they are never separate ticket files.
- **Dependency** — A slice, task, or decision that must be finished before another slice can proceed. Record it explicitly on the dependent slice as `Depends on: <slice or decision>`; if blocked, record what unblocks it.
- **Checkpoint** — A short resume record written at the end of a work session or before parking a task: what is done, current state, checks/tests run, next action, and open decisions. A new session resumes by reading the active Task entry and its latest Checkpoint.
- **Park** — Moving the active Task back to the backlog when the user asks to switch tasks, preserving its latest Checkpoint. Resume by moving it back into the active entry.
- **Session todos** — The harness's temporary task list (for example, opencode's todo list or Claude Code's task list). When the harness provides one, mirror the active Task's remaining Slices there. Session todos are disposable working state; the Markdown tracker is authoritative and is updated at Checkpoints and completion.

## Project domain terms

Add project-specific terms here as `**Term** — definition`, using concrete scenarios to resolve ambiguity. After plan approval, update this section for resolved domain terms, and offer an ADR only for a hard-to-reverse, surprising tradeoff with genuine alternatives.
