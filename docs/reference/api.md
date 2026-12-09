# HTTP API

Served by `any-sdd serve` under `/api/v1`, JSON in and out. Without `auth.oidc.issuer` every client is the local principal; with it send `Authorization: Bearer <token>` and, when the token grants several tenants, `X-Any-Sdd-Tenant`. `{spec}` is a spec name (or `S-<n>`), `{kind}` one of `plan`, `research`, `impl_plan`, `retro`, `{id}` a task id (`T-<n>` or `<n>`). The CLI and MCP tools take the same inputs; the field names are in the [CLI reference](cli/any-sdd.md).

| Route | Purpose | Success |
|---|---|---|
| `GET /healthz`, `GET /readyz` | liveness, store readiness | 200 |
| `GET /api/v1/whoami` | subject, tenant, groups, admin | 200 |
| `GET /api/v1/specs?status=&label=` | list specs, each with its leaf `progress` | 200 |
| `POST /api/v1/specs` | create `{name,title,labels}` | 201 |
| `GET /api/v1/specs/{spec}` | spec with documents, progress, blockers, approval | 200 |
| `PATCH /api/v1/specs/{spec}` | change `title`, `labels`, `status` | 200 |
| `GET /api/v1/specs/{spec}/docs/{kind}?version=` | read a document (latest by default) | 200 |
| `POST /api/v1/specs/{spec}/docs/{kind}` | store the next version `{body,note,topic,impl_plan}` | 201 |
| `GET /api/v1/specs/{spec}/docs/{kind}/versions` | list versions | 200 |
| `GET`, `POST /api/v1/specs/{spec}/approvals` | list; approve or reject `{verdict,note}` | 200, 201 |
| `GET /api/v1/specs/{spec}/graph` | nodes, edges, rollup and Mermaid | 200 |
| `GET /api/v1/tasks?spec=&status=&assignee=&blocked=` | list tasks | 200 |
| `POST /api/v1/tasks` | create `{spec,title,body,kind,assignee,part_of}` | 201 |
| `GET`, `PATCH /api/v1/tasks/{id}` | read; change `title`, `body`, `assignee`, `status` | 200 |
| `POST /api/v1/edges` | add `{from,relation,to}` (`S-1`, `T-2`, `part_of`, `depends_on`) | 201 |
| `DELETE /api/v1/edges?from=&relation=&to=` | remove an edge | 204 |
| `GET /api/v1/history?spec=&task=&after=&limit=` | events in ascending order | 200 |
| `/mcp` | MCP streamable HTTP, same principal | |

Errors are `{"error": "<message>"}` with 400 invalid input, 401 unauthenticated, 403 forbidden, 404 not found, 409 conflict or already exists, 413 body too large.
