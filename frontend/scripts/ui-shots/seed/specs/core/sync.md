---
title: Entries on two computers
status: drafted
depends_on:
  - specs/api/device-sign-in.md
  - specs/core/backups.md
affects:
  - internal/entries/
  - internal/api/
effort: large
created: {{day 5}}
updated: {{day 1}}
author: ada
dispatched_task_id: null
---

# Entries on two computers

Somebody whose agents work on a laptop and on a desktop wants one list of entries. Both computers are signed in with the same Latere account. Each computer keeps its own file and sends what is new to a small server, so agentlog still works without a network.

## How it goes

```mermaid
sequenceDiagram
  participant L as Laptop
  participant S as Server
  participant D as Desktop
  L->>S: entries since the last time
  S-->>L: entries of the desktop
  Note over L: puts both together
  D->>S: entries since the last time
  S-->>D: entries of the laptop
```

## When both have changed something

| On the laptop | On the desktop | What happens |
| --- | --- | --- |
| a new entry | a new entry | Both are kept |
| an entry is running | another one is running | Both go on, one on each computer |
| an entry is corrected | the same entry is corrected | The later correction counts |

## Open questions

- Does each entry need an id, or is its start enough?
- How long does the server keep an entry that was deleted?

## Acceptance

- Two computers have the same entries after each has asked once.
- `agentlog start` and `agentlog stop` never wait for the server.
