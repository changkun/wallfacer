---
title: Report of the week
status: complete
depends_on:
  - specs/core/entries-file.md
affects:
  - internal/report/week.go
effort: small
created: {{day 22}}
updated: {{day 2}}
author: ada
dispatched_task_id: null
---

# Report of the week

`agentlog week` adds up how long agents have worked since Monday, by project, the largest first.

## Acceptance

- An entry that is running counts up to now.
- Hours are rounded to a quarter.
