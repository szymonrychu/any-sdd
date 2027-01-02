# Web UI

The `ui` role (on by default: `server.roles` is `api,mcp,ui`) serves a server-rendered browser UI for the same data as the CLI, on the same listener as the API, at `/`. It needs no JavaScript build; the graph page draws with a vendored cytoscape and cytoscape-dagre.

[`docs/demo`](../demo/index.html) is a clickable, read-only copy of the review page with invented data: open `index.html` from disk, no server needed. `mise run docs:demo` writes it again, and a test fails when it is out of date.

## Sign-in

- Without `auth.oidc.issuer` the UI runs as the local principal and `serve` binds loopback only.
- With an issuer the UI signs users in with the OIDC code flow. `serve` then requires `auth.oidc.client_id` (a public client whose redirect URI is `<server.public_url>/auth/callback`), `server.public_url` and `ui.session_key` (at least 32 characters, from `ANY_SDD_UI_SESSION_KEY`).
- How long a login lasts is decided by the identity provider (Keycloak), never by any-sdd: there is no session lifetime setting. The cookie is only a random handle (HttpOnly, Secure on https, SameSite=Lax; its 400 day age is the browser maximum and means nothing). The session itself lives in the database (table `ui_sessions`, outside backups), sealed under `ui.session_key`: the refresh token, the ID token and the identity. So a restart loses nothing, every replica sees one session, and changing the key signs everybody out.
- A request that finds less than 30 seconds (or a quarter of the token lifetime, if less) left refreshes the tokens, one replica at a time; nothing refreshes in the background, so an unused session ends by the identity provider's own idle time. Every refresh reads the ID token again, so a group removed at the identity provider stops working within one token lifetime. A refresh answer without an ID token, for another `sub`, or that cannot be mapped ends the session. Scopes are `openid` and `profile`; groups come from `auth.claims.groups` and no longer sit in a cookie, so any number fits.
- When the identity provider ends the session (`invalid_grant`), a GET goes to sign in with `next` set to the page the person was on (for an htmx request, the page named by `HX-Current-URL` on this site); with the identity provider's session still alive that is invisible. When the identity provider cannot be reached, the session is kept and the current identity is used until its expiry plus 30 seconds; after that the answer is 503 with `Retry-After: 5` and a page saying the sign-in is kept. Several tabs may sign in at once.
- Logout (a POST with the CSRF token) revokes the refresh token, deletes the session and sends the browser to the identity provider's end session endpoint with `id_token_hint`, through a small page of this site that navigates there (a form POST redirected to another origin is blocked by `form-action 'self'`).
- A user in several tenants who has not chosen one gets a page with one button per tenant on GET instead of a 403 (POST, API and MCP requests stay 403 until one is chosen); afterwards a picker at the top of the sidebar switches tenants, and the choice is kept in a cookie bound to the login: it survives a new sign-in of the same person, and another person signing in starts without one. For such a user every link, form and redirect names its tenant (`?tenant=`), and a page opens in the tenant of its link: `?tenant=` wins over the cookie, which only decides links without one (the `X-Any-Sdd-Tenant` header wins over both). A tenant that is not granted is 403. A form saves in the tenant of the page it was opened in, whatever was picked meanwhile; a POST without a tenant, from a page opened before an upgrade, saves nothing and shows the text to copy. Roles per tenant decide which buttons work, see [OIDC and tenants](../guides/oidc-and-tenants.md). Every POST carries a CSRF token and the UI sends `Referrer-Policy: no-referrer`.
- A POST whose session has ended, or whose renewal is failing (503), (a form left open) is not lost: the answer is a 401 (or 503) page (`Cache-Control: private, no-store`) that says the sign-in ended (or is kept) and nothing was saved, names the login and tenant the text was typed in, and has a "Send again" button that posts the same fields to the same path; after a 401 it also has a link that signs in in a new tab, after a 503 you only wait a few seconds. The fields are shown only when the request passed the CSRF check. The database keeps an ended session for 24 hours only so the page can name the login and tenant; an ended session never authenticates anything. A hidden sealed field ties the resend to that login, tenant and path, and keeps the login and tenant it was first typed as even when the resend meets a second ended session or a 503: sent as another login, in another tenant, with no tenant chosen, or with a broken or old field, nothing is saved and the page comes back with the text kept and what to do. If the old session cannot be read, or the login is in several tenants and none was chosen, there is no Send again button and the text is shown read-only to copy. A kept form can be sent again for 24 hours, and sending it twice saves it twice: the sealed field is not single-use, so a second "Send again", Back and send again, or a saved copy of the page sends the same POST again and can create the same comment, decision or card twice. Check the page after a resend before sending again.

## Pages

| Path | Shows |
|---|---|
| `/` | the board: a column per status from draft to done, archived as a collapsed column at the end; each card shows ID, title, status, its mark, task progress and, unless done or archived, one line saying the first thing it waits for ("Question: ...", "To do: ...", "After S-9"), a link to it (the spec page lists all under "Waits for"), and, unless done or archived, its grey [waiting note](../reference/api.md#waiting-note) "Waiting: <text> (date)", which the spec page shows too. The mark is a red "!" when it waits for a person (open question or open to-do) and a grey chain when it only depends on something unfinished; a task held only by task order says "after T-12" instead of "blocked"; reloaded when the browser tab becomes visible again, moved only by drag and drop onto a column it may move to (a spec in review shows Review, and dropping it on approved opens its approvals page); a refused move shows its message above the columns; while a card is dragged, the unfinished specs it needs (solid outline, "needs") and the specs that need it (dashed, "needed by") are marked, and a drop that breaks a dependency leaves the card in place, flashes the spec in the way and says why |
| `/specs` | spec list with the spec ID first, status and progress, sorted by `sort` (id, name, title, status, created, updated, progress) and `dir` (asc, desc), default ID descending; the last sort is remembered in a cookie and applied when `/specs` is opened with no `sort`; `/specs/new` creates one |
| `/specs/{name}` | one spec: documents and versions, tasks, status, and a next-step bar under the lifecycle stepper with a button per allowed move (plus Approve and Reject while in review; a refused move shows its message on the spec page), "Depends on" with a form to add and buttons to remove a dependency, and a read-only "Needed by"; `/edit` edits it and has the status buttons |
| `/specs/{name}`, `/tasks/{id}` | "Links": pull request, commit, CI run, release and issue URLs as their writers claim them, with a form to add one and a button to remove one; a spec lists its own and all its tasks' links |
| `/specs/{name}/docs/{kind}` | old links: `?version=N` and `/versions` answer 303 to the document view of `/specs/{name}/outline/{kind}/doc` (at that version when given); `/edit` saves a new version, except for `plan`: its `/edit` and save redirect (303) to `/specs/{name}/outline/plan`, since a plan is authored as cards; bodies render as Markdown (GitHub flavour: tables, strikethrough, autolinks, task lists; raw HTML is dropped) |
| `/specs/{name}/outline/{kind}` | the card editor: the tree laid out right and down with connector lines, the path to the active card highlighted; icons on the active card add a child or a card below, split, join, focus the branch and delete; `/doc` is the document view with the publish form; `?version=N` on the cards page and on `/doc` shows that published version read-only (cards parsed from its body, or its rendered body), picked with the version picker (working copy by default) |
| `/specs/{name}/approvals` | the review page of a spec, also reachable as `/specs/S-<n>/approvals`: what changed since the last approval, links to its documents, its decisions as a tree, then the approve or reject form (approvers). Approving is refused while a decision is open (locked, replaced and withdrawn ones do not count): the page shows the open decisions with links. The spec page button shows how many are open |
| `/specs/{name}/decisions/{id}` | POST only: answers a decision (`chosen`, `note`, CSRF token) and returns to the page the form was on; needs the write role |
| `/specs/{name}/decisions/step` | the step-through page for phones: one open decision at a time in tree order (`?d=<id>` shows one, `?after=<id>` the next open one after it, so an answer leads to the follow-up it unlocked), with the answers above it as a breadcrumb, its answer form, Back, Next and Skip, a count of locked questions and a Whole tree link. It works at every width; the review page shows its entry as a large button on narrow screens |
| `/`, `/specs`, `/specs/{name}` | a red "!" marks a spec in draft, review, approved or in progress with an open question (its own or of a task) or an open to-do (a spec that only depends on such a spec is not marked); the tooltip counts them, and it leads to the oldest open question on the approvals page, else to the oldest open to-do |
| `/specs/{name}/graph` | deliverable graph, blocked nodes marked, with the Mermaid text |
| `/tasks`, `/tasks/{id}` | tasks filtered by spec, status, assignee, blocked; create, edit, status, edges; once work on a task has started the edit form shows title and body read-only; the task page shows the evidence, which the page does not ask for |
| `/history` | the event log, filtered by spec or task |
| `/todo` | "User ToDo": the open to-dos of the selected tenant, specs in board order and oldest first within one, each with its instructions as Markdown (a Copy button under every code block, on https and localhost), its spec and the tasks that wait for it. "Done" (note optional) takes it off the list; "I have a problem" (note required) keeps it open and shows the note. Only a person may do either. The menu entry on every page shows how many are open |
| `/todo/T-<n>` | that one to-do in any state, also ticked or withdrawn, with the same buttons while it is open; titles on `/todo` and every to-do mark lead here |

The pictures on this page come from a demo of a small web shop with invented data.

![Board page: one column per status, with the five specs of the demo as cards and their progress](../images/web-board.png)

![Spec list: the five demo specs with their IDs, statuses and progress](../images/web-spec-list.png)

![Edit card page: the title and body of the Payment card of the checkout flow plan](../images/web-card-editor.png)

![Deliverable graph of the checkout flow: tasks joined by part-of and dependency lines](../images/web-graph.png)

![Spec graph of a larger invented spec: 19 tasks in four groups, done, in progress, in review and waiting for others, joined by part-of and dependency lines](../images/web-task-graph.png)

![Task page of the task that connects the payment provider, with its status and what blocks it](../images/web-task.png)

![History page: the event log of the demo, one row per change](../images/web-history.png)

A line `[[decision:<id>]]` in a published document or in the document view of a card tree shows as the decision block: the question, its options with the recommended one marked, and the current answer with who gave it and when (a form to answer while open, "Change answer" once answered). The stored text keeps the line. With `server.public_url` set and the `ui` role on, the MCP instructions name the review address, so agents can hand the owner the link.

Decisions form a tree (S-88): a follow-up hangs under one option of its parent and shows "Follow-up of decision <id> (<option>)". The review page lists roots in id order, each followed by its follow-ups grouped by option, as an ARIA tree (`role=tree`, `treeitem`, `group`, `aria-expanded`, `aria-level`); `tree.js` adds roving focus, the arrow keys (Up and Down move, Right expands or enters the first child, Left collapses or goes to the parent, Home and End, Enter and Space toggle) and a Collapse button, and without it the tree is a plain expanded list whose forms all work. A locked follow-up stays visible, dashed and labelled "Locked. Unlocks when decision <id> is answered: <option>", shows the answer it keeps, and has no form. "Change answer" shows on every answered decision until the spec is archived; changing an answer after approval sends the spec [back to review](../learn/way-of-working.md). An open decision keeps its form in every status.

![Review page of the order emails spec: a decision tree with an answered question, an open follow-up under the chosen answer and a locked question below it](../images/web-review.png)

A marker `[[rag:<collection>/<path>]]` in such a body shows as a link to that document on `rag.url` (as text when it is empty).

Status buttons (spec page and `/edit`) offer only the allowed transitions, and review to approved only happens through approvals, which the spec page also offers as Approve and Reject buttons. Approval needs the approvers group; agents need the [agent approval group](../guides/agents.md#which-agents-may-approve) too and approve over MCP only on the user's go-ahead for that spec (in the conversation or a standing instruction). For a tenant in [`auth.web_only_approval`](../guides/agents.md#approving-only-in-the-web-page) a spec is approved or rejected only in the web page.

![Spec page of the checkout flow: its status, the lifecycle stepper, the next-step buttons and task progress](../images/web-spec.png)

```sh ci
export ANY_SDD_DATABASE__URL="file:$PWD/web-ui.db"
(exec any-sdd serve --listen 127.0.0.1:7881) &
server=$!
curl -sf --retry 30 --retry-delay 1 --retry-connrefused http://127.0.0.1:7881/readyz
curl -sf http://127.0.0.1:7881/ | grep -q 'Board'
curl -sf http://127.0.0.1:7881/specs | grep -q 'Specs'
curl -sf http://127.0.0.1:7881/history >/dev/null
kill "$server"
```

For a shared deployment use [`examples/oidc`](../../examples/oidc/config.yaml) and put TLS in front.
