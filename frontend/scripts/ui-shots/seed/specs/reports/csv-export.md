---
title: Export as CSV
status: validated
depends_on:
  - specs/reports/week.md
affects:
  - internal/report/
  - docs/usage.md
effort: small
created: {{day 2}}
updated: {{day 1}}
author: ada
dispatched_task_id: {{task csv}}
---

# Export as CSV

The hours of a week go into the spreadsheet that the invoices are made from.

## Format

One line for each day and project:

| Column | Example |
| --- | --- |
| `date` | `2026-03-04` |
| `project` | `website` |
| `hours` | `1.50` |

## Acceptance

- The names of projects may have commas and quotes in them.
- The hours are the ones that `tally week` prints.
