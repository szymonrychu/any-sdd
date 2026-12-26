# Pushing to any-rag

Builds on: [step 6](../quickstart/service.md)

New here: specs are copied into [any-rag](https://github.com/szymonrychu/any-rag), a document search service, where agents can find them.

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

Per spec, under `specs/<name>/`, one document each:

- `index.md`: status, progress, approval, Mermaid graph and a "Decisions" section listing every decision of the spec and its tasks with its state, so decisions that no card places are searchable too.
- One file per document kind that exists (`plan.md`, `research-<topic>.md`, `impl-plan.md`, `retro.md`, and `<kind>.md` for a custom kind). A kind with a working-copy card tree is an outline: its cards, each with a link to its own document, and no card text. A kind with published versions and no tree is its latest published body.
- `<kind-file>/card-<id>.md` per card of the working-copy tree (for example `plan/card-12.md`, so `plan.md` has `plan/card-12.md` beside it). It holds the card text under one heading per ancestor, so a search hit names the card's place. Cards come from the working copy, because only it has card ids; the published version is not what is searched.
- `tasks.md` when there are tasks: an outline listing them with links.
- `tasks/T-<n>.md` per task: its text, status, what blocks it and its comments (read in one query per spec).

Text is pushed once: the outline files carry links, the card and task documents carry the text, so a search does not return the same paragraph twice. Search hits carry no document meta, so ids and links are written into the text: the headings and an id line hold the spec, card or task id, the tenant, and a link to the page in the UI. The links use `server.public_url` when it is set and site paths (`/specs/...`) when it is not; on a server with several tenants they name the tenant (`?tenant=<name>`). Only text rendered from now on has these links: a spec changes them at its next event, once, so do not run `rag push --all` for the links alone.

A line `[[decision:<id>]]` in a document becomes the decision (question, options, recommended and chosen option, who answered when, note). Answering a decision records an event, so the next pass uploads the spec again with the new answer. Specs that have had no event since an upgrade are uploaded again after their next one (a comment is enough), or at once with `rag push --all`.

A marker `[[rag:<collection>/<path>]]` in a card or document body (anywhere in a line, outside fenced code) links an any-rag document, for example `[[rag:research/any-sdd/rag-links.md]]`: the collection is the first segment, the path the rest (no empty or `..` segments, no whitespace or `]`); anything else stays plain text. In the pushed text it becomes a Markdown link to `<rag.url>/documents/<collection>/<path>` (the text `<collection>/<path>` when `rag.url` is empty), and the pushed card or document gets a `derived_from` link to each marked document. Links are reconciled through the links API after each upload (the upload's own links field only adds, and one missing target would fail the whole upload): a link whose marker was removed is deleted, so any-sdd owns the `derived_from` links of the documents it pushes. A target that does not exist or that the worker may not read is logged and skipped; it never fails the pass.

Every document carries the meta keys `sdd_spec`, `sdd_kind` (`index`, a document kind, `card`, `tasks` or `task`), `sdd_status`, `sdd_ref` (the spec reference, `S-<id>`) and `sdd_tenant`; card documents add `sdd_card` (the card id) and `sdd_version` (the latest published version of the kind, when there is one), task documents add `sdd_task` (`T-<n>`). Find documents by key with any-rag `find_by_meta`.

Each pass removes what is stale: a document under `specs/<name>/` in the configured collection, tagged `sdd_spec=<name>`, that the spec no longer renders (a deleted card, a dropped task) is deleted from any-rag. An archived spec is pushed like any other, with its status shown, so it stays searchable. Deleting needs the write rule on `specs/**` for the any-sdd principal in any-rag.

## Pushing

`any-sdd rag push` runs one pass for the local tenant (refused when `remote.url` is set). The worker role (`server.roles: [api, mcp, worker]`, not a default) does the same for every tenant read at start, every `rag.interval`; new tenants need a restart.

A pass reads the events after the stored cursor, 500 at a time in seq order, stopping at the first event younger than a 10 second settle window so a slow transaction cannot be skipped. It uploads every spec those events touched, then moves the cursor. A failure leaves the cursor, so the next pass redoes the page; unchanged content is a no-op in any-rag.

`any-sdd rag push --all` uploads every spec of the tenant, archived ones included, whatever the cursor says, then moves the cursor to the last event. Use it once after an upgrade that changes the layout: documents of the old layout are removed as stale.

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
