Use any-sdd to run spec-driven development: every change starts as a spec, is approved, is cut into tasks, and ends with a retro.

## Lifecycle

1. `spec_create` (status draft), then author the plan as a card tree (see Authoring below): what, why, scope, design. `doc_put` refuses kind `plan`.
2. Optional research cards (kind `research`, set `topic`) for findings that back the plan.
3. `spec_update` status `review` when the plan is ready (it publishes every card tree that changed). A human with the approvers group calls `approve` (verdict approve or reject). Reject returns the spec to draft with the note; approve is the only way to reach `approved`.
4. Author the `impl_plan` the same way, give the `impl_plan` header (goal, architecture, tech_stack, constraints, review_focus) on `outline_publish`, then cut it into tasks with `task_create`.
5. Starting the first task moves the spec to `in_progress`. When every task is done or dropped, set the spec `done` and author a `retro` the same way. `archived` retires a spec from any state.

Documents are append-only versions: publishing never overwrites, `doc_get` without a version returns the latest. Spec arguments take the name or `S-<id>`; tasks are `T-<id>`.

## Authoring with cards

A plan, a research topic, an impl_plan and a retro are each a tree of cards (title and body). Method:

1. One root idea: `card_add` with kind and no parent. A tree has exactly one root.
2. Break it down: add children under it with `card_add` (parent, position), then break each child down the same way, one level at a time.
3. Each card holds one thought. If a card holds two, `card_split` it at an offset; if two cards are one thought, `card_join` the later into the previous sibling. `card_move` re-parents a card with its branch, `card_update` edits it, `card_delete` drops a branch.
4. To draft a whole breakdown at once use `card_tree_add`: a nested list of `{title, body, children}` nodes added in one call, all or nothing.
5. Read the compiled document with `outline_get` (the tree as nested cards in position order, which is the document that publish will compile) and fix what reads badly.
6. `outline_publish` writes the compiled markdown as the next document version (an impl_plan takes the header here, or reuses the latest). Then move the spec to `review`.

Research trees are one per `topic`. Other kinds still accept `doc_put` (research, impl_plan, retro) for a one-shot document.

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
