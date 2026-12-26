# Agents

An agent reaches any-sdd as an MCP server, either as a child process (stdio) or over HTTP, and can sit next to any-rag in the same client config. The 36 tools and the any-sdd skill are described in the [MCP quickstart](../quickstart/mcp-stdio.md).

## stdio

The client starts `any-sdd mcp`; `--config` points at the config file (see [`examples/mcp-stdio`](../../examples/mcp-stdio)). With `remote.url` set the process proxies to that server.

```json
{"mcpServers": {
  "any-sdd": {"command": "any-sdd", "args": ["mcp", "--config", "/abs/path/.any-sdd/config.yaml"]},
  "any-rag": {"command": "any-rag", "args": ["mcp", "--config", "/abs/path/.any-rag/config.yaml"]}
}}
```

## HTTP

`any-sdd serve` mounts `/mcp` (role `mcp`); any-rag does the same. Behind OIDC send a bearer token, and `X-Any-Sdd-Tenant` when the token grants several tenants. The JSON shape of an HTTP server entry differs per client; the endpoints are:

| Server | Endpoint |
|---|---|
| any-sdd | `https://sdd.example.com/mcp` |
| any-rag | `https://rag.example.com/mcp` |

A client that cannot send `X-Any-Sdd-Tenant` (a claude.ai connector) uses `https://sdd.example.com/t/<tenant>/mcp`: it works as `/mcp` with that header (same grant check, 403 when the tenant is not granted or a header names another one), with its own metadata at `/.well-known/oauth-protected-resource/t/<tenant>/mcp`.

## Agents with an identity

`auth.agent_clients` lists the token clients (the `azp` claim) that act for an agent. Their requests carry two headers:

| Header | Value |
|---|---|
| `X-Any-Sdd-Agent` | the agent, as `<namespace>/<name>`; required |
| `X-Any-Sdd-Session` (another name: `auth.agent_session_header`) | the calling session; optional |

Both are ignored on any other token. Starting a task or calling `subscribe` binds the session to the spec, so that a wake receiver (`notify.url`) can reach it. Such an agent approves a spec or decides only on a spec it started a task of.

## Skill

`any-sdd skills install` writes `.claude/skills/any-sdd/SKILL.md` (`--dir` picks another skills directory, `skills show` prints it). It always overwrites that one file. Over MCP the same text is the resource `any-sdd://skill`; the server instructions are only a short version of it.

```sh ci
any-sdd skills install --dir skills
test -s skills/any-sdd/SKILL.md
```
