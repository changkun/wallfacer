---
title: Report of the month
status: drafted
depends_on:
  - specs/reports/week.md
affects:
  - internal/report/
effort: small
created: {{day 2}}
updated: {{day 1}}
author: ada
dispatched_task_id: null
---

# Report of the month

`agentlog month` adds up a month as `agentlog week` does for a week.

## Acceptance

- `agentlog month 2026-02` prints an earlier month.
- The sum equals the sum of its days.
