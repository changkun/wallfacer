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

All entries are in `~/.tally/entries.json`, oldest first. A file is easy to read, to copy and to repair by hand, and a person has a few thousand entries after ten years.

## Acceptance

- At most one entry is running.
- A running entry survives a restart of the computer.
