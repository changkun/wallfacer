---
title: "Notices Away from the Computer"
status: complete
depends_on: []
affects:
  - internal/notice/
  - internal/slack/
  - internal/edge/
  - internal/apicontract/routes.go
  - frontend/src/settings/
  - frontend/src/shell/
  - docs/guide/configuration.md
effort: medium
created: 2026-12-28
updated: 2026-12-28
author: changkun
dispatched_task_id: null
---

# Notices Away from the Computer

Wallfacer tells the person when work needs them, when an event begins, how their day looks
and when a backup fails. It does so on the computer only: in the browser, or over the
system. Agents work longest while nobody sits there, and that is when a task that waits
costs the most.

A notice that nobody has seen goes to Slack, which brings it to the phone.

## What it stands on

| Assumption | If it does not hold |
|---|---|
| The person uses Slack and has it on their phone | Another service takes the place of Slack. `notice.Messenger` is the one thing that it has to do |
| Slack brings a direct message to the phone when the person is not at their computer | It does by default, after ten minutes without the mouse on the desktop. The person can change that in Slack |
| The computer runs and has a network | Nothing is sent. What was to be sent is tried again for an hour |

Constraints:

- **Titles leave the computer.** Until now they did only for a team. So nothing goes to Slack
  before the person connects it, and the settings say what is sent.
- **Wallfacer has no server of its own** that could hold the secret of an app for Slack. So
  the person makes the app, in their own Slack, and it can do one thing.
- **The address that takes the messages is a secret.** Whoever has it can write there.
- **A notice must not come twice** to somebody who sits at the computer.

## When a notice goes out

There is one rule and no setting for it: **a notice goes to Slack when Wallfacer has not been
used for two minutes, and not after somebody has used it since.**

- A person who works in the console sees the notice there. Their next press or word tells the
  server that they are there, and the notice is dropped.
- A person who has left gets it at once, or, when they have just left, two minutes after their
  last press.
- Notices that wait at the same time become one message.

The page says that it is used, at most once a minute, and at the first use after a notice. The
server cannot conclude it from other requests, because an open page asks by itself.

What waits is in memory. A restart within these two minutes loses it, which is accepted: the
board shows the same after the start.

## Slack

An **incoming webhook** is an address that takes messages for one place in one Slack. The
person makes a small app with one press: Wallfacer opens the page of Slack with the
description of the app filled in, which asks for the right `incoming-webhook` alone. There they
choose their own name as the place and copy the address.

Another way would be a bot with a token. It could write to everybody in that Slack, needs more
rights and the ID of the person, and gives nothing more for this purpose.

- **Connecting sends a message**, so the person sees at once where it arrives. An address that
  Slack does not know is refused in the field.
- **Only the addresses of Slack are taken.** Wallfacer sends to no other server, whatever is
  entered.
- **The address is kept as a [secret](../../internal/envconfig/secret.go)**, not in the settings
  that agents receive, and it is in no answer of the API and in no log.
- **What Slack no longer takes** ends the connection: the app was removed, or the place was
  archived. The person is told on the computer, once.
- **Too many messages, or no answer**: tried again after the time that Slack names, or a minute,
  until the notice is an hour old.

The texts were partly written by others, such as the title of an event. They are escaped, so
that nobody is mentioned and no link hides its address.

A message has the title and the line below it, which names the workspace, and, once
[another device](other-devices.md) can open the board, a link to the page.

## Not in this step

- **Answers from Slack.** That needs a server that Slack can reach.
- **Other services and email.** They come when somebody needs one.
- **Which notices go to Slack.** The switches under **Tell me when** hold for every place.
