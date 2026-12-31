---
title: Sign in with a device code
status: complete
depends_on: []
affects:
  - internal/oauth/
  - internal/cli/auth.go
effort: medium
created: {{day 6}}
updated: {{day 0}}
author: ada
dispatched_task_id: {{task signIn}}
---

# Sign in with a device code

Entries that are shared between computers belong to a person, who signs in with a Latere account. agentlog often runs on a computer that has no browser, such as a server reached over SSH. The sign-in follows RFC 8628: agentlog shows a short code, and the person types it on any other device.

## How it goes

```mermaid
sequenceDiagram
  participant T as agentlog login
  participant S as Identity server
  participant P as Person
  T->>S: ask for a code
  S-->>T: code, address, interval
  T->>P: show the code and the address
  P->>S: type the code and agree
  loop every five seconds
    T->>S: ask for the token
  end
  S-->>T: token
```

## Answers of the server

| Answer | What agentlog does |
| --- | --- |
| `authorization_pending` | Asks again after the interval |
| `slow_down` | Waits five seconds longer each time |
| `expired_token` | Ends and says that the code has expired |
| a token | Saves it to `~/.agentlog/token.json` |

## What is out of scope

- Opening a browser on the same computer.
- Renewing a token. It lasts for 30 days, and signing in again takes a minute.

## Acceptance

- The token file can be read by its owner only.
- Neither the token nor the device code is printed.
- Tests cover the three refusals without waiting for real.
