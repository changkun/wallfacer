---
title: Sign out
status: validated
depends_on:
  - specs/api/device-sign-in.md
affects:
  - internal/cli/auth.go
effort: small
created: {{day 2}}
updated: {{day 0}}
author: ada
dispatched_task_id: {{task signOut}}
---

# Sign out

`agentlog logout` removes the token from this computer.

## Acceptance

- Signing out twice is no error.
- A running entry goes on.
