# Quickstart: service and container

Builds on: [step 5](mcp-stdio.md)

New here: one long-running server that a team shares, over HTTP and MCP.

`any-sdd serve` runs the HTTP API (`/api/v1`), the MCP endpoint (`/mcp`) and the [web UI](../running/web-ui.md) on one listener, per `server.roles` (`api`, `mcp`, `ui`, `worker`; the default is `api,mcp,ui`). It listens on `server.listen` (default `127.0.0.1:8080`, override with `--listen`), migrates the database at start, serves `/healthz` and `/readyz`, and shuts down gracefully on SIGINT or SIGTERM. Without `auth.oidc.issuer` every client is the local principal, so the server refuses a listen address that is not loopback unless `--insecure` is given. Start it on loopback and use the API:

```sh ci
export ANY_SDD_DATABASE__URL="file:$PWD/service.db"
(exec any-sdd serve --listen 127.0.0.1:7878 2>/dev/null) &
server=$!
curl -sf --retry 30 --retry-delay 1 --retry-connrefused http://127.0.0.1:7878/readyz
curl -sf -X POST http://127.0.0.1:7878/api/v1/specs -H 'Content-Type: application/json' \
  -d '{"name":"api-demo","title":"API demo","labels":[]}'
curl -sf http://127.0.0.1:7878/api/v1/specs | grep -q '"api-demo"'
curl -sf http://127.0.0.1:7878/mcp -H 'Content-Type: application/json' -H 'Accept: application/json, text/event-stream' \
  -d '{"jsonrpc":"2.0","id":1,"method":"tools/list"}' | grep -q '"name":"spec_create"'
kill "$server"
```

`/mcp` is streamable HTTP, stateless, with the same tools as [step 5](mcp-stdio.md): point an MCP client at the server's `/mcp` URL. With `auth.oidc.issuer` set, callers send a bearer token, and an unauthenticated MCP request gets a 401 that points at the issuer (RFC 9728 metadata at `/.well-known/oauth-protected-resource`, using `server.public_url`). The routes are in the [API reference](../reference/api.md), and [`examples/service`](../../examples/service/config.yaml) is a config for this setup without the web UI.

## Run it for real

- Storage: SQLite (`database.driver: sqlite`) fits one replica; for several use Postgres (`database.driver: postgres`, `database.url` from `ANY_SDD_DATABASE__URL`).
- Auth: set `auth.oidc.issuer` and the [other OIDC keys](../guides/oidc-and-tenants.md). Without an issuer only a loopback listen address is accepted unless `--insecure`.
- any-rag: `any-sdd rag push` uploads rendered specs, and the `worker` role does it on `rag.interval`, see [any-rag push](../guides/rag.md).
- Cluster: use the [Helm chart](../running/kubernetes.md).

## Container

The release image `ghcr.io/szymonrychu/any-sdd` (multi-arch, non-root) runs `any-sdd serve` on port 8080; CI runs this block verbatim against the snapshot image:

```sh image
docker run -d --rm --name any-sdd -p 127.0.0.1:8080:8080 \
  ghcr.io/szymonrychu/any-sdd:latest serve --listen 0.0.0.0:8080 --insecure
curl -sf --retry 30 --retry-delay 1 --retry-connrefused --retry-all-errors http://127.0.0.1:8080/readyz
```

`docker stop any-sdd` stops it. `--insecure` is acceptable here only because the port is published on loopback. For anything shared set `auth.oidc.issuer` and put TLS in front, then use the [remote client](remote-client.md). The image keeps its SQLite file inside the container: mount a volume or use Postgres (`database.driver: postgres`) for data you want to keep.

Logins come from an OIDC provider (your single sign-on), and tenants (separate sets of specs) from its groups: see [OIDC and tenants](../guides/oidc-and-tenants.md) and [`examples/oidc`](../../examples/oidc/config.yaml).

Next: [step 7, specs searchable in any-rag](../guides/rag.md).
