---
title: Entries in SQLite
status: archived
depends_on:
  - specs/core/entries-file.md
affects:
  - internal/entries/
effort: medium
created: {{day 22}}
updated: {{day 16}}
author: ada
dispatched_task_id: null
---

# Entries in SQLite

A database instead of the file. It was given up: the file is read in two milliseconds with ten thousand entries, and it can be repaired by hand.
