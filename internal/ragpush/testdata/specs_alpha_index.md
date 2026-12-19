# Alpha (S-1)

- Spec: alpha (S-1)
- Tenant: t1
- Link: https://sdd.example.com/specs/S-1
- Status: in_progress
- Labels: core, go
- Progress: 1 of 3 tasks done (33%)
- Latest approval: approve by bob on 2026-12-08: good

## Documents

- plan version 2: https://sdd.example.com/specs/S-1/outline/plan/doc?version=2
- research (storage) version 1: https://sdd.example.com/specs/S-1/outline/research/doc?version=1&topic=storage
- impl_plan version 1: https://sdd.example.com/specs/S-1/outline/impl_plan/doc?version=1
- retro version 1: https://sdd.example.com/specs/S-1/outline/retro/doc?version=1
- adr version 3: https://sdd.example.com/specs/S-1/outline/adr/doc?version=3

## Decisions

- Decision 7 (open): Which cache?

## Comments

### Comment 5 by ann on 2026-12-08

Link: https://sdd.example.com/specs/S-1

Spec remark.

## Graph

```mermaid
flowchart TD
  S1["S-1 Alpha [in_progress]"]
  T1["T-1 Build it [in_progress]"]
  T2["T-2 Sub step [todo]"]
  T3["T-3 Need a decision [todo]"]
  T4["T-4 Done before [done]"]
  T2 -->|part_of| T1
  T2 -->|depends_on| T3
  T2 -->|depends_on| T4
  T1 -->|part_of| S1
  S1 --- T3
  S1 --- T4
```

--- meta: sdd_kind=index sdd_ref=S-1 sdd_spec=alpha sdd_status=in_progress sdd_tenant=t1
