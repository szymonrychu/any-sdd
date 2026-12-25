# any-sdd

Spec-driven development service, CLI and MCP server in a single Go binary (any- family).

## What it is

Specs with versioned research, plan, implementation-plan and retro documents, tasks and blockers, guarded status transitions, approvals, and a deliverable graph with progress rollup and history. One command set runs locally on SQLite, over MCP (stdio and streamable HTTP), against a service with an HTTP API and Postgres, or as a remote client of that service with OIDC login. Rendered specs can be pushed into any-rag so they are searchable. Tenants and access roles come from token groups.

## Installation

Build from source with Go (the module needs no cgo):

    go install github.com/szymonrychu/any-sdd/cmd/any-sdd@latest

Release zips and the container image `ghcr.io/szymonrychu/any-sdd` are published with each release; see [install from a release zip](docs/running/install.md).

## Quickstart

    export ANY_SDD_DATABASE__URL="file:$PWD/sdd.db"
    any-sdd spec create notes-page --title "Release notes page"
    any-sdd spec list

Full walk-throughs: [local CLI](docs/quickstart/local-cli.md), [MCP over stdio](docs/quickstart/mcp-stdio.md), [service and container](docs/quickstart/service.md), [remote client](docs/quickstart/remote-client.md). One page per run mode: [docs/running](docs/running/README.md).

## Documentation

- [Concepts](docs/concepts.md): specs, documents, statuses, approvals, tasks, edges, progress, history, tenants
- Guides: [agents](docs/guides/agents.md), [OIDC and tenants](docs/guides/oidc-and-tenants.md), [web UI](docs/running/web-ui.md), [pushing to any-rag](docs/guides/rag.md), [operations](docs/guides/operations.md), [admin backup](docs/guides/admin-backup.md), [importing from another system](docs/guides/import.md); configs in [examples](examples)
- [Configuration reference](docs/reference/config.md) and [JSON schema](docs/reference/config.schema.json)
- [CLI reference](docs/reference/cli/any-sdd.md), [HTTP API](docs/reference/api.md)

## Development

    mise install
    mise run lint
    mise run test
    mise run docs:quickstart

## License

Apache-2.0, see [LICENSE](LICENSE).
