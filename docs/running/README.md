# Running any-sdd

One binary, several ways to run it. Each way has one page.

| Mode | Page |
|------|------|
| Local CLI | [step 1](../quickstart/1-first-spec.md#the-local-cli) |
| MCP over stdio | [step 5](../quickstart/mcp-stdio.md) |
| Service: HTTP API, MCP over HTTP, container | [step 6](../quickstart/service.md) |
| Remote client | [remote client](../quickstart/remote-client.md) |
| Kubernetes via the chart | [kubernetes.md](kubernetes.md) |
| Web UI | [web-ui.md](web-ui.md) |

Guides: [agents](../guides/agents.md), [OIDC and tenants](../guides/oidc-and-tenants.md), [any-rag push](../guides/rag.md), [operations](../guides/operations.md).

Get the binary first: [install](install.md). The keys are in the [configuration reference](../reference/config.md).

CI runs every `sh ci` block of the quickstarts, the guides and the web UI page (`mise run docs:quickstart`); the chart is linted and rendered by `mise run check:chart`.
