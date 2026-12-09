# Changelog

## Unreleased

### Fixed

- CI: serialise the Postgres test packages (`go test -p 1`) so one package no longer drops the shared schema while the other migrates.

### Added

- CLI login (S-296): `any-sdd login` (browser, loopback redirect with PKCE; `--device` for the device grant) and `logout`; the token is cached per remote.url in the user config dir (0600) and refreshed when expired, and `remote.token` still wins over it. Authtest issuer gains authorize, device and token endpoints.
- Repository bootstrap (S-296): Go module, `any-sdd version`, exit codes (78 config, 1 runtime, 2 usage), mise tasks and CI (lint, test, build, licenses, gitleaks).
- Domain types and service seam (`internal/sdd`, S-296): types, references, Service interface and access roles.
- Typed configuration loading (S-296): `internal/config` types and defaults, layered discovery (user file, `.any-sdd/` directories from `$HOME` down, `ANY_SDD_DIR`, `--config`), `ANY_SDD_A__B` env overrides, `${VAR:-default}` expansion and strict decode.
- Configuration validation (S-296): `Validate` (run by `Load`), `ValidateServe`, structurally redacted `Redacted` and `DatabaseFor`.
- Domain rules and graph (`internal/sdd`, S-296): transition tables, input validation and pure graph functions (blocked-by, rollup, cycle check, Mermaid).
- Forward-only goose migrations for SQLite and Postgres (`internal/migrations`): specs, versioned documents, approvals, tasks, edges, events and the RAG cursor; Postgres CI job.
- Config commands (S-296): `any-sdd config validate|show|schema`, root flags `--config`, `--tenant`, `-o/--output` and `--log-level`, and generated references (`docs/reference/config.schema.json`, `config.md`, `cli/`) gated in CI by `mise run docs:gen`.
- HTTP API library (`internal/api`, S-296): `/api/v1` routes over `sdd.Service`, auth wrapper, health, readiness, RFC 9728 metadata, MCP and UI mounts, bind check. Copied and trimmed from any-rag.
- MCP server library (`internal/mcpserver`, S-296): 15 tools over `sdd.Service` on the official go-sdk, stdio (drained on EOF) and stateless streamable HTTP, public error messages; embedded `any-sdd` skill (`internal/skills`) used as server instructions and installable as SKILL.md.
- OIDC bearer authentication and tenancy (`internal/auth`, S-296): go-oidc verifier with an asymmetric algorithm allowlist, symmetric clock skew and a JWKS refetch floor, groups claim path, prefix and map, tenants granted by groups and selected with `X-Any-Sdd-Tenant`; in-process test issuer (`internal/auth/authtest`). Copied and trimmed from any-rag.
- Store and `any-sdd migrate` (S-296): `internal/store` for SQLite and Postgres (one SQL text per statement, tenant-scoped, status-guarded updates) with specs, versioned documents, approvals and event append; `any-sdd migrate` applies migrations to the local database and exits (`-o json` prints driver and version).
- Store tasks, edges and history (S-296): tasks with guarded status updates and filters, edges (duplicate is ErrExists, a cycle within the relation is ErrConflict), tenant-scoped statuses and titles of graph endpoints, event reads (after seq, spec, task, time bound, limit) and the per-tenant RAG cursor.
- Local engine (`internal/engine`, S-296): `sdd.Service` over the store with per-tenant role checks (read, write, approve), spec, document and approval methods, guarded status transitions and an event per write; task, edge, graph and history methods return not implemented until the task store lands.
- Local engine (`internal/engine`, S-296): `sdd.Service` over the store with per-tenant role checks (read, write, approve), spec, document and approval methods, guarded status transitions and an event per write.
- Store tasks, edges and history (S-296): tasks with guarded status updates and filters, edges (duplicate is ErrExists, a cycle within the relation is ErrConflict), tenant-scoped statuses and titles of graph endpoints, event reads (after seq, spec, task, time bound, limit) and the per-tenant RAG cursor.
- Engine tasks, edges, graph and history (S-296): task create/get/update/list with guarded transitions, derived `blocked` and the automatic approved to in_progress spec move on the first task start; edges with endpoint, tenancy and part_of checks; the spec graph with external dependencies, leaf progress and Mermaid; `GetSpec` progress and blocked-by; history filters; the RAG event feed (`RAGCursor`, `SetRAGCursor`, `PendingEvents` behind a 10s settle window).
- Spec commands (S-296): `any-sdd whoami`, `spec create|list|get|update`, `doc put|get|versions` (`--file -` for stdin, `--header` for an impl_plan) and `approve`/`approvals`, running the local engine or, via `cli.WithRemote`, the remote client when `remote.url` is set; `-o json` prints the sdd value.
- Task commands (S-296): `task create|get|list|update` (`--body-file -` for stdin, `--blocked` filter), `edge add|rm`, `graph <spec> [--mermaid]` and `history` (`--spec`, `--task`, `--after`, `--limit`); refs are `S-n` or `T-n`, a malformed or wrong-type ref is a usage error and a cycle is a runtime error.
- Remote client (`internal/client`, S-296): `sdd.Service` over the `/api/v1` API, so every CLI command proxies to the remote when `remote.url` is set; HTTP statuses map back to the sdd sentinels, tenant selection via `X-Any-Sdd-Tenant`, https required for tokens off loopback, redirects refused.
- Serve and MCP commands (S-296): `any-sdd serve` (roles api and mcp; refuses a non-loopback bind without an issuer unless `--insecure`; ui and worker are rejected until they exist), `any-sdd mcp` over stdio (stdout carries only JSON-RPC; proxies to `remote.url` when set) and `any-sdd skills show|install`.
- OIDC bearer authentication and tenancy (`internal/auth`, S-296): go-oidc verifier with an asymmetric algorithm allowlist, symmetric clock skew and a JWKS refetch floor, groups claim path, prefix and map, tenants granted by groups and selected with `X-Any-Sdd-Tenant`; in-process test issuer (`internal/auth/authtest`). Copied and trimmed from any-rag.
