# Step 3: a decision tree

Builds on: [step 2](2-decision.md)

New here: a follow-up question under one option.

A **follow-up** belongs to one option of another decision and stays **locked** until that option is chosen. `parent` is the number of the first decision (the `id` in the answer of step 2, here 1) and `parent_option` is an option id from its `option_ids` (1 is "The changelog file"). Then answer the first question (`chosen` counts options from 0), which unlocks the follow-up:

```sh ci
export ANY_SDD_DATABASE__URL="file:$PWD/path.db"
(exec any-sdd serve --listen 127.0.0.1:7891 2>/dev/null) &
server=$!
curl -sf --retry 30 --retry-delay 1 --retry-connrefused http://127.0.0.1:7891/readyz
api=http://127.0.0.1:7891/api/v1
curl -sf -X POST $api/decisions -H 'Content-Type: application/json' -d '{
  "target": "notes-page", "question": "Which entries are shown?",
  "options": ["All releases", "The last ten"], "recommended": 1, "parent": 1, "parent_option": 1}'
curl -sf "$api/decisions?spec=notes-page" | grep -q '"state":"locked"'
curl -sf -X POST $api/decisions/1/decide -H 'Content-Type: application/json' -d '{"chosen": 0}'
curl -sf -X POST $api/decisions/2/decide -H 'Content-Type: application/json' -d '{"chosen": 1}'
kill "$server"
```

The tree can go as deep as the work needs. An agent can add these questions while it questions your plan; any-sdd stores the tree and holds back approval while a question is open.

Next: [step 4, approval, tasks and retro](4-approve-and-deliver.md).
