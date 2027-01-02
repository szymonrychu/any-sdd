# The way of working

A piece of work moves through these stops: a **spec** with its plan is written as cards, questions about it are [decisions](decision-trees.md), it is cut into tasks (with an implementation plan), reviewed, approved, worked on and closed with a retro. To try it, follow [the path](../README.md#the-path).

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
| approved | in_progress (automatic when its first task starts, or manual), review (automatic on a change), archived |
| in_progress | done, review (automatic on a change), archived |
| done | in_progress, review (automatic on a change), archived |

A spec goes to `done` only when every task of it, parent tasks included, is `done` or `dropped`; the refusal names the open ones. Dropping a build task (not labelled `research`) sends the spec back to `review`, so it needs a new approval.

Moving a spec to `review` publishes its changed card trees as documents; the automatic move on a change does not. The diagram above leaves out `archived` and the moves back; the table has them all.

**Approvals.** `approve --verdict approve|reject` works on a spec in review and needs the approvers group (the local user has every role). One approval suffices. Approving is refused (conflict, naming each open decision with a link) while a [decision](decision-trees.md) of the spec is open; locked, replaced and withdrawn decisions do not count, and reject is not gated. `notify.spec_url` sets the link (default the approvals page under `server.public_url`). An agent approves only on the user's go-ahead for that spec (in the conversation or a standing instruction); the server lets an agent approve or reject only when its login is in the group named by `auth.agent_approval_group` ([off by default](../guides/agents.md#which-agents-may-approve)); no started task of the spec is needed. A tenant in [`auth.web_only_approval`](../guides/agents.md#approving-only-in-the-web-page) (off by default) is approved or rejected only in the web page. any-sdd enforces the role and both settings, not the go-ahead: that is an instruction to the agent. It records the verdict, note, who approved and the latest document versions it covered. Who is named is `agent:<name>` for an agent token (see [agents](../guides/agents.md)), else the login's `preferred_username`, else the subject. Answers to decisions are named the same way: `by_name` on an approval and `decided_by_name` on a decision, next to the token subject in `by` and `decided_by`. Records written before names were kept read `unknown`. The record does not prove that a person acted: an agent that holds a person's login or drives their browser is recorded as that person, and so is any agent whose token client is not in `auth.agent_clients`. A reject returns the spec to draft. `approvals` lists them.

**A change after approval** sends the spec back to `review`, whoever makes it:

- a new version of the `plan` or `impl_plan` document, also with the same text
- a build task (not labelled `research`) that is added, gets another title or body, is dropped or is restored from dropped; removing the `research` label makes a task a build task, so it counts too
- a person changes a decided answer, retires a decided decision or edits its options (not only its estimates)

Moving a task through its other statuses, comments, new questions, first answers, assignee, other labels, edges, other documents and research tasks do not count. Neither do changes made before the server had this rule: the spec stays as it is until the next change. Tasks that are in_progress or in review may finish; other build tasks wait until the spec is approved again. The approval page, `spec get` and `changes_since_approval` (API, MCP) list what differs from the last approval. So write the plan, the implementation plan and the tasks before approval. The admin import from another system does not send a spec back. An archived spec takes no change.

## Tasks and the graph

**Tasks.** `T-<n>` (to-dos draw from the same numbers), belonging to one spec, with an optional assignee. What only a person can do is a [to-do](../reference/api.md), a choice a person must make is a decision, and a wait on a date, soak or release is the spec's [waiting note](../reference/api.md#waiting-note). Statuses:

| From | To |
|---|---|
| todo | in_progress, dropped |
| in_progress | review, todo, dropped |
| review | done, in_progress |
| done | todo |
| dropped | todo |

**Acceptance.** By convention a task body has an `Acceptance` section saying what must be true for it to count as done; the server does not check it.

**Evidence.** An agent moves a task to done only with a non-empty `evidence` text (a test run, commit or log line, at most 1000 characters), given with the move or stored before; any-sdd checks that it is there, not that it is true. A move back to todo or in_progress clears it, so the next close needs new evidence. An agent cannot remove the evidence of a done task. People need none, and neither does dropping a task or importing one as done. Set it with `task_update` or `task update --evidence`.

**Locked text.** Once work on a task has started (it was ever in_progress, review or done, also when it is back in todo), its title and body cannot be changed. Comments, assignee, labels and status still can.

**Approval first.** While the spec is draft or review, no task moves to in_progress and none is created as in_progress or review, for people and agents. Exception: tasks labelled `research`. That label is set when the task is created, never added later, and cannot be removed once the task has left todo or was ever started; the approval page lists those tasks. The one other exception is an agent of a client listed in [`auth.autonomous_agents`](../guides/agents.md#starting-before-approval) (none by default).

**Edges.** `part_of` links a task to a parent task of the same spec and forms the deliverable tree. `depends_on` links any spec or task to any other. An edge that would close a cycle is refused.

**Dependencies between specs** also bind their order and start, for direct edges to a spec that is not done or archived:

- Within one status, a spec stays ranked below the specs it depends on. A move that breaks this is refused, and so is a new edge that the ranks already contradict. A status change reorders nothing; a contradiction it creates is fixed by a move.
- A spec cannot go to in_progress or done, also not by starting one of its tasks.

The error names both specs, like `S-12 depends on S-9`.

**Blocked** is derived and never stored: a node is blocked while a `depends_on` target is not satisfied (task done or dropped, spec done or archived). `task list --blocked` lists them and `graph` marks them. A task is also blocked while a decision scoped to it is open (`blocked_by_decisions`); answering or retiring the decision unblocks it. Such a task cannot be moved to `in_progress` (conflict, naming the question); one already running may still go to `review` or `done`, or back to `todo`. A locked or spec-level decision blocks no task. The spec progress `blocked` list includes such tasks.

**Progress.** Leaves are tasks without `part_of` children. A spec or a task subtree shows `done leaves / non-dropped leaves`, in `spec get` and `graph`.

## Retro, history and search

The **retro** is the document of kind `retro`: what was learned. Finished specs can be searched once they are pushed to [any-rag](../guides/rag.md).

**History.** Every write appends an event (`spec_created`, `doc_put`, `spec_status`, `approval`, task and edge changes) with actor and time; `history` pages through them in order.

**RAG links.** `[[rag:<collection>/<path>]]` in a card or document body (outside fenced code and inline code spans) links an any-rag document. Like the decision marker it is text: it survives split, join, explode, import and publish, and pages and any-rag files turn it into a link to `<rag.url>/documents/<collection>/<path>` when they are produced. See the [any-rag guide](../guides/rag.md).
