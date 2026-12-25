---
title: Verification and Docs
status: complete
depends_on:
  - specs/shared/console-redesign/task-detail.md
  - specs/shared/console-redesign/plan.md
  - specs/shared/console-redesign/settings.md
  - specs/shared/console-redesign/agent-graph.md
  - specs/shared/console-redesign/panels-and-overlays.md
  - specs/shared/console-redesign/secondary-screens.md
affects:
  - frontend/scripts/ui-shots/
  - frontend/tests/
  - .github/workflows/frontend.yml
  - Makefile
  - docs/guide/
  - README.md
effort: medium
created: 2026-09-05
updated: 2026-12-25
author: changkun
dispatched_task_id: null
---

# Verification and Docs

## Overview

How the promises of the [console](../console-redesign.md) are held, and how its
documentation stays true.

## Three kinds of tests

```mermaid
flowchart LR
  A["reads the source<br/>designSystem, structure"] --> D[what no screen may do]
  B["mounts a component<br/>beside each feature"] --> E[what a person can do and sees]
  C["opens a browser<br/>scripts/ui-shots"] --> F[what a screen looks like]
```

- **Tests of the source** (`frontend/tests/`) refuse colors written by hand,
  blur on anything but a bar, a palette without enough contrast, and an import from a feature into a
  shared folder.
- **Tests of components** stand beside what they test. They mount it, find a
  control by its name, press it, and read the screen and what the server was
  sent. `frontend/tests/page.ts` has the stand-in server and these helpers.
- **Browser checks** (`make ui-test`) open every screen on demo data in four
  windows: desktop, desktop in dark, tablet and phone. The rules are the same for
  every screen, and `inspect.mjs` has them: nothing fails, nothing leaves the
  window or is covered for good, every control has a name and can be scrolled to,
  every text can be read. A new
  screen is one line in `scenes.mjs`.

All of them run in CI (`frontend.yml`). The browser job is part of this
repository and not of the shared Go checks, because it needs Chromium.

## Pictures

`regen.sh` takes every picture of the guide, the website and the README from the
same demo data, in light and dark. A change of the look is one command away from
true pictures. The console shows the picture that fits its theme.

## Guide

`docs/guide/` has one page for each part of the console, in the words that stand
on the screen. The console shows the same pages under Docs, and the website lists
them from `usage.md`. A change of a screen changes its page.

## Decisions

- The browser checks hold rules and not measures. A list of expected widths fails
  with every change of a screen and says nothing about whether it works.
- Pictures are not compared pixel by pixel. Fonts differ between machines, and a
  person would have to look at each difference.
