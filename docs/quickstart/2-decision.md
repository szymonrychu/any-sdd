# Step 2: one decision with options

Builds on: [step 1](1-first-spec.md)

New here: a decision, and the page where you answer it.

A **decision** is a question with 2 to 10 options, one of them recommended. It stays open until someone answers. The CLI has no decision command, so this step starts the server (`any-sdd serve`, with the web UI and the HTTP API, on your machine only) and adds the question with `curl`:

```sh ci
export ANY_SDD_DATABASE__URL="file:$PWD/path.db"
(exec any-sdd serve --listen 127.0.0.1:7890 2>/dev/null) &
server=$!
curl -sf --retry 30 --retry-delay 1 --retry-connrefused http://127.0.0.1:7890/readyz
curl -sf -X POST http://127.0.0.1:7890/api/v1/decisions -H 'Content-Type: application/json' -d '{
  "target": "notes-page", "question": "Where do the notes come from?",
  "options": ["The changelog file", "Written by hand"], "recommended": 0}'
curl -sf http://127.0.0.1:7890/specs/notes-page/approvals | grep -q 'Where do the notes come from?'
kill "$server"
```

To see and answer it yourself, run `any-sdd serve` with the same database and open <http://127.0.0.1:8080/specs/notes-page/approvals>. Leave it unanswered for now.

Next: [step 3, a decision tree](3-decision-tree.md).
