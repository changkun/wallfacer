---
title: Copies of the file
status: complete
depends_on:
  - specs/core/entries-file.md
affects:
  - internal/entries/backup.go
  - docs/backup.md
effort: small
created: {{day 10}}
updated: {{day 6}}
author: ada
dispatched_task_id: null
---

# Copies of the file

agentlog copies the file before each change, so that a mistake can be taken back.

## Acceptance

- The last ten copies are kept beside the file.
- The docs say how to go back to one.
