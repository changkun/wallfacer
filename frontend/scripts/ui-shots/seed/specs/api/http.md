---
title: Entries over HTTP
status: complete
depends_on:
  - specs/core/entries-file.md
affects:
  - internal/api/
effort: medium
created: {{day 22}}
updated: {{day 8}}
author: ada
dispatched_task_id: null
---

# Entries over HTTP

`agentlog serve` answers at `localhost:7171`, for the web page and for other programs on the same computer.

| Request | Answer |
| --- | --- |
| `GET /api/week` | The hours of this week by project |
| `POST /api/entries` | Starts an entry |

## Acceptance

- A request has at most 64 kB.
- A request without a project is refused with status 400.
