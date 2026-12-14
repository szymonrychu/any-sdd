# HTTP API

Served by `any-sdd serve` under `/api/v1`, JSON in and out. Without `auth.oidc.issuer` every client is the local principal; with it send `Authorization: Bearer <token>` and, when the token grants several tenants, `X-Any-Sdd-Tenant`. `{spec}` is a spec name (or `S-<n>`), `{kind}` one of `plan`, `research`, `impl_plan`, `retro` (`plan` is read-only here: it is published from its card tree), `{id}` a task id (`T-<n>` or `<n>`) on task routes and a card id (`<n>`) on card routes. The CLI and MCP tools take the same inputs; the field names are in the [CLI reference](cli/any-sdd.md).

| Route | Purpose | Success |
|---|---|---|
| `GET /healthz`, `GET /readyz` | liveness, store readiness | 200 |
| `GET /api/v1/whoami` | subject, tenant, groups, admin | 200 |
| `GET /api/v1/specs?status=&label=` | list specs, each with its leaf `progress` and `blocked` | 200 |
| `POST /api/v1/specs` | create `{name,title,labels}` | 201 |
| `GET /api/v1/specs/{spec}` | spec with documents, progress, blockers, approval | 200 |
| `PATCH /api/v1/specs/{spec}` | change `title`, `labels`, `status` | 200 |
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
| `POST /api/v1/decisions` | add `{target,question,options,recommended,chosen,note,card}` to a spec or task (`recommended` and `chosen` default to -1, none); `card` is a card id of the same spec and appends the line `[[decision:<id>]]` to its body in the same write | 201 |
| `POST /api/v1/decisions/{id}/decide` | choose `{chosen,note}` (again to change it) | 200 |
| `GET /api/v1/decisions?spec=&open=` | the decisions of a spec and its tasks, oldest first | 200 |
| `GET /api/v1/tasks?spec=&status=&assignee=&blocked=` | list tasks | 200 |
| `POST /api/v1/tasks` | create `{spec,title,body,kind,assignee,part_of}` | 201 |
| `GET`, `PATCH /api/v1/tasks/{id}` | read; change `title`, `body`, `assignee`, `status` | 200 |
| `POST /api/v1/edges` | add `{from,relation,to}` (`S-1`, `T-2`, `part_of`, `depends_on`) | 201 |
| `DELETE /api/v1/edges?from=&relation=&to=` | remove an edge | 204 |
| `GET /api/v1/history?spec=&task=&after=&limit=` | events in ascending order | 200 |
| `/mcp` | MCP streamable HTTP, same principal | |

Errors are `{"error": "<message>"}` with 400 invalid input, 401 unauthenticated, 403 forbidden, 404 not found, 409 conflict or already exists, 413 body too large.
