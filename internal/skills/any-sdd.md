Use any-sdd to run spec-driven development: every change starts as a spec, is approved, is cut into tasks, and ends with a retro.

## Lifecycle

1. `spec_create` (status draft), then write the spec itself with `doc_put` kind `plan`: what, why, scope, design.
2. Optional `doc_put` kind `research` (set `topic`) for findings that back the plan.
3. `spec_update` status `review` when the plan is ready. A human with the approvers group calls `approve` (verdict approve or reject). Reject returns the spec to draft with the note; approve is the only way to reach `approved`.
4. `doc_put` kind `impl_plan` with the `impl_plan` header (goal, architecture, tech_stack, constraints, review_focus) and the step-by-step body, then cut it into tasks with `task_create`.
5. Starting the first task moves the spec to `in_progress`. When every task is done or dropped, set the spec `done` and store a `retro` document. `archived` retires a spec from any state.

Documents are append-only versions: `doc_put` never overwrites, `doc_get` without a version returns the latest. Spec arguments take the name or `S-<id>`; tasks are `T-<id>`.

## Tasks

- Task statuses: todo, in_progress, review, done, dropped. Move them one step at a time with `task_update`; an illegal move is a conflict error, so read the status first.
- Put a task under a parent deliverable with `part_of` (task to task, same spec). Progress counts the leaf tasks: done over non-dropped.
- `assignee` is free text; filter with `task_list`.

## Blockers and dependencies

- A blocker is a task of kind `blocker`: something outside the work that must resolve first.
- `edge_add` relation `depends_on` links any spec or task to any other; the source is blocked until the target is done, dropped (task) or done, archived (spec). Blocked is derived, never set. Cycles are refused. `edge_remove` undoes an edge.
- `task_list` with `blocked` true shows what cannot start.

## Reading state

- `spec_get`: documents, progress, blockers and the latest approval. `graph`: nodes, edges, rollup and a Mermaid diagram. `history`: the event log of a spec or task.
- Errors are short on purpose: not found, forbidden, conflict, invalid input. Re-read the state and retry, do not guess.
