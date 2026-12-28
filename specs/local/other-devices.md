---
title: "The Board on a Phone"
status: complete
depends_on: []
affects:
  - internal/device/
  - internal/edge/
  - internal/apicontract/routes.go
  - frontend/src/settings/
  - frontend/src/shell/
  - docs/guide/other-devices.md
effort: medium
created: 2026-12-28
updated: 2026-12-28
author: changkun
dispatched_task_id: null
---

# The Board on a Phone

The console runs on the computer of the person and works at the width of a phone. A phone can
open it today only if somebody finds the address of the computer and the server key, and
writes both into the address line of the phone.

The settings show a code. The camera of the phone opens it, and the phone is connected.

## What it stands on

| Assumption | If it does not hold |
|---|---|
| The phone reaches the computer: the same network, or a private one such as Tailscale | It does not open. Wallfacer passes nothing through a server of others |
| The computer runs | The page does not load |
| One person has the phone and the computer | A device can do all that the console can. For others there is the [board of a team](../../docs/guide/team.md) |

Constraints:

- **Whoever opens the console can run any program on the computer**, because agents do. So a
  phone gets in only by a code that the person shows it, and can be shut out again.
- **The phone must not hold the server key.** One key for all could be changed only for all.
- **A code can be photographed.** So it works once, for ten minutes.
- **Without HTTPS, others in the same network can read along.** The page of the settings says
  which address is encrypted.

## The three ways

| Address | From where | Encrypted |
|---|---|---|
| Of the network, such as `http://192.168.1.20:8080` | The same network | No |
| Of Tailscale, `http://100.…:8080` | Anywhere, with Tailscale on both | Yes, by Tailscale |
| One that the person enters | What they have set up, such as a tunnel | By their HTTPS |

Wallfacer finds the first two by itself. It does not start or set up Tailscale.

A server of ours that passes the pages on would work without any of this. It would see
everything, someone would have to run it, and it would be one more way into the computer. It
is not built.

## The device

1. The computer makes a code of eight signs when the person asks for one. It is good for one device and for ten minutes,
   and ends after ten wrong tries.
2. The phone opens `<address>/connect#<code>`. What follows `#` is in no log.
3. The page sends the code. The answer sets a cookie that no script can read and that is sent
   from the pages of this server only.
4. The cookie stands for the server key from then on.

`devices.json` in the folder of Wallfacer has each device with its name, when it came and when
it was seen last, and the hash of its key. The file is not in a backup, since a restore would
let a removed device in again.

**Remove** shuts a device out at once: its open streams end too.

A device that opens the console without a key gets the page where a code can be entered, in
place of a refusal.

## Who is this computer

The page of the console holds the server key for a caller from the same computer. Until now
that was whoever connects from its own address. This also was

- everybody who comes through a proxy or a tunnel on the same computer, and
- a page of any website whose name is made to lead to the own computer (DNS rebinding).

A caller is from this computer when the connection comes from its own address, **and** the
address in the browser names this computer, **and** no proxy says that it passes something on.
A proxy that hides all three cannot be told apart; the guide says how to set one up.

## Not in this step

- **Notifications by the browser of the phone.** They need HTTPS. [Slack](notices-away.md)
  brings them.
- **Rights per device.** A device that may start an agent may do everything.
