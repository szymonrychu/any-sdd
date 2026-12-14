# Pushing to any-rag

any-sdd renders specs to Markdown and uploads them to any-rag, so agents can search them next to other knowledge. It talks to any-rag only through its HTTP API. A pair of configs and a compose file is in [`examples/with-any-rag`](../../examples/with-any-rag).

## Config

| Key | Meaning |
|---|---|
| `rag.url` | any-rag base URL (http or https); required for the worker role and `rag push` |
| `rag.token` | bearer token; set it as `ANY_SDD_RAG__TOKEN`, never in a file; refused with an `http` `rag.url` other than loopback |
| `rag.token_url`, `rag.client_id`, `rag.client_secret` | OAuth client credentials grant against an OIDC any-rag, in place of `rag.token`: the token is fetched and refreshed automatically. Set the secret as `ANY_SDD_RAG__CLIENT_SECRET`, never in a file. Setting both `rag.token` and `rag.client_secret` is an error; `rag.token_url` and an any-rag `rag.url` must be https unless loopback |
| `rag.collection` | target collection, default `sdd`; create it in any-rag first |
| `rag.interval` | pause between worker passes, default `30s`, at least `1s` |

The any-sdd tenant name is sent unchanged as the any-rag tenant, so each tenant here needs an any-rag tenant of the same name that owns the collection. The example any-rag has no OIDC, so its one tenant is `default`, matching `tenancy.default_tenant` in the any-sdd example, so the example sets no token; with `auth.oidc` add `tenancy.tenants` on the any-rag side.

## Files

Per spec, under `specs/<name>/`: `index.md` (status, progress, approval, Mermaid graph), one file per document kind that exists (`plan.md`, `research-<topic>.md`, `impl-plan.md`, `retro.md`, and `<kind>.md` for a custom kind) and `tasks.md` when there are tasks. A line `[[decision:<id>]]` in a document becomes the decision (question, options, recommended and chosen option, who answered when, note), and `index.md` has a "Decisions" section listing every decision of the spec and its tasks with its state, so decisions that no card places are searchable too. Answering a decision records an event, so the next pass uploads the spec again with the new answer. Specs that have had no event since an upgrade are uploaded again after their next one (a comment is enough). Each file carries the meta keys `sdd_spec`, `sdd_kind` (`index`, a document kind or `tasks`) and `sdd_status`.

## Pushing

`any-sdd rag push` runs one pass for the local tenant (refused when `remote.url` is set). The worker role (`server.roles: [api, mcp, worker]`, not a default) does the same for every tenant read at start, every `rag.interval`; new tenants need a restart.

A pass reads the events after the stored cursor, 500 at a time in seq order, stopping at the first event younger than a 10 second settle window so a slow transaction cannot be skipped. It uploads every spec those events touched, then moves the cursor. A failure leaves the cursor, so the next pass redoes the page; unchanged content is a no-op in any-rag.

```sh ci
mkdir -p .any-sdd
cat >.any-sdd/config.yaml <<'YAML'
rag:
  url: http://any-rag.example.com
  collection: sdd
server:
  roles: [api, mcp, worker]
YAML
any-sdd config validate
```
