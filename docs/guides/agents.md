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

## Waking the implementor

With `notify.wake_agents` naming an agent (`<namespace>/<name>`) for the spec's tenant, any-sdd subscribes that agent to a spec at level 2 when it moves to review (and again when it is approved, if the subscription is missing); a level 2 subscription wakes on an approval verdict (approve or reject; one made this way only on approve), and its `/wake` call, or its start path (below), spawns the run. A spec label `wake:<agent>` names another agent instead (the first such label wins) and `wake:none` means nobody; any other `wake:` label is refused as invalid; for a tenant without an entry nothing is subscribed. If the label changes during review, the old agent's review subscription is ended when the spec moves to review or is approved, so exactly the resolved agent is woken. A subscription made this way has origin `review`: until the spec is approved it wakes only on the approve verdict (not on answers, comments, questions or a reject); a real `subscribe` by the agent or an approver replaces it. While the spec is `approved` or `in_progress`, a level 2 subscription is woken by status changes of the spec and its tasks, comments, new blockers, information requests and the `ready` event (the last open decision answered); a plain answer is listed in the next wake but does not wake. In the other statuses only the owner's input wakes it: an approval verdict, an information request, or a changed answer the agent already acted on (it was woken after the earlier answer, or it gave an answer itself before the change; otherwise the change is only listed). Answers change only in `draft` or `review`, because they freeze at approval. The agent's own writes and links never wake it. The message names the spec with its link, the reason (`approved`, `follow-ups answered`, `answer changed`, `information requested`, `updates`), the decisions answered since the last wake that was delivered (the first wake lists every answer), oldest answer first, with their answers and the open tasks.

### Answers of the wake receiver

What any-sdd does with the answer to `POST <notify.url>/wake`:

| Answer | any-sdd does |
|---|---|
| 2xx with a JSON body | the batch is done; the session is kept, replaced by `session_id` when the body names one, and cleared on `disposition` `spawned` without a `session_id` |
| 410 | the session has ended: a new one is started when the agent has a start path, else the subscription ends; a session that subscribed meanwhile gets the batch instead |
| 400, 422 | the subscription is `failed` and shows the error; `subscribe` restarts it |
| anything else (401, 404, 429, 503, no answer) | the same batch is sent again, after `Retry-After` or a growing wait of at most 15 minutes |

### Starting a new session

`notify.start` maps an agent to a path under `notify.url`; an agent not listed is never started, and it needs `auth.agent_clients`. When a subscription of a listed agent has no session (it is then not sent to `/wake`), or `/wake` answers 410, the same body with the same `idempotency_key` is posted to that path. A 2xx answer names the new session in `session`, which the subscription takes; any other 2xx answer (no name, empty, not JSON) makes the subscription `failed`, so that no further sessions are started. A start that got no answer is retried, so the receiver must deduplicate on `idempotency_key`. 400 and 422 also fail it, 410 ends the subscription, anything else is retried as in the table above. An archived spec starts nothing. Approving a spec also restarts a subscription of a listed wake agent that had ended, unsubscribed ones included, and raises an active one at level 1 or 3 to level 2. On a `wake:none` spec a message holding the approval starts nothing. Subscribing without a session keeps the session of an active subscription.

Only a level 2 subscription on an approved or in_progress spec is told to work it; every other message asks to read and judge.

### Delivery metric

`GET /metrics` on the views listener (`views.listen`, no token, role `api`) serves `any_sdd_deliveries_total{tenant,spec,agent,kind}` in the Prometheus text format, the deliveries this process made since it started; `kind` is `ping` or `start`.

## Skill

`any-sdd skills install` writes `.claude/skills/any-sdd/SKILL.md` (`--dir` picks another skills directory, `skills show` prints it). It always overwrites that one file. Over MCP the same text is the resource `any-sdd://skill`; the server instructions are only a short version of it.

```sh ci
any-sdd skills install --dir skills
test -s skills/any-sdd/SKILL.md
```
