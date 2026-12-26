# Concepts

**Spec.** The unit of work, `S-<n>` with a unique lowercase name (`notes-page`), a title and free labels. Its plan document is the spec itself: what, why, scope and design, authored as a tree of cards and published. A spec has a status, documents, tasks, approvals and a history.

**Documents.** Four built-in kinds per spec, plus any custom kind an agent or person names (`adr`, `runbook`, `threat-model`: 2 to 40 lowercase letters, digits, `-` or `_`, starting with a letter; `index`, `tasks`, `spec`, `specs`, `impl-plan` and `research-*` are reserved). Each kind is an append-only series of versions (1, 2, ...; the latest wins, earlier ones stay readable with `doc get --version`) and a card tree that publishes to it. `doc_put` (and `doc put`) splits the body at its Markdown headings into the kind's card tree, replacing it, and stores that tree compiled; `outline_import` (`outline import`) builds a tree from Markdown or, with `from_document`, from the latest version.

| Kind | Holds | Extra field |
|---|---|---|
| `plan` | the spec itself | none |
| `research` | findings that back the plan | `topic` |
| `impl_plan` | the implementation plan | header: goal, architecture, tech_stack, constraints, review_focus |
| `retro` | what was learned | none |
| custom | anything else the spec needs | none |

**Spec statuses.** `draft`, `review`, `approved`, `in_progress`, `done`, `archived`. Changes are guarded: a status moves only from the state it was read in.

| From | To |
|---|---|
| draft | review, archived |
| review | draft (also by a reject), approved (only through `approve`), archived |
| approved | in_progress (automatic when its first task starts, or manual), archived |
| in_progress | done, archived |
| done | in_progress, archived |

**Approvals.** `approve --verdict approve|reject` works on a spec in review and needs the approvers group (the local user has every role). One approval suffices. Approving is refused (conflict, naming each open decision with a link) while a decision of the spec is open; locked, replaced and withdrawn decisions do not count, and reject is not gated. `notify.spec_url` sets the link (default the approvals page under `server.public_url`). An agent approves only on the user's go-ahead for that spec (in the conversation or a standing instruction); the server lets an agent approve only a spec it started a task of. It records the verdict, note, person and the latest document versions it covered. A reject returns the spec to draft. `approvals` lists them.

**Waking the implementor.** With `notify.wake_agents` naming an agent (`<namespace>/<name>`) for the spec's tenant, any-sdd subscribes that agent to a spec at level 2 when it moves to review (and again when it is approved, if the subscription is missing); a level 2 subscription wakes on an approval verdict (approve or reject; one made this way only on approve), and its `/wake` call, or its start path (below), spawns the run. A spec label `wake:<agent>` names another agent instead (the first such label wins) and `wake:none` means nobody; any other `wake:` label is refused as invalid; for a tenant without an entry nothing is subscribed. If the label changes during review, the old agent's review subscription is ended when the spec moves to review or is approved, so exactly the resolved agent is woken. A subscription made this way has origin `review`: until the spec is approved it wakes only on the approve verdict (not on answers, comments, questions or a reject); a real `subscribe` by the agent or an approver replaces it. After approval the agent is woken once each time an approved or in_progress spec becomes ready (the last open decision answered, the `ready` event) and when the owner changes an answer the agent already acted on (it was woken after the earlier answer, or it gave an answer itself before the change; otherwise the change is only listed); a plain answer is listed in the next wake but does not wake. The message names the spec with its link, the reason (`approved`, `follow-ups answered`, `answer changed`, `information requested`, `updates`), the decisions answered since the last wake that was delivered (the first wake lists every answer), oldest answer first, with their answers and the open tasks.

**Answers of the wake receiver.** What any-sdd does with the answer to `POST <notify.url>/wake`:

| Answer | any-sdd does |
|---|---|
| 2xx with a JSON body | the batch is done; the session is kept, replaced by `session_id` when the body names one, and cleared on `disposition` `spawned` without a `session_id` |
| 410 | the session has ended: a new one is started when the agent has a start path, else the subscription ends; a session that subscribed meanwhile gets the batch instead |
| 400, 422 | the subscription is `failed` and shows the error; `subscribe` restarts it |
| anything else (401, 404, 429, 503, no answer) | the same batch is sent again, after `Retry-After` or a growing wait of at most 15 minutes |

**Starting a new session.** `notify.start` maps an agent to a path under `notify.url`; an agent not listed is never started, and it needs `auth.agent_clients`. When a subscription of a listed agent has no session (it is then not sent to `/wake`), or `/wake` answers 410, the same body with the same `idempotency_key` is posted to that path. A 2xx answer names the new session in `session`, which the subscription takes; any other 2xx answer (no name, empty, not JSON) makes the subscription `failed`, so that no further sessions are started. A start that got no answer is retried, so the receiver must deduplicate on `idempotency_key`. 400 and 422 also fail it, 410 ends the subscription, anything else is retried as in the table above. An archived spec starts nothing. Approving a spec also restarts a subscription of a listed wake agent that had ended, unsubscribed ones included, and raises an active one at level 1 or 3 to level 2. On a `wake:none` spec a message holding the approval starts nothing. Subscribing without a session keeps the session of an active subscription.

Only a level 2 subscription on an approved or in_progress spec is told to work it; every other message asks to read and judge.

**Delivery metric.** `GET /metrics` on the views listener (`views.listen`, no token, role `api`) serves `any_sdd_deliveries_total{tenant,spec,agent,kind}` in the Prometheus text format, the deliveries this process made since it started; `kind` is `ping` or `start`.

**Decisions.** A question with 2 to 10 options and a recommended one, on a spec or a task (`decision_add`), open until `decision_decide` chooses one. A card shows a decision where its body holds a line with only `[[decision:<id>]]` (outside fenced code): `decision_add` with `card` appends that line to the card. Pages and the any-rag files replace the line with the question, options and current answer when they are produced, so the answer is always current; the stored text keeps the line, and `doc_get` and `outline_get` return it unchanged. A marker of a decision of another spec, or of none, stays plain text. A question is retired without an answer by `decision_decide` with `replaced_by` (a newer decision of the same spec, never one that is itself retired) or `withdraw`, or by `decision_add` with `replaces`; a retired decision is no longer open, takes no answer, and its marker shows the newest decision of the chain ("replaces decision 11") or, for a withdrawn one, a note that it was withdrawn.

**Decision trees.** A decision can be a follow-up of one option of another decision of the same spec (`decision_add` with `parent` and `parent_option`, an option id from the parent's `option_ids`; the tree has no depth limit). A follow-up is locked, state `locked`, and not open, while its parent is retired, is itself locked, or has not chosen that option (an own answer or nothing chosen locks every follow-up). A locked decision takes no answer, but its earlier answers are kept and show again when the parent switches back. Options carry stable ids, and `decision_decide` with `options` rewrites the list. An answer can be changed only while the spec is draft or review; after approval a first answer is still allowed.

**RAG links.** `[[rag:<collection>/<path>]]` in a card or document body (outside fenced code and inline code spans) links an any-rag document. Like the decision marker it is text: it survives split, join, explode, import and publish, and pages and any-rag files turn it into a link to `<rag.url>/documents/<collection>/<path>` when they are produced. See the [any-rag guide](guides/rag.md).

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

**History.** Every write appends an event (`spec_created`, `doc_put`, `spec_status`, `approval`, task and edge changes) with actor and time; `history` pages through them in order.

**Tenants and access.** Every row belongs to a tenant, the isolation boundary. Locally the tenant is `default` (`--tenant` or `ANY_SDD_TENANT` selects another) and the local principal holds every role. Behind OIDC the tenant and roles come from token groups: `tenancy.tenants[]` grants a tenant to groups and its `access` lists the groups that are `readers`, `writers`, `approvers` and `admins` (admins hold every role). Without a `tenants` list the top-level `access` block applies to the default tenant. See the [configuration reference](reference/config.md).

**Layered config.** Defaults, then the user file, every `.any-sdd/config.yaml` from `$HOME` down to the working directory, `$ANY_SDD_DIR`, `--config`, then `ANY_SDD_<KEY>` environment variables (`__` between levels, for example `ANY_SDD_DATABASE__URL`) and flags.
