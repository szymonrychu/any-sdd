# Quickstart: MCP over stdio

Builds on: [step 4](4-approve-and-deliver.md)

New here: how an agent reaches any-sdd through MCP (the Model Context Protocol, how agents call tools). The example creates a spec in its own database.

An MCP client starts `any-sdd mcp` as a child process. It serves 36 tools (`spec_create`, `spec_list`, `spec_get`, `spec_update`, `spec_move`, `doc_put`, `doc_get`, `approve`, `task_create`, `task_get`, `task_update`, `task_list`, `task_tree_create`, `edge_add`, `edge_remove`, `graph`, `history`, `card_add`, `card_update`, `card_move`, `card_delete`, `card_split`, `card_join`, `card_explode`, `card_tree_add`, `outline_import`, `outline_get`, `outline_publish`, `comment_add`, `comment_list`, `decision_add`, `decision_decide`, `decision_list`, `subscribe`, `unsubscribe`, `subscription_list`) on stdin and stdout, using the local database of its config as the local principal. Stdout carries only protocol frames; logs go to stderr. `doc_put` takes any kind (custom ones too) and splits the body at its headings into that kind's card tree. The server instructions carry the lifecycle in short and the resource `any-sdd://skill` the full any-sdd skill.

Speak the protocol by hand: initialize, list the tools, create a spec. The server answers every request it read before stdin closes, then exits.

```sh ci
export ANY_SDD_DATABASE__URL="file:$PWD/mcp-stdio.db"
printf '%s\n' \
  '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"quickstart","version":"0"}}}' \
  '{"jsonrpc":"2.0","method":"notifications/initialized"}' \
  '{"jsonrpc":"2.0","id":2,"method":"tools/list"}' \
  '{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"spec_create","arguments":{"name":"from-mcp","title":"Created over MCP"}}}' |
  any-sdd mcp 2>/dev/null >mcp.out
any-sdd skills show >/dev/null
grep -q '"name":"graph"' mcp.out
grep -q 'from-mcp' mcp.out
any-sdd spec list
```

Register it in an MCP client as a command with the database URL in its environment:

```json
{"mcpServers": {"any-sdd": {"command": "any-sdd", "args": ["mcp"],
  "env": {"ANY_SDD_DATABASE__URL": "file:/home/me/sdd.db"}}}}
```

Install the skill for Claude Code with `any-sdd skills install` (writes `.claude/skills/any-sdd/SKILL.md`, `--dir` picks another skills directory; `skills show` prints it). [`examples/mcp-stdio`](../../examples/mcp-stdio) holds a config file and a client entry that passes it with `--config`.

With `remote.url` set the same command proxies every tool call to the remote. It then starts even without a valid login: each tool call answers `login required: run 'any-sdd login'`, and after a new login the next call works without restarting the MCP client. See [remote client](remote-client.md).

Next: [step 6, a service for a team](service.md).
