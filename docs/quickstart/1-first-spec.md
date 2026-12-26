# Step 1: one spec with one card

Builds on: nothing

New here: a spec and its plan card.

You need the `any-sdd` binary ([install](../running/install.md), or `go install github.com/szymonrychu/any-sdd/cmd/any-sdd@latest`) and an empty folder. No server, no login: everything goes into one SQLite file.

A **spec** is one piece of work. Its plan is written as **cards**, one thought each.

```sh ci
export ANY_SDD_DATABASE__URL="file:$PWD/path.db"
any-sdd spec create notes-page --title "Release notes page"
any-sdd card add notes-page plan --title "Release notes page" --body "One page that lists releases."
any-sdd outline get notes-page plan
```

The last command prints your card. The spec is in status `draft`.

Before you share any of this with others, read the [limits](../limits.md).

Next: [step 2, a question with options](2-decision.md).
