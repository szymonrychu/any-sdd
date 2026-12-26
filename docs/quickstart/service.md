# Quickstart: service and container

Builds on: [step 5](mcp-stdio.md)

New here: one long-running server that a team shares, over HTTP and MCP.

`any-sdd serve` runs the HTTP API (`/api/v1`) and the MCP endpoint (`/mcp`) on one listener, per `server.roles` (default `api,mcp,ui`). Without `auth.oidc.issuer` every client is the local principal, so the server refuses a listen address that is not loopback unless `--insecure` is given. Start it on loopback and use the API:

```sh ci
export ANY_SDD_DATABASE__URL="file:$PWD/service.db"
(exec any-sdd serve --listen 127.0.0.1:7878 2>/dev/null) &
server=$!
curl -sf --retry 30 --retry-delay 1 --retry-connrefused http://127.0.0.1:7878/readyz
curl -sf -X POST http://127.0.0.1:7878/api/v1/specs -H 'Content-Type: application/json' \
  -d '{"name":"api-demo","title":"API demo","labels":[]}'
curl -sf http://127.0.0.1:7878/api/v1/specs | grep -q '"api-demo"'
kill "$server"
```

The routes are in the [API reference](../reference/api.md). The release image `ghcr.io/szymonrychu/any-sdd` (multi-arch, non-root) runs `any-sdd serve` on port 8080; CI runs this block verbatim against the snapshot image:

```sh image
docker run -d --rm --name any-sdd -p 127.0.0.1:8080:8080 \
  ghcr.io/szymonrychu/any-sdd:latest serve --listen 0.0.0.0:8080 --insecure
curl -sf --retry 30 --retry-delay 1 --retry-connrefused --retry-all-errors http://127.0.0.1:8080/readyz
```

`docker stop any-sdd` stops it. `--insecure` is acceptable here only because the port is published on loopback. For anything shared set `auth.oidc.issuer` and put TLS in front, then use the [remote client](remote-client.md). The image keeps its SQLite file inside the container: mount a volume or use Postgres (`database.driver: postgres`) for data you want to keep.

Logins come from an OIDC provider (your single sign-on), and tenants (separate sets of specs) from its groups: see [OIDC and tenants](../guides/oidc-and-tenants.md) and [`examples/oidc`](../../examples/oidc/config.yaml).

Next: [step 7, specs searchable in any-rag](../guides/rag.md).
