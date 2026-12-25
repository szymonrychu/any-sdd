# Importing from another system

`any-sdd admin import-origin` adds specs written elsewhere and keeps who made each item and when. The API, MCP and web UI cannot set dates or authors; this command is the only way. It is an admin command like [admin backup](admin-backup.md): it reads the local config, opens the database directly and needs a local principal with the admin role. Unlike a restore it only adds, so with Postgres the server may keep running.

```sh
any-sdd --config config.yaml --tenant default admin import-origin export.ndjson -o json
```

`-` reads standard input, which also works with the distroless image:

```sh
kubectl exec -i deploy/any-sdd -- /any-sdd --config /etc/any-sdd/config.yaml --tenant default admin import-origin - -o json < export.ndjson
```

The tenant is `--tenant` (else `tenancy.default_tenant`). With `tenancy.tenants` set, a tenant it does not list is refused; for a tenant that comes from the feed pass `--allow-undeclared-tenant`.

## Input

One JSON object per spec, one after another (NDJSON). Unknown fields are refused. Shown here over several lines:

```json
{"external_ref": "old:S-1", "name": "payments", "title": "Payments", "labels": ["old"], "status": "done",
 "origin": {"author": "alice", "created_at": "2024-01-02T03:04:05Z", "updated_at": "2024-02-03T04:05:06Z"},
 "documents": [
   {"external_ref": "old:S-1/plan.md@1", "kind": "plan", "body": "# Payments\n\nWhy and what.\n",
    "origin": {"author": "alice", "created_at": "2024-01-03T00:00:00Z"}}],
 "tasks": [
   {"external_ref": "old:T-1", "title": "Schema", "body": "", "status": "done", "labels": [],
    "origin": {"author": "bot", "created_at": "2024-01-04T00:00:00Z"}},
   {"external_ref": "old:T-2", "title": "API", "part_of": "old:T-1", "depends_on": ["old:T-1"],
    "origin": {"author": "bot", "created_at": "2024-01-04T00:00:00Z"}}],
 "comments": [
   {"external_ref": "old:C-1", "task": "old:T-2", "body": "Looks good.",
    "origin": {"author": "alice", "created_at": "2024-01-05T00:00:00Z"}}],
 "decisions": [
   {"external_ref": "old:D-1", "question": "Which store?", "options": ["Postgres", "SQLite"], "recommended": 0, "chosen": 0,
    "origin": {"author": "bot", "created_at": "2024-01-06T00:00:00Z"},
    "decided": {"author": "alice", "created_at": "2024-01-07T00:00:00Z"}}]}
```

- Every spec, document, task, comment and decision needs `external_ref`, `origin.author` and `origin.created_at` (RFC 3339). `origin.updated_at` of a spec or task defaults to `created_at`.
- The author is stored as `imported:<author>`, never as a login.
- `status`, `kind` and the size limits are those of the API. A spec may have any status; transitions and the approval gate are not applied, and no approval record is written.
- Documents are stored as `doc_put` stores them (headings become cards, the body is compiled again). Versions are numbered in the order listed, so list the oldest first. An `impl_plan` needs its `impl_plan` header.
- `part_of` names a task listed earlier; `depends_on` a task of this or an earlier line. `task` of a comment or decision names a task listed under the same spec; absent means the spec.
- List comments oldest first: they are shown in the order added.
- A decision takes `chosen` (an option index) or `answer` (own text), both with `decided`, or neither (open), and `withdrawn`.
- Ids (`S-n`, `T-n`) are new. `-o json` prints `ids`, the map from `external_ref` for specs and tasks. References to old ids inside texts are not rewritten.

## Try it

One spec with a task and a comment, imported into a scratch database, then imported again:

```sh ci
export ANY_SDD_DATABASE__URL="file:$PWD/import.db"
cat > export.ndjson <<'NDJSON'
{"external_ref":"old:S-1","name":"payments","title":"Payments","origin":{"author":"alice","created_at":"2024-01-02T03:04:05Z"},"tasks":[{"external_ref":"old:T-1","title":"Schema","origin":{"author":"bot","created_at":"2024-01-04T00:00:00Z"}}],"comments":[{"external_ref":"old:C-1","task":"old:T-1","body":"Looks good.","origin":{"author":"alice","created_at":"2024-01-05T00:00:00Z"}}]}
NDJSON
any-sdd admin import-origin export.ndjson | grep 'specs *1 created, 0 skipped'
any-sdd admin import-origin export.ndjson | grep 'specs *0 created, 1 skipped'
any-sdd spec get payments -o json | grep 'imported:alice'
```

## Reruns

Each line is one transaction. An item whose `external_ref` is already in the tenant is skipped and left as it is, also when the source changed since; items added to the source are added. A spec that exists keeps its status and dates, and dependencies are only added for new tasks. A document, comment or decision `external_ref` listed twice in one input stops the run. A failing line stops the run; the lines before it stay, so fix it and run the same file again.

Every import writes history events at the time of the import, so the [any-rag push](rag.md) picks the new specs up.
