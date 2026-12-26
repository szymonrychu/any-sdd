# Changelog

## Unreleased

Upgrade note: `notify.wake_agent` is replaced by `notify.wake_agents` (tenant to agent); a config with the old key is refused.

### Added

- `notify.start` (agent to path under `notify.url`): a subscription of a listed agent whose session ended (410), or that has none, starts a new session and takes it; approval restarts an ended subscription of such a wake agent.
- `GET /metrics` on the views listener: `any_sdd_deliveries_total{tenant,spec,agent,kind}`.

### Changed

- Documentation: new README and `docs/README.md` with a numbered path from one card to any-rag push; a limits page; `scripts/check-docs.sh` and anchor checks in `check-links.sh`.
- The wake message asks to work the spec only for a level 2 subscription on an approved or in_progress spec; otherwise to read and judge.

## v0.32.0 - 2026-12-26

Upgrade note: `notify.wake_agent` is replaced by `notify.wake_agents` (tenant to agent), and the old key is refused.

### Added

- `notify.start` (agent to path): when the session bound to a subscription has ended, or none is bound, a new one is started through that path. It needs `auth.agent_clients`. Nothing is started while it is empty.
- The counter `any_sdd_deliveries_total` on `/metrics` of the views listener.

### Changed

- With `notify.start`, an approval gets the spec worked unless it is labelled `wake:none`.
- A wake message tells a watcher, or the reader of a spec that is not approved, to read and judge instead of working it.

## v0.31.1 - 2026-12-26

Upgrade note (pgx 5.14.0): PostgreSQL 14 is no longer supported. With `sslmode=verify-ca` in the database URL and no root certificate (`sslrootcert`, `PGSSLROOTCERT` or `~/.postgresql/root.crt`), the server's host name is now verified too, so a certificate for another name fails to connect.

### Security

- pgx 5.14.0 fixes a host name check missing with `sslmode=verify-ca` and no root certificate (GHSA-w722-7wvf-5whx), and two further issues (GHSA-xj8m-whmx-jxhc, GHSA-6h54-xp68-7vc5).

### Changed

- go-oidc 3.22.0, mapstructure 2.6.0, jsonschema-go 0.4.4, x/oauth2 0.38.0.
- Web UI: htmx 2.0.11 and cytoscape 3.35.1.
- The `with-any-rag` compose example uses busybox 1.38.

## v0.31.0 - 2026-12-26

Upgrade note: a page opened before the upgrade by a login with several tenants does not say its tenant, so its text is shown and not saved. Reload such pages.

### Added

- Links to specs and tasks name their tenant (`?tenant=`) on a server with several tenants; answers about a single spec or task carry `url`; `notify.spec_url` accepts `{tenant}`.
- The web UI opens a link in the tenant it names, and its links, forms and redirects name the tenant for logins with several. Logins with one tenant see no change.
- `auth.agent_session_header` picks the header that names the calling session of an agent client (default empty: `X-Any-Sdd-Session`).
- Chart: `notify.token.secretName` (default empty) takes the notify token from an existing Secret, from its key `notify.token.secretKey` (default `token`); `serviceAccount` is then not needed. Session pings stay off until `notify` is configured.

### Changed

- A form saves in the tenant of the page it was opened in; a POST without a tenant, from a login with several, is refused and nothing is saved.
- RAG documents link with `?tenant=` on a server with several tenants. A spec changes its links at its next event; no `rag push --all` is needed.
- MCP instructions and the skill name the tenant in the review page address and say to paste the `url` of `spec_get` and `task_get`.
- A wake answer without `session_id` keeps the session of the subscription.
- A wake answer 410 ends the subscription, unless another session subscribed meanwhile.

## v0.30.3 - 2026-12-26

### Changed

- Go 1.27.5 and go-jose 4.1.9; goldmark 1.8.8, which empties an entity-encoded `javascript:` link that 1.7.13 rendered live.

## v0.30.2 - 2026-12-25

### Fixed

- The MCP server instructions were 11,442 characters and clients cut them after about 2,100. They are now a short text under 1,900 characters (lifecycle, who approves, the review page); the full skill is the new MCP resource `any-sdd://skill`, and `skills install` and `skills show` give it as before.
- The skill and the `approve` tool description no longer let an agent approve just because it owns the spec's work: it approves only on the user's go-ahead for that spec.

## v0.30.1 - 2026-12-25

### Fixed

- go-sdk 1.9.1: integer MCP tool arguments written as `3.0` or `1e2` are accepted.

## v0.30.0 - 2026-12-25

### Added

- `admin import-origin`: add specs with documents, tasks, comments and decisions from another system, keeping their dates, author names (`imported:<author>`) and `external_ref`; a rerun skips what is there. Schema 14 adds `external_ref` to documents, comments and decisions, so a backup of an older version is restored with the older binary first. See `docs/guides/import.md`.
- MCP at `/t/<tenant>/mcp`: the tenant in the address works like the `X-Any-Sdd-Tenant` header, for clients that cannot send one (claude.ai connectors).

## v0.29.1 - 2026-12-23

### Fixed

- Re-release of v0.29.0 (S-89): the v0.29.0 release published the binaries, images and the GitHub release, but pushing its Helm chart to ghcr failed, so no `any-sdd` chart 0.29.0 exists. v0.29.1 ships the same code with its chart.

## v0.29.0 - 2026-12-23

### Added

- Approval gate (S-89): `approve` with the verdict approve is refused (conflict) while the spec has open decisions, for persons and agents alike; the error names each open decision with its question and a link (`notify.spec_url` + `#decision-<id>`, default `server.public_url` + `/specs/{spec}/approvals#decision-<id>`, a relative link without either). Locked, replaced and withdrawn decisions do not count; reject is not gated.
- Ready event (S-89): when the last open decision of an approved or in_progress spec is answered or retired, the spec gets one `decision` event with `op` `ready`, recorded in the same transaction; a decision event that changes an earlier answer carries `changed` and `previous`.
- Schema for the approval gate (S-89): subscriptions carry an `origin` (migration 00012, `review` or empty) and subscriptions return it when set. A `review` origin marks the subscription any-sdd creates for the spec's wake agent when the spec moves to review; the store creates it only if absent and a real subscribe resets it. Nothing else changes yet.
- Schema for the approval gate (S-89): subscriptions carry `woke_to` (migration 00013), the `to` seq of the last delivered batch, 0 before the first, and return it when set. Nothing else changes yet.
- Wake the spec's agent (S-89): with `notify.wake_agent` set, any-sdd subscribes that agent to a spec at level 2 (origin `review`, no session) when it moves to review, and again on `approve` if it is missing; a label `wake:<agent>` (anything but `wake:none` or a valid agent name is refused) picks another agent and `wake:none` nobody, and an agent named by an earlier label loses its review-origin subscription then. Until the spec is approved such a subscription wakes only on the approve verdict. A subscription a person or the agent ends on purpose (`unsubscribe`, the end endpoint) loses its origin and is never restarted; one ended because the label moved keeps it and restarts when the label moves back. The wake label is checked only when labels are set, so a stored malformed one does not block a title edit.
- Wake messages (S-89) carry the spec link, a `reason` (`approved`, `follow-ups answered`, `answer changed`, `information requested`, `updates`), the decisions answered since the previous delivered wake (`woke_to`; the first wake lists every answer) with their answers, oldest answer first, and the open tasks, all escaped and within the size cap, and tell the agent to work that spec.
- Blocked tasks (S-89): a task is blocked while an open decision is scoped to it (`decision_add` on `T-<id>`); tasks return `blocked_by_decisions` (the decision ids) and `blocked` is true, so `task_list` with `blocked`, `task_get`, the spec progress `blocked` list, the wake message's open tasks and the web task page (with a link to the decision) show it. Answering or retiring the decision unblocks the task; locked decisions and decisions on the spec itself block no task. The agent works other tasks and stops when every remaining task is blocked.

### Changed

- Level 2 subscriptions no longer wake on every owner answer (S-89): a plain answer is listed in the next wake. The `ready` event (the last open decision answered, on an approved or in_progress spec) wakes. A changed answer wakes only when the agent already acted on the decision (it was woken after the earlier answer, or it gave the earlier answer itself); otherwise the change is only listed like a plain answer. In review or draft a level 2 subscription still wakes on an approval verdict (approve or reject), questions to the agent and such changed answers. A subscription with origin `review` wakes before approval only on the approve verdict.

## v0.28.0 - 2026-12-22

### Added

- Decision tree view (S-88): the review page shows decisions as an indented, collapsible ARIA tree (keyboard support in `tree.js`, plain list without it) with follow-ups under their parent option, locked follow-ups greyed with what unlocks them and their kept answer, and "Change answer" only while the spec is draft or review. New step-through page `/specs/{name}/decisions/step` answers one decision at a time (breadcrumb, Back, Next, Skip, Whole tree link), with a large entry button on phones. Any-rag text and index name the parent option of a follow-up and its locked state.
- Decision trees (S-88): `decision_add` takes `parent` and `parent_option` (an option id of the parent decision) to make a follow-up that stays locked until that option is chosen; decisions return `state` (`open`, `decided`, `locked`, `retired`) and `locked`. Answers inside a locked branch are kept and show again when the parent switches back. `decision_decide` takes `options`, the full new option list with stable ids, to edit options (not the chosen one or one with a live follow-up).
- Schema for decision trees (S-88): decisions carry stable `option_ids` (1..n, parallel to `options`; existing rows are numbered by migration 00011) and `parent_id`/`parent_option` columns. Decisions now return `option_ids`, and `parent` and `parent_option` when set; nothing else changes.

### Changed

- A locked decision is not open: `decision_list` with `open=true` and the open counts on the pages skip it, and choosing, answering or asking on it is a conflict.
- Answers are frozen once the spec is approved: changing a decided choice or answer is a conflict unless the spec is draft or review (a first answer, the same choice again and retiring an open decision stay allowed; replacing or withdrawing a decided one is frozen too).

## v0.27.1 - 2026-12-21

### Fixed

- An agent approves a spec and chooses on a decision only on a spec it started a task of; a subscription alone no longer counts, since any agent can subscribe itself.

## v0.27.0 - 2026-12-21

### Changed

- An agent (`X-Any-Sdd-Agent`) approves a spec and chooses on a decision only on a spec it holds a work subscription on, which starting a task writes (forbidden otherwise), and its choice never overwrites an already decided decision (conflict).

## v0.26.0 - 2026-12-20

### Added

- Tenancy follows the any-agents projects feed: console projects become live tenants without a restart; declared tenants and reserved names are validated. Chart: projected feed token and service account.

## v0.25.0 - 2026-12-20

### Added

- The web spec page lists the spec's subscriptions (agent, session, level, state, last delivery, last error) and each has an End button.
- Chart: `serviceAccount.create` and `serviceAccount.name`, and `notify.token.enabled` and `notify.token.audience` (default `any-agents-deliver`), which mount a projected ServiceAccount token and set `notify.token_file` to it.
- The worker role runs a notify dispatcher when `notify.url` is set: it sends each subscription's new spec events to the any-agents deliver listener (`POST <notify.url>/wake`, bearer token from `notify.token_file`, one batch per call with an idempotency key), retrying with backoff from 30 s to 15 min. A worker needs `rag.url` or `notify.url`.
- Spec subscriptions: `subscribe(spec, agent?, level?)`, `unsubscribe(spec, agent?)` and `subscription_list(spec?)` (and `/api/v1/subscriptions`) register an agent to be woken about a spec at one of three levels (1 watch, 2 work, 3 delivery). A session that moves a task to in_progress is subscribed at level 2 automatically.
- A token client listed in `auth.agent_clients` acts for a kagent agent: it must send `X-Any-Sdd-Agent` and may send `X-Any-Sdd-Session`, and the events it causes record `agent` and `session` in their detail. The headers of any other token are ignored.
- A decision can be answered with an own answer when no option fits, with the details in the note, and the owner can ask for more information: the decision stays open and shows a "More info asked" badge. `decision_decide`, the API and the web form take `answer` and `ask`; `decision_list` returns `answer` and `info_request`. Agents answer an info request by replacing the decision.

### Changed

- The decision note is a multi-line field that grows with its content, with an Expand editor, and may hold 8000 runes (was 2000).

## v0.24.0 - 2026-12-20

### Added

- Specs link any-rag documents with `[[rag:<collection>/<path>]]` in a card or document body (outside fenced code), for example `[[rag:research/any-sdd/rag-links.md]]`. Like the decision marker it is stored as text and resolved when a page or an any-rag file is produced: pages show a link to `<rag.url>/documents/<collection>/<path>` (plain text when `rag.url` is empty), and pushed files carry the link as Markdown plus a `derived_from` any-rag link to each marked document, kept in sync through the links API (a removed marker drops its link; a missing or forbidden target is logged and skipped). The MCP instructions and the skill mention the marker.

## v0.23.0 - 2026-12-20

### Changed

- Agents may approve specs, answer decisions and move spec statuses on the user's go-ahead or as owner of the spec's work (an agent that started one of its tasks). The `approve`, `spec_update` and `decision_decide` tool descriptions and the any-sdd skill claim flow say so; a block is recorded as a blocker task or an open decision and reported to the user.

## v0.22.0 - 2026-12-20

### Changed

- A caller granted several tenants and sending no tenant header now lands in `tenancy.default_tenant` when it is one of them, instead of being refused.

## v0.21.0 - 2026-12-20

### Added

- Board cards can be dragged on touch screens: a long press lifts a card, dropping it on another lane changes its status, dropping it within its lane changes its rank, and the board scrolls at its edges during a drag.

## v0.20.0 - 2026-12-20

### Added

- The spec tasks map has a Fullscreen toggle (Escape leaves it) that fills the window with the toolbar, legend and info panel.

## v0.19.0 - 2026-12-19

### Changed

- Board cards no longer show Up/Down buttons; reorder by dragging a card within its lane (or spec_move over MCP/API/CLI).

## v0.18.0 - 2026-12-19

### Changed

- The Cards view no longer shows the plan/impl_plan/retro switcher; each document is reached from the spec page Documents table.

## v0.17.0 - 2026-12-19

### Security

- Keycloak logout now ends access: the CLI login no longer requests `offline_access`, the protected resource metadata and the 401 `WWW-Authenticate` scope no longer advertise it (an offline token survives logout), and the bearer verifier rejects tokens whose `typ` claim is not `Bearer` (an ID token is not an access token).

### Changed

- The web UI has a colour e-paper mode (white surfaces, black text and 2px outlines, six accent colours, no motion, shadow or opacity state) for the BOOX Note Air6 C. It replaces the `prefers-contrast: more` palette and is also set by `?theme=epaper` (stored in the browser as `any.theme.v1`; `?theme=standard` clears it).

## v0.16.0 - 2026-12-19

### Added

- Spec priority rank: every spec has a tenant-wide `priority` (1 = highest), and the board lanes and the views board follow it. Drag a card within its board lane to reorder.
- `spec_moved` event, recorded whenever a spec is moved before or after another.
- `spec_move` over MCP, `POST /api/v1/specs/{spec}/move` and `any-sdd spec move <spec>` rank a spec before or after another.
- Existing specs are ranked by ID, newest first. A rank is kept across status changes, and concurrent rank changes are serialised per tenant on postgres.
- The spec list sorts by `priority`, and the choice is remembered like the other sort keys.
- Board cards have Up and Down buttons that work without JavaScript.

### Changed

- `spec_list`, `GET /api/v1/specs` and `any-sdd spec list` now return specs in priority order by default, instead of name order.

## v0.15.0

### Added

- Mermaid fences on the outline, outline-doc and graph pages are drawn as diagrams (mermaid 13.0.0 vendored, no CSP change); an invalid fence stays as text.
- `GET /views/task/{id}` on the views listener returns the task page data: the task, its blocked_by, depends_on, required_by, part_of and children links, the allowed next statuses and the comments. The task page renders as before from the same builder.
- `GET /views/spec/{name}` also returns `documents`: every published document grouped by kind and topic with its versions, newest first, so research documents can be listed per topic.

## v0.14.0

### Added

- A second listener (`views.listen`, default `127.0.0.1:8081`, the chart's `views` port 8081) serves view-model JSON for the any-agents console behind the same authentication and errors as `/api/v1`: `GET /views/board?label`, `GET /views/spec/{name}` and `GET /views/graph-style`. The pages render as before from the same builders.

## v0.13.0

### Added

- `GET /api/v1/tenants` lists the tenants the caller is granted and `tenancy.default_tenant` when it is one of them, without the `X-Any-Sdd-Tenant` header the other routes need.

## v0.12.0 - 2026-12-19

The web UI follows the material-you-compact standard.

### Changed

- Web: the UI follows the material-you-compact standard: compact space, shape and type tokens, Material 3 colour roles from one static scheme (seed `#1F6F78`, light, dark and higher contrast), and self-hosted Google Sans Flex and Google Sans Code instead of Inter and JetBrains Mono.
- Web: below 600px the sidebar stacks, page padding drops to the margin token, tables scroll in their own box and text fields are 16px, so a 360px phone has no horizontal overflow and does not zoom on focus.

### Added

- `mise run test:browser` checks the pages at 360, 768 and 1280px for horizontal overflow, table row height and input font size, and a CI `browser` job runs it. `mise run lint` also runs the design rules check (no hex colour outside `:root`, no px font sizes).

## v0.11.1 - 2026-12-19

Archived specs and their tasks stay searchable in any-rag.

### Fixed

- rag push: an archived spec is pushed like any other (its status is in the rendered documents) instead of having its documents removed, so archived specs and their tasks stay searchable.

## v0.11.0 - 2026-12-19

Every card and every task is its own searchable any-rag document, and `rag push --all` pushes every spec.

### Added

- rag push: every card is its own any-rag document (`specs/<name>/<kind-file>/card-<id>.md`) and every task too (`tasks/T-<n>.md`, with its comments); kind files and `tasks.md` are outlines with links, so search hits name the card or task and its UI link.
- rag push: every document carries `sdd_ref`, `sdd_tenant`, and `sdd_card`, `sdd_version` or `sdd_task` where they apply.
- `any-sdd rag push --all` pushes every spec, archived ones included, whatever the cursor says.

### Changed

- rag push removes documents a spec no longer renders, and every document of an archived spec.

## v0.10.0 - 2026-12-19

The home page is a board of specs by status with drag and drop, the spec list shows the ID and sorts, and documents open in the Document view with a version picker.

### Added

- Web: the home page `/` is a board with a column per spec status. Archived specs are collapsed, columns fill the window, and the Review link opens the approvals page. Specs move between columns by drag and drop only; cards have no move buttons.
- Web: the spec list shows the spec ID first and sorts by id, name, title, status, created, updated or progress. The default is ID descending, and the choice is remembered in a cookie.
- Web: the Document view has a version picker for the working copy and every published version. The Cards tab shows an older version read-only.

### Changed

- Web: old `/docs/{kind}?version=N` and `/versions` links answer 303 to the Document view. The separate `doc.html` and version pages are removed.
- Web: `/static` asset URLs carry a content hash, so a deploy reaches browsers that cached the old files.

## v0.9.0 - 2026-12-16

The identity provider decides how long a web login lasts, and the CLI and stdio MCP refresh their token on every request.

### Added

- Web: the spec page has a next-step bar under the lifecycle stepper with a button for each allowed move (review, start, done, back to draft, archive) and Approve and Reject while in review. The forms return to the spec page through an optional validated `back` field. A move the service refuses (for example done with open tasks) shows its message on the spec page when the form came from it.
- Web UI: the identity provider (Keycloak) alone decides how long a web login lasts; there is no session lifetime setting. The session lives in the database (new table `ui_sessions`, migration 00007, not part of backups) and the cookie is only a random handle; the refresh token is kept and used on use (a request with less than 30 seconds or a quarter of the token lifetime left refreshes, one replica at a time, so refresh-token rotation works). Every refresh reads the ID token again, so a removed group stops working within one token lifetime. A session the identity provider ended goes to sign in with `next` set to the page the person was on. An identity provider that cannot be reached keeps the session and answers 503 with `Retry-After` and a page that says the sign-in is kept, after the identity's expiry plus 30 seconds. Groups no longer sit in a cookie, so any number fits. Logout revokes the refresh token, deletes the session and goes to the identity provider's end session endpoint. The tenant choice survives a new sign-in of the same person.
- Web UI: a POST whose session has ended (401) or cannot be renewed (503) keeps the typed text: the page says nothing was saved and offers "Send again", which posts the same fields to the same path byte for byte, always as the same login in the same tenant it was typed in, even when it meets a second ended session or a 503 (a sealed hidden field is checked before the handler runs; otherwise nothing is saved and the text is kept). The field stays valid for 24 hours and is not single-use, so sending it twice saves it twice. A login in several tenants with none chosen shows the text read-only. The page is `no-store`, shows the fields only after the CSRF check, and htmx requests show it too (401, 403 and 503 answers replace the page body).
- Web UI: a login in several tenants that has not chosen one gets a page with a button per tenant instead of a 403 (API, MCP and POST stay 403), and the sidebar picker no longer shows a tenant as chosen when none is.

### Changed

- Upgrade: everybody signs in once after the upgrade (sessions now live in the database). The schema moves to version 7, so a backup made by v0.8.1 is refused by v0.9.0: export again after the upgrade.
- The CLI and `any-sdd mcp` over stdio ask for the token on every request and refresh it under a lock file next to the cache (a 401 is repeated once with a newer token), so a long command or an MCP session outlives the access token. `mcp` starts without a valid login and answers each call `login required: run 'any-sdd login'`; a new login is picked up without a restart. `any-sdd logout` revokes the refresh token at the identity provider.
- A refused bearer token gets `error="invalid_token"` in `WWW-Authenticate` (RFC 6750), so a client refreshes its token instead of starting a new login; with no token there is no `error`.
- New package `internal/oidcsession` that imports nothing from this module; the same files are kept in any-skills (the reference) and other repos.
- The any-sdd skill documents the claim flow: approval works in the web UI and over MCP for anyone in the approvers group, and an agent that claims a spec's work approves it, then closes the tasks, sets done, writes the retro and archives.
- Markdown in the web UI is rendered as GitHub flavoured Markdown: tables (scrolling inside cards, bordered in documents), strikethrough, autolinks and task lists. Raw HTML is still dropped. Autolinks with a URL goldmark treats as dangerous in links (`javascript:`, `vbscript:`, `file:`, and `data:` except png, gif, jpeg, webp and svg+xml images) get an empty href, and table column alignment is visible.

### Fixed

- The push to any-rag with client credentials fetches a new token when any-rag answers 401 (a token revoked before its expiry) and repeats the upload once.
- CLI: `any-sdd login --device` now sends a PKCE (S256) challenge with the device authorization request and the verifier with the token request, so it works with an identity provider whose client requires PKCE (it failed with "Missing parameter: code_challenge_method"). Refresh is unchanged.

## v0.8.1 - 2026-12-14

Cards in the spec editor and graph show their whole text.

### Changed

- Cards show their full text: spec editor cards grow vertically instead of clipping the title and body, and graph nodes wrap the whole title instead of cutting it at two or three lines. The tree and the graph layout follow the taller cards. Card bodies in the cards view render as Markdown (lists, code blocks, long URLs wrap) and a `[[decision:<id>]]` marker shows a read-only decision block instead of the raw marker. Links in a card body are clickable.

## v0.8.0 - 2026-12-14

Decisions in cards and rendered prose: a marker line places a decision in a card, the review page answers decisions, and decisions can be replaced or withdrawn.

### Added

- Decisions in cards: a line holding only `[[decision:<id>]]` (outside fenced code) in a card or document body marks where a decision belongs, and `decision_add` takes an optional `card` (MCP, `POST /api/v1/decisions`, the client) that appends the line to a card of the same spec in the same write. The stored text keeps the line; any-rag files show the question, options, recommended and chosen option, who answered and when, and `index.md` gains a "Decisions" section listing every decision of the spec and its tasks. A client that does not send `card` sees no change.
- Web: `/specs/{spec}/approvals` becomes the review page (also `/specs/S-<n>/approvals`): the spec's documents, open decisions with answer forms, answered ones, then the approval form; the spec page button reads "Review (N open decisions)". Published documents and the document view of a card tree show a decision block at each marker. `POST /specs/{spec}/decisions/{id}` answers a decision (CSRF token, write role, return to the page by a validated local path); the note field starts with the stored note, so an answer no longer erases the question's context there.
- With the `mcp` and `ui` roles and `server.public_url` set, the MCP instructions name the review address `<public_url>/specs/<spec>/approvals`.
- `docs/reference/api.md` lists the decision routes.
- Replace and withdraw: `decision_add` takes `replaces` (an older decision of the same spec, marked replaced in the same write) and `decision_decide` takes `replaced_by` or `withdraw` instead of `chosen`. A replaced or withdrawn decision is no longer open, takes no answer (409) and keeps its row; `decision_list` and `GET /api/v1/decisions` show `replaced_by` and `withdrawn` when set, and `open` false lists everything no longer open. A marker of a replaced decision shows the newest decision of its chain with "replaces decision N", on pages and in any-rag files. Each change records the `decision` event with op `replaced` or `withdrawn`. Stored in the new columns `replaced_by` and `withdrawn` (migration 00006, included in admin export and import).

### Changed

- `ragpush.Render` takes the decisions of the spec as a fifth argument.
- `decision_decide` and `POST /api/v1/decisions/{id}/decide` take `chosen` as optional: exactly one of `chosen`, `replaced_by` and `withdraw`. An HTTP call that sent none used to choose option 0 and is now a 400. `sdd.Service.Decide` takes a `sdd.DecideInput`.
- The schema version is 6. Admin import accepts only an archive of the same version, so an archive exported by 0.7.0 cannot be imported by 0.8.0: export again after upgrading.

## v0.7.0 - 2026-12-13

Spec list multi-select status filter and status icons, and custom document kinds with doc_put into card trees.

### Added

- Custom document kinds: a spec can hold any document kind besides plan, research, impl_plan and retro (`adr`, `runbook`, `threat-model`: 2 to 40 lowercase letters, digits, `-` or `_`, starting with a letter; `index`, `tasks`, `spec`, `specs`, `impl-plan` and `research-*` are reserved). Each is a versioned document and a card tree, through MCP, the HTTP API, the CLI and the web UI, and is pushed to any-rag as `specs/<name>/<kind>.md`. Stored in the new `custom_docs` table (migration 00005, included in admin export and import). `spec_get` lists the card trees (`trees`), published or not.
- Import a document into cards: `outline_import` takes `from_document` to split the latest published version of the kind at its headings (for documents stored before `doc_put` built cards), and is now one transaction in the engine. HTTP `POST /api/v1/specs/{spec}/outline/{kind}/import`, CLI `any-sdd outline import`.
- Web: the spec page lists every research topic and custom kind with its editor, and has a "New document kind" field. An empty card tree offers "Convert latest document into cards" (when a version exists) and a Markdown paste box.

### Changed

- The spec list filters by several statuses at once: a checkbox chip per status plus `blocked` (an unfinished spec with an unsatisfied depends_on). With no status chosen it shows draft, review, approved, in_progress and anything blocked; done and archived are hidden and the page says how many specs the filter hides. The choice is kept in the URL (`/specs?filtered=1&status=done&status=archived`), so filtered views are linkable; `filtered=1` with nothing checked lists every spec.
- Each spec on the list and on its page has a small status icon left of its name, a distinct shape per status and for blocked (which wins over the stored status), with a tooltip and aria-label.
- `ListSpecs` (API `GET /api/v1/specs`, MCP `spec_list`) sets `blocked` on each spec.
- `doc_put` (MCP, HTTP and `doc put`) accepts every kind, `plan` included, and splits the body at its Markdown headings (down to `split_level`) into the kind's card tree, replacing the tree; the stored version is that tree compiled, so cards and the latest version agree. A body without a single top heading gets a root card titled with the spec title (plan), the topic (research) or the kind.
- MCP `kind` arguments are a pattern instead of an enum, so custom kinds validate.

## v0.6.0 - 2026-12-13

Dagre spec graph, card_explode, admin backup export and import, and a with-any-rag compose fix with a smoke:compose CI check.

### Changed

- The spec graph page draws a tree of status-coloured cards laid out with dagre (left to right or top down): the spec contains its top-level tasks, part_of children hang under their parent, depends_on is a dashed arrow from the dependency to the waiting work (red while the dependency is not done). Cards show the ref, status, title, a blocked or blocker mark and, for parents, the leaf progress as a green fill. Click focuses a card and opens a details panel (waiting on, part of, contains, depends on, needed by, open link), double-click opens the spec or task. A toolbar adds find, hide done and dropped, and fit; the canvas sizes itself to the graph. The node table links every node and shows badges; the Mermaid source is collapsible with a copy button. cytoscape-dagre 4.1.0 (bundles @dagrejs/dagre, MIT) is vendored with its licences.
- `graph` nodes carry `external` for nodes of another spec, and the Mermaid output links the spec to its top-level tasks (`S1 --- T2`).
- The release zips' `THIRD_PARTY_NOTICES/web/` holds the licences of the vendored JavaScript (htmx, cytoscape, cytoscape-dagre, dagre).

### Fixed

- `examples/with-any-rag/compose.yaml` starts on fresh volumes: a `data-init` job hands both named volumes to uid 65532 before the non-root services start (they failed with "unable to open database file"). `ANY_SDD_IMAGE` and `ANY_RAG_IMAGE` pick other images.

### Added

- `mise run smoke:compose` (`scripts/smoke-compose-rag.sh`) runs the with-any-rag example, creates one spec and finds it with an any-rag search; CI runs it in release-dry-run with the snapshot image.
- Split a card at its Markdown headings: MCP `card_explode`, `POST /api/v1/specs/{spec}/cards/{id}/explode` and a "Split by headings" button in the web card editor. Headings (down to a chosen level) become child cards nested by level, appended after the card's existing children; the card keeps its title and the text before the first heading; headings inside fenced code stay in the body. Fixes a document pasted or migrated into one card.
- `any-sdd admin export --out <file>` and `any-sdd admin import <file> [--replace]`: a full backup of every tenant (specs, document versions, approvals, tasks, cards, comments, decisions, edges, history, RAG cursor, ids kept) as a portable `.tar.gz`, restorable into SQLite or Postgres from either. Local only, admin of every tenant. Same archive layout as any-rag's admin backup. See the [admin backup guide](docs/guides/admin-backup.md).

## v0.5.0 - 2026-12-13

Decisions and comments, outline_import and task_tree_create with idempotent external_ref imports and task labels, and graph and history fixes.

### Added

- Decisions: a question with 2 to 10 options, a recommended and a chosen option, on a spec or a task. MCP `decision_add` (open, or already `chosen` for an import), `decision_decide` (choose or change), `decision_list` (`open` filter); HTTP `POST/GET /api/v1/decisions`, `POST /api/v1/decisions/{id}/decide`. Each add and choice records a `decision` event naming the chosen option.
- Comments: append-only remarks on a spec or a task. MCP `comment_add` / `comment_list`; HTTP `POST/GET /api/v1/comments`. Each add records a `comment_added` event.
- Migration 00004 adds the `comments` and `decisions` tables.

- Import support: specs and tasks take `external_ref` (id or URL in the source system, unique per tenant). A create holding a ref that exists returns the existing spec or task instead of a new one, so imports can be re-run; a task ref held by another spec is a conflict. `spec_list` filters by `external_ref`.
- Tasks have `labels` (set on create, `task_update`, `task_tree_create`; `task_list` filters by `label`).
- `task_create` and `task_tree_create` take an initial `status` for imported tasks, set directly and recorded as a `task_status` event with `imported: true`.
- Migration 00003 adds `specs.external_ref`, `tasks.external_ref` and `tasks.labels` with partial unique indexes.
- MCP `outline_import`: builds a card tree from markdown, one card per heading (up to `split_level`), nested by level; headings in fenced code stay in the body. `replace` swaps an existing tree. The inverse of publishing: a compiled document imports back to the same tree.
- MCP `task_tree_create` (and `POST /api/v1/specs/{spec}/tasks/tree`, `sdd.Service.CreateTaskTree`): nested tasks in one transaction, children `part_of` their parent, `depends_on` by a key of the call or an existing `T-<id>` / `S-<id>`, all or nothing (at most 200 tasks).
- Tasks carry `part_of`, `depends_on` and `blocked_by` refs on every read; MCP `task_list` takes `brief` to omit bodies.
- MCP `doc_get` takes `topic` for research. `spec_get` lists the latest research version of each topic, and document metadata carries `topic`.
- Server instructions gain a "Bringing in existing work" section.

### Changed

- rag push: research with a topic is pushed as `research-<topic>.md` (one file per topic) instead of `research.md`; an earlier pushed `research.md` of such a spec is left in any-rag.

### Fixed

- Postgres: a re-run `task_tree_create` import holding an existing `depends_on` or `part_of` edge rolled back with "current transaction is aborted"; a duplicate edge insert now leaves the transaction usable.
- MCP `graph` and `history` failed output validation on every spec with data: the output schema declared task and spec references as objects (they encode as `S-<id>` / `T-<id>` strings) and event `detail` as a non-null object (it is null when an event has none). The schemas now match the encoded JSON.

### Changed

- MCP errors: `not found` and `already exists` name the entity (`not found: spec foo`, `not found: card 12 in spec foo`); an illegal status move lists the allowed next statuses.
- MCP tool schemas declare the allowed values of `status`, `kind`, `relation` and `verdict`, so clients validate them before calling. `task_update` and `spec_update` describe their transitions; card tools accept and document `retro`.

## v0.4.0 - 2026-12-13

Web UI redesign: compact sidebar layout and a card tree editor.

### Changed

- Web UI redesign: a compact layout with a sidebar (app, nav, tenant, user), self-hosted Inter and JetBrains Mono (Latin subsets, SIL OFL), status badges, light and dark themes. The CSP adds `font-src 'self'`.
- The card outline is now one tree laid out right and down: a card shares the row of its first child, later children stack below, and right-angle connector lines join parents and children. The path to the active card and the active card's children are highlighted, other first-level branches are dimmed, and cards widen to fill the window.
- Actions sit on the active card as icons: add child (right edge), add card below (bottom edge), split, join into the card above, focus the branch and delete. The add icons create a "New card" and open its editor. The full button forms stay under "More actions".
- The spec page shows a lifecycle stepper, progress, blockers and approval panels, and a documents table with links into the editor.

### Fixed

- The task page's inline forms no longer carry a `style` attribute, which the CSP blocked.

## v0.3.0 - 2026-12-13

### Fixed

- Protected resource metadata advertises `scopes_supported` (`openid profile offline_access`), `/mcp` has its own path-suffixed metadata document (`/.well-known/oauth-protected-resource/mcp`, resource `<public_url>/mcp`) named by its 401, and every 401 challenge carries the scope, so MCP connectors such as Claude's can log in.

### Added

- `rag.token_url`, `rag.client_id` and `rag.client_secret` (`ANY_SDD_RAG__CLIENT_SECRET`): the rag push fetches and refreshes an OAuth client credentials token for an OIDC any-rag; exclusive with `rag.token`.
- Chart `secretEnv.ragClientSecret` renders `ANY_SDD_RAG__CLIENT_SECRET` from a secret.

## v0.2.1 - 2026-12-12

### Fixed

- Web card editor: a split refused by the engine (offset past the body in characters, or the root card) is now refused before the save, so a refused split no longer leaves the edit committed.
- Web drag and drop: dropping a card as the last child of its current parent clamps the position instead of showing a refused-move error.
- Concurrent card writes on Postgres are serialized per spec (the spec row is locked for the transaction), so two writers can no longer create two roots or colliding sibling positions.
- Card titles refuse line breaks (a title becomes a heading when compiled).
- `card_split` MCP tool and `card split --at` help describe the offset as a rune (character) offset, not a byte offset.

## v0.2.0 - 2026-12-12

Card trees: plans, requirements, designs and research are authored as trees of cards and published as document versions.

### Added

- Card trees for every kind (one tree per spec and kind, per topic for research): migration 00002 adds the `cards` table; the engine adds, updates, moves (whole branch, same tree, no cycles), deletes (whole branch), splits at a character offset, joins into the previous sibling, adds a nested subtree in one call (all or nothing, at most 500 nodes) and reads the outline, each write recording a `card_changed` event.
- Publish: a tree compiles to markdown and is published explicitly as the next version of its document (an impl_plan reuses the latest header when none is given), and automatically when a spec moves to review (every tree whose compiled body changed; refused when an impl_plan tree has no header).
- Card API, remote client, CLI (`card add|update|move|delete|split|join|tree`, `outline get|publish`) and MCP tools (`card_add`, `card_update`, `card_move`, `card_delete`, `card_split`, `card_join`, `card_tree_add`, `outline_get`, `outline_publish`; the server serves 24 tools); HTTP routes `/specs/{spec}/cards`, `/cards/tree`, `/outline/{kind}`, `/outline/{kind}/publish`.
- Web outline page per card tree (`/specs/{spec}/outline/{kind}`): cards in columns by depth with the active card, its trail and children highlighted, zoom on one branch, and a button per operation (add child or sibling, edit, move up or down, indent, outdent, split, join, delete branch); the spec page links to each kind's outline.
- Web keyboard shortcuts on the outline page: arrows navigate, Enter edits, Ctrl+arrows move among siblings or indent and outdent, Tab and Shift+Tab indent and outdent.
- Web drag and drop: drag a card with its branch onto the upper or lower half of another card to place it before or after, or onto its right third to make it the last child; a refused move shows the service message.
- Web full-screen card editor (`/specs/{spec}/outline/{kind}/cards/{id}/edit`): title, large body textarea, save, and split at the cursor.
- Web documents render with goldmark (raw HTML dropped); a per-tree document view links each card heading to its card and publishes the tree.

### Changed

- Breaking: `doc_put` (API, CLI, MCP, web) refuses kind `plan` with an invalid-input error; write the plan as cards and publish it with `outline_publish`. Existing hand-written plans are not imported and there is no backward compatibility. The bundled skill, quickstart and concepts page teach the card method, and the web plan page no longer offers a manual new version.
- Research, impl_plan and retro keep `doc_put`, independent of their card trees (the last version written, by `doc_put` or publish, wins).

### Fixed

- Chart: pods set `enableServiceLinks: false`, so Kubernetes no longer injects `ANY_SDD_*` service-link variables that the config loader warned about on every start.

## v0.1.2 - 2026-12-12

Chart: pull secrets for private registries.

### Added

- Chart value `imagePullSecrets` (default `[]`) rendered into the Deployment pod spec; `values.schema.json` accepts `imagePullSecrets` and `global`, so a helmfile that sets `global.imagePullSecrets` on every release installs the chart.

## v0.1.1 - 2026-12-09

Final review fixes: correctness, Windows paths, scale.

### Fixed

- RAG push no longer skips an event forever: pending events are paged by seq and stop at the first event inside the settle window, instead of filtering by time (a higher seq with an older Postgres transaction time passed a held lower seq).
- Concurrent edge inserts on Postgres can no longer create a cycle: inserts of one tenant and relation serialise on a transaction advisory lock.
- History applies its documented limit: 0 means 100 and at most 1000 events are returned (API, MCP and CLI).
- Task updates and edge add or remove under an archived spec are refused with a conflict, like task creation and document puts.
- A local tenant from `ANY_SDD_TENANT` or `--tenant` outside the tenant pattern is a usage error (exit 2) instead of becoming a database file path or tenant id.
- `rag.token` with an `http` `rag.url` other than loopback is a config error (exit 78), the rule `remote.token` already follows, and the rag push escapes `rag.collection` in the upload path. The `with-any-rag` example sends no token to its plain-http any-rag.
- Rendered `tasks.md` lists every dependency under "Depends on" and only unsatisfied ones under "Blocked by"; a done dependency no longer reads as blocking.
- A sqlite `database.url` keeps its query parameters (merged with the store's pragmas) and its path is percent-decoded once instead of twice escaped; URLs derived from `data_dir` are escaped, so a directory holding `%`, `?` or `#` opens.
- Large tenants: edge and status lookups bind refs in chunks of 1000, so listing tasks or a graph past about 16k tasks (SQLite) or 32k (Postgres) no longer exceeds the bound-parameter limit.

### Changed

- `ListSpecs` (API, MCP, CLI `-o json`) returns each spec with its leaf `progress` (new `Spec.Progress` list field), computed in the same read from the tenant's tasks and edges loaded once, so the web spec list no longer reads every spec on its own.

## v0.1.0 - 2026-12-09

First release: spec-driven development MCP server, CLI, HTTP API, web UI, any-rag push

### Added

- Guides and examples (S-296): agents, OIDC and tenants, web UI, any-rag push and operations guides; `examples/` configs checked by `mise run check:examples` in CI.
- Documentation (S-296): README, concepts, quickstarts (local CLI, MCP stdio, service, remote client), per-mode run pages, API reference, `scripts/docs-quickstart.sh` and `check-links.sh`; CI job `quickstarts` runs every `sh ci` block verbatim and checks links (`mise run docs:quickstart`).
- CLI login (S-296): `any-sdd login` (browser, loopback redirect with PKCE; `--device` for the device grant) and `logout`; the token is cached per remote.url in the user config dir (0600) and refreshed when expired, and `remote.token` still wins over it. Authtest issuer gains authorize, device and token endpoints.
- Task and edge pages (`internal/web`, S-296): task list with spec, status, assignee and blocked filters, create (with optional part_of), edit, status buttons limited to allowed transitions, and edge add and remove; every POST passes the CSRF check.
- Repository bootstrap (S-296): Go module, `any-sdd version`, exit codes (78 config, 1 runtime, 2 usage), mise tasks and CI (lint, test, build, licenses, gitleaks).
- Domain types and service seam (`internal/sdd`, S-296): types, references, Service interface and access roles.
- Typed configuration loading (S-296): `internal/config` types and defaults, layered discovery (user file, `.any-sdd/` directories from `$HOME` down, `ANY_SDD_DIR`, `--config`), `ANY_SDD_A__B` env overrides, `${VAR:-default}` expansion and strict decode.
- Configuration validation (S-296): `Validate` (run by `Load`), `ValidateServe`, structurally redacted `Redacted` and `DatabaseFor`.
- Domain rules and graph (`internal/sdd`, S-296): transition tables, input validation and pure graph functions (blocked-by, rollup, cycle check, Mermaid).
- Forward-only goose migrations for SQLite and Postgres (`internal/migrations`): specs, versioned documents, approvals, tasks, edges, events and the RAG cursor; Postgres CI job.
- Config commands (S-296): `any-sdd config validate|show|schema`, root flags `--config`, `--tenant`, `-o/--output` and `--log-level`, and generated references (`docs/reference/config.schema.json`, `config.md`, `cli/`) gated in CI by `mise run docs:gen`.
- HTTP API library (`internal/api`, S-296): `/api/v1` routes over `sdd.Service`, auth wrapper, health, readiness, RFC 9728 metadata, MCP and UI mounts, bind check. Copied and trimmed from any-rag.
- MCP server library (`internal/mcpserver`, S-296): 15 tools over `sdd.Service` on the official go-sdk, stdio (drained on EOF) and stateless streamable HTTP, public error messages; embedded `any-sdd` skill (`internal/skills`) used as server instructions and installable as SKILL.md.
- OIDC bearer authentication and tenancy (`internal/auth`, S-296): go-oidc verifier with an asymmetric algorithm allowlist, symmetric clock skew and a JWKS refetch floor, groups claim path, prefix and map, tenants granted by groups and selected with `X-Any-Sdd-Tenant`; in-process test issuer (`internal/auth/authtest`). Copied and trimmed from any-rag.
- Store and `any-sdd migrate` (S-296): `internal/store` for SQLite and Postgres (one SQL text per statement, tenant-scoped, status-guarded updates) with specs, versioned documents, approvals and event append; `any-sdd migrate` applies migrations to the local database and exits (`-o json` prints driver and version).
- Store tasks, edges and history (S-296): tasks with guarded status updates and filters, edges (duplicate is ErrExists, a cycle within the relation is ErrConflict), tenant-scoped statuses and titles of graph endpoints, event reads (after seq, spec, task, time bound, limit) and the per-tenant RAG cursor.
- Local engine (`internal/engine`, S-296): `sdd.Service` over the store with per-tenant role checks (read, write, approve), spec, document and approval methods, guarded status transitions and an event per write.
- Engine tasks, edges, graph and history (S-296): task create/get/update/list with guarded transitions, derived `blocked` and the automatic approved to in_progress spec move on the first task start; edges with endpoint, tenancy and part_of checks; the spec graph with external dependencies, leaf progress and Mermaid; `GetSpec` progress and blocked-by; history filters; the RAG event feed (`RAGCursor`, `SetRAGCursor`, `PendingEvents` behind a 10s settle window).
- Spec commands (S-296): `any-sdd whoami`, `spec create|list|get|update`, `doc put|get|versions` (`--file -` for stdin, `--header` for an impl_plan) and `approve`/`approvals`, running the local engine or, via `cli.WithRemote`, the remote client when `remote.url` is set; `-o json` prints the sdd value.
- Task commands (S-296): `task create|get|list|update` (`--body-file -` for stdin, `--blocked` filter), `edge add|rm`, `graph <spec> [--mermaid]` and `history` (`--spec`, `--task`, `--after`, `--limit`); refs are `S-n` or `T-n`, a malformed or wrong-type ref is a usage error and a cycle is a runtime error.
- Remote client (`internal/client`, S-296): `sdd.Service` over the `/api/v1` API, so every CLI command proxies to the remote when `remote.url` is set; HTTP statuses map back to the sdd sentinels, tenant selection via `X-Any-Sdd-Tenant`, https required for tokens off loopback, redirects refused.
- RAG push (`internal/ragpush`, S-296): `any-sdd rag push` (one pass for the local tenant; refused with `remote.url`) and the serve worker role render each touched spec to `specs/<name>/{index,plan,research,impl-plan,retro,tasks}.md` and upload them to any-rag (`POST /api/v1/collections/{collection}/documents`, bearer token, `X-Any-Rag-Tenant`, meta `sdd_spec`, `sdd_kind`, `sdd_status`); the cursor moves only after a successful upload. `serve` now accepts the worker role (set `server.roles` and `rag.url`).
- Serve and MCP commands (S-296): `any-sdd serve` (roles api, mcp, ui and worker; refuses a non-loopback bind without an issuer unless `--insecure`), `any-sdd mcp` over stdio (stdout carries only JSON-RPC; proxies to `remote.url` when set) and `any-sdd skills show|install`.
- Web UI skeleton (`internal/web`, S-296): htmx pages `GET /specs` (status and label filters) and `GET /specs/{spec}` (documents, progress, blockers, approval, task counts), CSP and security headers, CSRF and error mapping, served by the `ui` role; `server.roles` now defaults to api, mcp and ui.
- Web UI OIDC login (`internal/web/oidc.go`, S-296): `/auth/login`, `/auth/callback` (authorization code with PKCE, public client), `/auth/logout` and `/auth/tenant`; AES-GCM sealed `anysdd_session` cookie (HttpOnly, SameSite Lax, Secure on an https public URL, key from `ui.session_key` via HKDF) holding the mapped principal until the ID token expires; tenant re-selected on every request, with a picker when groups grant several; bearer headers still authenticate UI routes; wired by `serve` with `auth.oidc.issuer` and role ui. The test issuer gains authorization and token endpoints. Copied and trimmed from any-rag.
- Web document pages (S-296): view the latest or a chosen version of a spec document as escaped text, list versions, and write a new version through per-kind forms (impl_plan fields one per line, research topic), with CSRF on the POST.
- Release packaging (S-296): goreleaser zips, checksums and SBOMs, a multi-arch distroless image `ghcr.io/szymonrychu/any-sdd`, the `charts/any-sdd` Helm chart (secrets by reference, fails closed, `migrate` initContainer on Postgres), `tag.yml` and `release.yml` workflows, and CI jobs `release-dry-run`, `chart` and `hygiene`; `mise run licenses` ignores the MIT-0 segmentio/asm.
- Web spec editing (S-296): create and edit a spec, status buttons for the allowed manual targets, and approvals (verdict and note while in review), every POST behind the CSRF check, service errors re-rendered on the form with their status code.
- Web graph and history pages (S-296): `GET /specs/{spec}/graph` (cytoscape canvas, node table, Mermaid text), its JSON data and `GET /history` with spec, task and after filters; cytoscape 3.35.0 vendored with licence and version.

### Fixed

- CI: serialise the Postgres test packages (`go test -p 1`) so one package no longer drops the shared schema while the other migrates.
