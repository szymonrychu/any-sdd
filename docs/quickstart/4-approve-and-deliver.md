# Step 4: approval, tasks, retro

Builds on: [step 3](3-decision-tree.md)

New here: the approval gate, tasks and the retro.

Moving a spec to `review` publishes its cards as the plan document. **Approval** is refused while a decision is open; after step 3 none is. Then cut the work into **tasks**, and end with a **retro**, a document about what was learned. Locally you hold every role, so you may approve:

```sh ci
export ANY_SDD_DATABASE__URL="file:$PWD/path.db"
any-sdd spec update notes-page --status review
any-sdd approve notes-page --verdict approve --note "scope is clear"
any-sdd task create notes-page --title "Build the page"
any-sdd task create notes-page --title "Write the template" --part-of T-1
any-sdd task create notes-page --title "Legal sign-off" --kind blocker
any-sdd edge add T-1 depends_on T-3
any-sdd task update T-2 --status in_progress
any-sdd graph notes-page
any-sdd task update T-2 --status review
any-sdd task update T-2 --status done
any-sdd task update T-3 --status in_progress
any-sdd task update T-3 --status review
any-sdd task update T-3 --status done
any-sdd task update T-1 --status in_progress
any-sdd task update T-1 --status review
any-sdd task update T-1 --status done
echo "The changelog was enough." | any-sdd doc put notes-page retro --file -
any-sdd spec update notes-page --status done
any-sdd history --spec notes-page --limit 5
```

The first task to start moves the spec to `in_progress`. `graph` marks `T-1` as `(blocked)` while `T-3` is open. Statuses move one step at a time; the allowed moves are in [concepts](../concepts.md). Add `-o json` for machine-readable output.

Next: [step 5, an agent does it over MCP](mcp-stdio.md).
