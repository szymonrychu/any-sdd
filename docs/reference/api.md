# HTTP API

Served by `any-sdd serve` under `/api/v1`, JSON in and out. Without `auth.oidc.issuer` every client is the local principal; with it send `Authorization: Bearer <token>` and, when the token grants several tenants, `X-Any-Sdd-Tenant`. `{spec}` is a spec name (or `S-<n>`), `{kind}` one of `plan`, `research`, `impl_plan`, `retro` (`plan` is read-only here: it is published from its card tree), `{id}` a task id (`T-<n>` or `<n>`) on task routes and a card id (`<n>`) on card routes. The CLI and MCP tools take the same inputs; the field names are in the [CLI reference](cli/any-sdd.md).

An answer about a single spec or task (create, read, update, move; over MCP too) carries `url`, its page in the web UI (`<server.public_url>/specs/S-<n>` or `/tasks/T-<n>`, with `?tenant=<tenant>` when the server is configured for several tenants). It is left out without `server.public_url` or the `ui` role; lists and the task tree create have none.

| Route | Purpose | Success |
|---|---|---|
| `GET /healthz`, `GET /readyz` | liveness, store readiness | 200 |
| `GET /api/v1/whoami` | subject, tenant, groups, admin | 200 |
| `GET /api/v1/tenants` | `{tenants,default}`: the tenants the caller is granted, and `tenancy.default_tenant` when granted; ignores `X-Any-Sdd-Tenant` | 200 |
| `GET /api/v1/specs?status=&label=` | list specs in priority order (rank 1 first), each with its leaf `progress` and `blocked` | 200 |
| `POST /api/v1/specs` | create `{name,title,labels}` | 201 |
| `GET /api/v1/specs/{spec}` | spec with documents, progress, blockers, approval | 200 |
| `PATCH /api/v1/specs/{spec}` | change `title`, `labels`, `status` | 200 |
| `POST /api/v1/specs/{spec}/move` | rank the spec before or after another `{relative_to,position}` (`position` is `before` or `after`) | 200 |
| `GET /api/v1/specs/{spec}/docs/{kind}?version=` | read a document (latest by default) | 200 |
| `POST /api/v1/specs/{spec}/docs/{kind}` | store the next version `{body,note,topic,impl_plan,split_level}` of any kind (built-in or custom); the body's headings rebuild the kind's card tree and the compiled tree is stored | 201 |
| `GET /api/v1/specs/{spec}/docs/{kind}/versions` | list versions | 200 |
| `GET`, `POST /api/v1/specs/{spec}/approvals` | list; approve or reject `{verdict,note}` | 200, 201 |
| `GET /api/v1/specs/{spec}/graph` | nodes, edges, rollup and Mermaid | 200 |
| `POST /api/v1/specs/{spec}/cards` | add one card `{kind,topic,parent,position,title,body}`; the first card of a tree is its root (`parent` 0) | 201 |
| `POST /api/v1/specs/{spec}/cards/tree` | add nested `nodes` (`{title,body,children}`) under `parent` at `position` in one call (`kind`, `topic` pick the tree); returns the new cards depth first | 201 |
| `PATCH`, `DELETE /api/v1/specs/{spec}/cards/{id}` | change `title`, `body`; delete the card and its subtree | 200, 204 |
| `POST /api/v1/specs/{spec}/cards/{id}/move` | move the branch `{parent,position}` | 200 |
| `POST /api/v1/specs/{spec}/cards/{id}/split` | cut the body at rune offset `at`; the tail becomes the next sibling titled `title` (returned) | 200 |
| `POST /api/v1/specs/{spec}/cards/{id}/join` | merge into the previous sibling (returned) | 200 |
| `GET /api/v1/specs/{spec}/outline/{kind}?topic=` | the card tree as nested nodes (`[]` when empty) | 200 |
| `POST /api/v1/specs/{spec}/outline/{kind}/import` | build the tree from `{topic,markdown,title,split_level,replace,from_document}` (markdown, or the latest version with `from_document`); 409 when the tree has cards and `replace` is false; returns the new cards | 201 |
| `POST /api/v1/specs/{spec}/outline/{kind}/publish` | compile the tree to the next document version `{topic,impl_plan,note}`; returns the document | 201 |
| `POST /api/v1/decisions` | add `{target,question,options,recommended,chosen,note,card,replaces,parent,parent_option}` to a spec or task (`recommended` and `chosen` default to -1, none); `card` is a card id of the same spec and appends the line `[[decision:<id>]]` to its body in the same write; `replaces` is an older decision of the same spec that is marked replaced by this one in the same write; `parent` and `parent_option` (both or neither) make it a follow-up of a decision of the same spec (a task decision of the spec counts) under that decision's option id (from its `option_ids`, not the index), and it stays locked until that option is chosen; an unknown parent is a 404, a parent of another spec or an option id it lacks a 400, a retired parent a 409 | 201 |
| `POST /api/v1/decisions/{id}/decide` | exactly one of `options` (the full new list in order, `[{id,text}]`: an entry with an `id` keeps that option, one without adds a new id, 2 to 10 options of 1 to 500 runes; removing the chosen option or one a live follow-up hangs on is a 409), `chosen` (an option index, again to change it), `answer` (an own answer, 1 to 2000 runes, when no option fits; no option is then chosen), `ask` (a request for more information, 1 to 2000 runes; stored as `info_request`, the decision stays open, and an answer or choice clears it), `replaced_by` (a newer decision of the same spec) or `withdraw` (true), with an optional `note` of up to 8000 runes; a replaced or withdrawn decision, an `ask` on a decision that is not open, and `chosen`, `answer` or `ask` on a locked decision (the error names the parent decision and option) is a 409, and so is changing a decided answer once the spec is approved: answers are re-picked only while the spec is draft or review, retiring a decided decision (`replaced_by`, `withdraw`) or editing its options counts as a change, a first answer, the same choice again and retiring an open decision stay allowed; `replaced_by` that names the decision itself or one of its follow-ups is a 400; a call with none of the six is a 400. A decision carries `answer` and `info_request` when set | 200 |
| `GET /api/v1/decisions?spec=&open=` | the decisions of a spec and its tasks, oldest first, each with `option_ids` (stable ids parallel to `options`), and `replaced_by`, `withdrawn`, `parent` and `parent_option` when set, `state` (`open`, `decided`, `locked` or `retired`) and `locked` when true; `open=true` returns the open ones (a locked decision is not open), `open=false` all others | 200 |
| `GET /api/v1/tasks?spec=&status=&assignee=&blocked=` | list tasks | 200 |
| `POST /api/v1/tasks` | create `{spec,title,body,kind,assignee,part_of}` | 201 |
| `GET`, `PATCH /api/v1/tasks/{id}` | read; change `title`, `body`, `assignee`, `status` | 200 |
| `POST /api/v1/edges` | add `{from,relation,to}` (`S-1`, `T-2`, `part_of`, `depends_on`) | 201 |
| `DELETE /api/v1/edges?from=&relation=&to=` | remove an edge | 204 |
| `POST /api/v1/subscriptions` | create or reuse the subscription `{spec,agent,level}` of an agent on a spec (`level` 1 watch, 2 work, the default, 3 delivery); an agent session leaves `agent` out, an approver names it; subscribing again changes the level, clears the `origin` (`review` marks a subscription any-sdd made when the spec moved to review) and resets a failed or ended subscription | 200 |
| `GET /api/v1/subscriptions?spec=` | the subscriptions of a spec, or of the tenant when `spec` is empty: agent, session, level, state (`active`, `ended`, `failed`), last delivery and last error | 200 |
| `POST /api/v1/subscriptions/{id}/end` | end the subscription; its own agent or an approver may; it clears the `origin`, so any-sdd never restarts it when the spec moves to review or is approved | 200 |
| `GET /api/v1/history?spec=&task=&after=&limit=` | events in ascending order | 200 |
| `/mcp` | MCP streamable HTTP, same principal | |
| `/t/{tenant}/mcp` | `/mcp` for one tenant, for clients that cannot send the tenant header | |

Errors are `{"error": "<message>"}` with 400 invalid input, 401 unauthenticated, 403 forbidden, 404 not found, 409 conflict or already exists, 413 body too large.

## Views

`any-sdd serve` with the `api` role also listens on `views.listen` (default `127.0.0.1:8081`; the chart exposes it as the `views` port and the Ingress never routes it). The routes answer JSON behind the same authentication, tenant header and errors as `/api/v1`. `GET /metrics` on the same listener takes no token (see [delivery metric](../guides/agents.md#delivery-metric)).

| Route | Purpose | Success |
|---|---|---|
| `GET /views/board?label=` | `{columns}`: one column per spec status, each spec with `progress`, `blocked`, its allowed `actions` and the statuses a card can move to (`moves`) | 200 |
| `GET /views/spec/{name}` | the spec page data (`view`, `docs`, lifecycle `steps`, next-step `actions`, `open_decisions`) plus the `graph` (nodes with status class, `blocked_by`, derived `contains` edges, open `depends_on`) and the `nodes` table, and `documents` grouped by kind and topic with their versions, newest first | 200 |
| `GET /views/task/{id}` | the task page data (`task`, `blocked_by`, `depends_on`, `required_by`, `part_of`, `children` as `{edge,other,href}`, allowed `next` statuses) plus its `comments` | 200 |
| `GET /views/graph-style` | selectors, status colour slots as Material 3 role names, progress fill, dashed `depends_on` and the dagre layout options | 200 |
