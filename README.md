# any-sdd

The plan, the open questions and the progress of your coding agent's work, written down where you can answer and approve them.

## Why

Agents plan in a chat window, then the reasons are gone. In any-sdd each piece of work is a **spec**: a plan, questions with options, an approval, tasks and a retro, in one database that you and your agents reach over CLI, MCP, HTTP and a web UI. A question can have follow-ups that unlock only when their option is picked:

```mermaid
flowchart TD
  Q1{"Where do the notes come from?"}
  Q1 -->|changelog file| Q2{"Which entries are shown?"}
  Q1 -.->|written by hand, locked| Q3{"Who writes them?"}
  Q2 --> A["Approval: only when no question is open"]
  A --> T["Tasks, then a retro"]
```

## What you get

- [Decision trees](docs/quickstart/3-decision-tree.md): open questions block approval
- [Guarded statuses and recorded approvals](docs/learn/way-of-working.md): who approved which versions
- [Tasks and a dependency graph](docs/quickstart/4-approve-and-deliver.md), with progress and blockers
- [MCP tools for agents](docs/quickstart/mcp-stdio.md), next to the CLI, HTTP API and [web UI](docs/running/web-ui.md)
- [One binary](docs/running/README.md): a SQLite file on a laptop, or Postgres with OIDC logins for a team
- [Push to any-rag](docs/guides/rag.md), so earlier specs can be searched

## Quick start

Install with Go (no cgo), from a [release zip](docs/running/install.md), or use the image `ghcr.io/szymonrychu/any-sdd`:

    go install github.com/szymonrychu/any-sdd/cmd/any-sdd@latest

Then, in an empty folder ([step 1](docs/quickstart/1-first-spec.md)):

```sh
export ANY_SDD_DATABASE__URL="file:$PWD/path.db"
any-sdd spec create notes-page --title "Release notes page"
any-sdd card add notes-page plan --title "Release notes page" --body "One page that lists releases."
any-sdd outline get notes-page plan
```

Next: [step 2, a question with options](docs/quickstart/2-decision.md).

## When not to use it

- You want specs as files in your repository, reviewed with the code.
- You want a tool that comes up with the questions itself: any-sdd stores them, an agent or a person asks.
- You need text search and will not run [any-rag](docs/guides/rag.md) next to it.
- You need access control and have no OIDC provider.

The full list is in [limits](docs/limits.md).

## Documentation

- [The path](docs/README.md): seven steps, from one card to specs searchable in any-rag
- Learn: [the way of working](docs/learn/way-of-working.md), [decision trees](docs/learn/decision-trees.md), and the [limits](docs/limits.md)
- Reference: [configuration](docs/reference/config.md), [CLI](docs/reference/cli/any-sdd.md), [HTTP API](docs/reference/api.md)
- [Examples](examples)

## Other any projects

- [any-rag](https://github.com/szymonrychu/any-rag): shared document search for agents
- [any-secrets](https://github.com/szymonrychu/any-secrets): agents put passwords into encrypted files without seeing them
- [any-agents-session-operator](https://github.com/szymonrychu/any-agents-session-operator): Claude Code sessions as Kubernetes objects
- [any-agents-matrix-connector](https://github.com/szymonrychu/any-agents-matrix-connector): talk to those sessions from a Matrix room
- [any-skills](https://github.com/szymonrychu/any-skills): serves skills to agents over MCP

## Development

    mise install
    mise run lint
    mise run test
    mise run docs:quickstart

## License

Apache-2.0, see [LICENSE](LICENSE).
