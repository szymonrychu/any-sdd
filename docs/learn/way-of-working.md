# The way of working

A piece of work moves through six stops: a **spec** with its plan is written as cards, questions about it are [decisions](decision-trees.md), it is reviewed, approved, cut into tasks and closed with a retro. To try it, follow [the path](../README.md#the-path).

```mermaid
flowchart LR
  D[draft] --> R[review]
  R -->|reject| D
  R -->|approve, no open question| A[approved]
  A -->|first task starts| P[in_progress]
  P --> F[done]
```

## Spec and documents

**Spec.** The unit of work, `S-<n>` with a unique lowercase name (`notes-page`), a title and free labels. Its plan document is the spec itself: what, why, scope and design, authored as a tree of cards and published. A spec has a status, documents, tasks, approvals and a history.

**Cards.** A card is one node of a document's tree: a title and a Markdown body, meant to hold one thought, with child cards under it.

**Documents.** Four built-in kinds per spec, plus any custom kind an agent or person names (`adr`, `runbook`, `threat-model`: 2 to 40 lowercase letters, digits, `-` or `_`, starting with a letter; `index`, `tasks`, `spec`, `specs`, `impl-plan` and `research-*` are reserved). Each kind is an append-only series of versions (1, 2, ...; the latest wins, earlier ones stay readable with `doc get --version`) and a card tree that publishes to it. `doc_put` (and `doc put`) splits the body at its Markdown headings into the kind's card tree, replacing it, and stores that tree compiled; `outline_import` (`outline import`) builds a tree from Markdown or, with `from_document`, from the latest version.

| Kind | Holds | Extra field |
|---|---|---|
| `plan` | the spec itself | none |
| `research` | findings that back the plan | `topic` |
| `impl_plan` | the implementation plan | header: goal, architecture, tech_stack, constraints, review_focus |
| `retro` | what was learned | none |
| custom | anything else the spec needs | none |

## Review and approval

**Spec statuses.** `draft`, `review`, `approved`, `in_progress`, `done`, `archived`. Changes are guarded: a status moves only from the state it was read in.

| From | To |
|---|---|
| draft | review, archived |
| review | draft (also by a reject), approved (only through `approve`), archived |
| approved | in_progress (automatic when its first task starts, or manual), archived |
| in_progress | done, archived |
| done | in_progress, archived |

Moving a spec to `review` publishes its changed card trees as documents. The diagram above leaves out `archived` and the moves back; the table has them all.

**Approvals.** `approve --verdict approve|reject` works on a spec in review and needs the approvers group (the local user has every role). One approval suffices. Approving is refused (conflict, naming each open decision with a link) while a [decision](decision-trees.md) of the spec is open; locked, replaced and withdrawn decisions do not count, and reject is not gated. `notify.spec_url` sets the link (default the approvals page under `server.public_url`). An agent approves only on the user's go-ahead for that spec (in the conversation or a standing instruction); the server lets an agent approve only a spec it started a task of. any-sdd enforces the role and that rule, not the go-ahead: that is an instruction to the agent. It records the verdict, note, person and the latest document versions it covered. A reject returns the spec to draft. `approvals` lists them.

## Tasks and the graph

**Tasks.** `T-<n>`, belonging to one spec, of kind `task` or `blocker` (something outside the work that must resolve first), with an optional assignee. Statuses:

| From | To |
|---|---|
| todo | in_progress, dropped |
| in_progress | review, todo, dropped |
| review | done, in_progress |
| done | todo |
| dropped | todo |

**Edges.** `part_of` links a task to a parent task of the same spec and forms the deliverable tree. `depends_on` links any spec or task to any other. An edge that would close a cycle is refused.

**Blocked** is derived and never stored: a node is blocked while a `depends_on` target is not satisfied (task done or dropped, spec done or archived). `task list --blocked` lists them and `graph` marks them. A task is also blocked while a decision scoped to it is open (`blocked_by_decisions`); answering or retiring the decision unblocks it. A locked or spec-level decision blocks no task. The spec progress `blocked` list includes such tasks.

**Progress.** Leaves are tasks without `part_of` children. A spec or a task subtree shows `done leaves / non-dropped leaves`, in `spec get` and `graph`.

## Retro, history and search

The **retro** is the document of kind `retro`: what was learned. Finished specs can be searched once they are pushed to [any-rag](../guides/rag.md).

**History.** Every write appends an event (`spec_created`, `doc_put`, `spec_status`, `approval`, task and edge changes) with actor and time; `history` pages through them in order.

**RAG links.** `[[rag:<collection>/<path>]]` in a card or document body (outside fenced code and inline code spans) links an any-rag document. Like the decision marker it is text: it survives split, join, explode, import and publish, and pages and any-rag files turn it into a link to `<rag.url>/documents/<collection>/<path>` when they are produced. See the [any-rag guide](../guides/rag.md).
