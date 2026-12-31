---
title: Entries in one file
status: complete
depends_on: []
affects:
  - internal/entries/
effort: small
created: {{day 22}}
updated: {{day 20}}
author: ada
dispatched_task_id: null
---

# Entries in one file

All entries are in `~/.agentlog/entries.json`, oldest first. An entry is one run of an agent on a project. A file is easy to read, to copy and to repair by hand, and it is still fast with ten thousand entries.

## Acceptance

- At most one entry is running on a computer.
- A running entry survives a restart of the computer.
