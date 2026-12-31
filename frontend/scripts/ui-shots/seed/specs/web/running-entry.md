---
title: What is running
status: validated
depends_on:
  - specs/web/week-page.md
affects:
  - web/
  - internal/api/
effort: small
created: {{day 2}}
updated: {{day 1}}
author: ada
dispatched_task_id: {{task running}}
---

# What is running

The page says which project an agent is working on, and for how long, so that somebody notices when an agent takes too long.

## Acceptance

- The line is brought up to date once a minute.
- Nothing is shown while nothing is running.
