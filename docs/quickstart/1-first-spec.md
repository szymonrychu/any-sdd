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

## The local CLI

Every command is one process against a SQLite file, with no server and no auth: the local user holds every [role](../guides/oidc-and-tenants.md) of the default [tenant](../guides/oidc-and-tenants.md). The database is `database.url` (env `ANY_SDD_DATABASE__URL`, flag `--database-url`), by default a file under `data_dir`, as in [`examples/local-cli`](../../examples/local-cli).

Config is layered, later wins: defaults, the user file (`any-sdd/any-sdd.yaml` in the user config directory), `.any-sdd/config.yaml` and `.any-sdd/*.config.yaml` from `$HOME` down to the working directory, `$ANY_SDD_DIR`, `--config` or `$ANY_SDD_CONFIG`, then `ANY_SDD_<KEY>` environment variables (`__` between levels) and flags. The keys are in the [configuration reference](../reference/config.md).

```sh ci
export ANY_SDD_DATABASE__URL="file:$PWD/path.db"
any-sdd config validate
any-sdd migrate
any-sdd spec list
any-sdd whoami
```

Migrations also run when the store is opened; `migrate` applies them and exits. `-o json` prints machine-readable output. Every command is in the [CLI reference](../reference/cli/any-sdd.md).
