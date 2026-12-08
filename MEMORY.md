# Memory

Non-obvious decisions, newest last. Each entry: date, decision, why.

- 2026-12-08: any-sdd copies and trims any-rag's config, auth, login and web code instead of sharing a Go module (S-296 Q1): a shared module couples release cycles of two repos for a few thousand lines. The cost is drift: security fixes in the copied packages are ported by hand.
- 2026-12-08: CI installs tools through jdx/mise-action and runs mise tasks, so local and CI toolchains match (one pin in mise.toml); gitleaks runs as the pinned CLI from mise, not gitleaks-action, which needs a license key for organisations.
- 2026-12-08: Version defaults come from runtime/debug.ReadBuildInfo when ldflags are absent, so `go install` builds report something useful.
- 2026-12-08: `cli.ExitCode` maps `*ConfigError` (78) and `*UsageError` (2) through errors.As; any-rag's config.ErrInvalid sentinel is not copied until the config package lands.
- 2026-12-08: There is no "spec" document kind: the plan document is the spec document, so DocKinds are plan, research, impl_plan, retro.
- 2026-12-08: config drops any-rag's embedders, models, collections, meta, skills, queue, sync, metrics, access rules and globs, claims.tenant and tenancy.require_claim (KISS, S-296): any-sdd has no search, queue or sync, and tenants come only from `tenancy.tenants`. Roles are four flat groups lists (readers, writers, approvers, admins) instead of path rules.
- 2026-12-08: the default `database.url` is empty in `Default()` and derived from `data_dir` after the merge when the user set none and the driver is sqlite; an explicit url never moves.
- 2026-12-08: every decode failure wraps `config.ErrInvalid` so the CLI can map it to exit 78; `cli.ExitCode` still needs that mapping wired when the first command loads config.
- 2026-12-08: `Validate` (run by `Load`) does not check `server.roles`; only `ValidateServe` does, so client commands never fail on a role they do not use.
- 2026-12-08: `DatabaseFor` is a pure path builder (`<data_dir>/tenants/<tenant>.db`) and is the only place a per-tenant sqlite file is derived; the store (step 07) creates the directory when it opens the file. The CLI reads `ANY_SDD_TENANT` itself.
- 2026-12-08: every validation failure wraps `config.ErrInvalid` as well.
- 2026-12-08: part_of links only a task to a task (a spec is never a child); depends_on may link any node to any node. Satisfied means task done or dropped, spec done or archived.
- 2026-12-08: Blocked is derived on read from depends_on edges and target statuses (BlockedBy), never stored; a stored flag drifted from reality in agents-taskboard migration 0010.
- 2026-12-08: Rollup leaves are tasks with no part_of child; dropped leaves are excluded from Total so a dropped task does not hold a spec below 100 percent.
- 2026-12-08: Migrations are forward-only (no Down sections), one `00001_init.sql` per dialect; `Run` returns the schema version because any-sdd has no sync and so no instance id.
- 2026-12-08: Row ids are per-table integer identities, not UUIDv7 as in any-rag: there is no sync, so ids never merge across instances. JSON columns are TEXT in both dialects (KISS); all tables carry `tenant_id` and children use composite `(tenant_id, spec_id)` foreign keys so a cross-tenant reference is refused by the database.
- 2026-12-08: The migrations package keeps the SQLite sidecar lock, busy retry and file-URI path handling copied from any-rag, because concurrent `any-sdd mcp` stdio starts on one tenant file are a real case. Each piece fixed a bug found in any-rag (see its MEMORY 2026-12-05 entries on migrations.Run, isBusy and UNC paths), and `SQLiteDSN` stays exported so the store escapes paths identically.
- 2026-12-08: `ANY_SDD_TENANT` overrides `--tenant`, as in any-rag, so an operator's environment cannot be silently bypassed by a script flag.
- 2026-12-08: generated docs are gated in CI by `TestGeneratedDocsUpToDate` (and the docs job), so reference drift fails the build instead of reaching users.
- 2026-12-08: the config schema is generated with invopop/jsonschema from the config types, so the schema cannot drift from the Go structs by hand edits.
- 2026-12-08: internal/api registers routes through one generic `call` closure (decode, service call, JSON) instead of any-rag's per-handler methods, and documents the route table in the brief instead of an OpenAPI contract test: fewer lines, one place for auth, body limit and error mapping. ErrConflict maps to 409 like ErrExists; the 400 body is the fixed text "invalid input" for service errors (detail only logged).
- 2026-12-08: The stdio transport drains on EOF: the SDK IOTransport closes the connection when stdin hits EOF, so in-flight handlers would lose their responses; the wrapper holds EOF until every request read from stdin has been answered or cancelled.
- 2026-12-08: MCP tool inputs are own structs with omitempty, not embedded sdd input types: the go-sdk marks every field without omitempty as required in the schema, which would force agents to send empty filters and topics.
- 2026-12-08: MCP errors keep the sentinel's own detail only for invalid input and conflict (rule text from sdd); every other error maps to a fixed word, unknown ones to "internal error", so store text never reaches clients.
- 2026-12-08: `skills.Install` always overwrites `<dir>/any-sdd/SKILL.md` (no marker or config skills, unlike any-rag): there is one skill and it is generated.
- 2026-12-08: `internal/auth` derives tenants only from groups (`tenancy.tenants`), never from a tenant claim (S-296 Q6): any-rag's claims.tenant and require_claim paths are dropped, so `MapClaims` returns a Principal only (no error) and an IdP cannot name a tenant the operator did not declare. Without tenants every caller is `tenancy.default_tenant`; the JWKS refetch floor and the go-oidc algorithm allowlist are kept verbatim from any-rag.
