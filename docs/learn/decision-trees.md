# Decision trees

Before work starts, a plan is questioned until its choices are explicit. Each question is a **decision** with options and, usually, a recommendation. Each option can hold its own follow-up questions, which stay locked until that option is chosen. A spec cannot be approved while a decision is open.

any-sdd stores the tree and enforces the lock and the approval gate. It does not ask the questions: a person or an agent does, and no skill for that questioning ships with any-sdd.

## A worked example

The plan is a release notes page. The first question is where the notes come from, and each answer raises a different follow-up:

```mermaid
flowchart TD
  Q1{"1: Where do the notes come from?"}
  Q1 -->|The changelog file, recommended| Q2{"2: Which entries are shown?"}
  Q1 -.->|Written by hand| Q3{"3: Who writes them?"}
  Q2 -->|All releases| E2[answer]
  Q2 -->|The last ten, recommended| E3[answer]
  Q3 -.-> E4[locked]
```

| Moment | Decision 1 | Decision 2 | Decision 3 | Approval |
|---|---|---|---|---|
| all three added | open | locked | locked | refused |
| "The changelog file" chosen | decided | open | locked | refused |
| decision 2 answered | decided | decided | locked | allowed |

Steps [2](../quickstart/2-decision.md) and [3](../quickstart/3-decision-tree.md) of the path run decisions 1 and 2; decision 3 is added here to show a branch that stays locked.

## Questioning a plan with the tools

An agent does this over [MCP](../quickstart/mcp-stdio.md); the [HTTP API](../reference/api.md) takes the same fields.

1. Ask the first question with `decision_add`: `target` (the spec), `question`, `options` (2 to 10) and `recommended` (an option index, from 0).
2. For each option that raises a further question, `decision_add` again with `parent` (the id of the first decision) and `parent_option` (an id from its `option_ids`, not an index).
3. Let the owner answer, on `/specs/<name>/approvals` or one question at a time on `/specs/<name>/decisions/step` in the [web UI](../running/web-ui.md). Record an answer given in conversation with `decision_decide`.
4. Look for what is still open with `decision_list` and `open` true. Ask the next round about the branches now unlocked, and repeat until nothing is open.

## The rules

A decision is a question with 2 to 10 options, one of them recommended or none. It belongs to a spec or a task (`decision_add`) and stays open until `decision_decide` chooses one. A card shows a decision where its body holds a line with only `[[decision:<id>]]` (outside fenced code): `decision_add` with `card` appends that line to the card. Pages and the any-rag files replace the line with the question, options and current answer when they are produced, so the answer is always current; the stored text keeps the line, and `doc_get` and `outline_get` return it unchanged. A marker of a decision of another spec, or of none, stays plain text. A question is retired without an answer by `decision_decide` with `replaced_by` (a newer decision of the same spec, never one that is itself retired) or `withdraw`, or by `decision_add` with `replaces`; a retired decision is no longer open, takes no answer, and its marker shows the newest decision of the chain ("replaces decision 11") or, for a withdrawn one, a note that it was withdrawn.

A decision can be a follow-up of one option of another decision of the same spec (`decision_add` with `parent` and `parent_option`, an option id from the parent's `option_ids`; the tree has no depth limit). A follow-up is locked, state `locked`, and not open, while its parent is retired, is itself locked, or has not chosen that option (an own answer or nothing chosen locks every follow-up). A locked decision takes no answer, but its earlier answers are kept and show again when the parent switches back. Options carry stable ids, and `decision_decide` with `options` rewrites the list. An answer can be changed only while the spec is draft or review; after approval a first answer is still allowed.

An [agent with an identity](../guides/agents.md#agents-with-an-identity) answers a decision only on a spec it started a task of, and cannot change an answer already given. A decision on a task blocks that task while it is open, see [tasks](way-of-working.md#tasks-and-the-graph).
