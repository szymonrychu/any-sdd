# Limits

What any-sdd does not do, or does only partly.

- **Questions are not asked for you.** any-sdd stores the decision tree and blocks approval while a question is open. Asking good questions is the work of a person or an agent; no skill for that ships with it.
- **No decision or comment commands in the CLI.** Use MCP, the HTTP API or the web UI.
- **No search.** Lists filter by status, label, assignee and the like. Text search needs [any-rag](guides/rag.md).
- **Specs live in a database, not in your repository.** Documents are Markdown text; there are no file attachments.
- **No login means no access control.** Without `auth.oidc.issuer` every caller is the local user, who holds every role by default (`local.principal.groups` can narrow that). The server then listens on loopback only, unless you pass `--insecure`.
- **SQLite fits one replica.** Use Postgres for several.
- **No sync between instances.** A local database and a server do not merge. [Admin backup](guides/admin-backup.md) moves one database at a time; two per-tenant SQLite files cannot be merged into one.
- **Answers freeze at approval.** A decided decision can be changed only while the spec is in `draft` or `review`.
- **Version 0.x.** Upgrades may change commands, tools and layout; read the [changelog](../CHANGELOG.md).
