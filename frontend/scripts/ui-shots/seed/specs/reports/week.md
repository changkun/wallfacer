---
title: Report of the week
status: complete
depends_on:
  - specs/core/entries-file.md
affects:
  - internal/report/week.go
effort: small
created: {{day 22}}
updated: {{day 3}}
author: ada
dispatched_task_id: null
---

# Report of the week

`tally week` adds up the hours since Monday by project, the largest first.

## Acceptance

- An entry that is running counts up to now.
- Hours are rounded to a quarter.
