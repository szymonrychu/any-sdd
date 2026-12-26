# Limits

What any-sdd does not do, or does only partly.

- **Questions are not asked for you.** any-sdd stores the decision tree and blocks approval while a question is open. Asking good questions is the work of a person or an agent; no skill for that ships with it.
- **No decision or comment commands in the CLI.** Use MCP, the HTTP API or the web UI.
- **No search.** Lists filter by status, label, assignee and the like. Text search needs [any-rag](guides/rag.md).
- **Specs live in a database, not in your repository.** Documents are Markdown text; there are no file attachments.
- **No login means no access control.** Without `auth.oidc.issuer` every caller is the local user with every role. The server then listens on loopback only, unless you pass `--insecure`.
- **SQLite fits one replica.** Use Postgres for several.
- **No sync between instances.** A local database and a server do not merge. [Admin backup](guides/admin-backup.md) moves a whole database, not single per-tenant SQLite files.
- **Answers freeze at approval.** A decided decision can be changed only while the spec is in `draft` or `review`.
- **Version 0.x.** Upgrades may change commands, tools and layout; read the [changelog](../CHANGELOG.md).
