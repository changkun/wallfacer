---
title: Settings
status: complete
depends_on:
  - specs/shared/console-redesign/shell.md
affects:
  - frontend/src/settings/
  - frontend/src/ui/PageTabs.vue
effort: medium
created: 2026-09-05
updated: 2026-12-25
author: changkun
dispatched_task_id: null
---

# Settings

## Overview

One page for what holds for the whole installation. It has a tab for each
subject, and each tab is a column of cards whose rows pair a name and a
sentence with one control.

## Page

`SettingsPage.vue` is a `PageFrame` of reading width with `PageTabs`:
Execution, Harness, Appearance, GitHub, About. The address names the open tab
(`?tab=`). `sandbox`, an earlier name of Harness, still opens it. An unknown
name opens the first tab. A tab that was opened stays alive while another is
looked at, so text that was typed is still there.

`SettingsCard.vue` is the card: a title with an optional icon and state, the
rows, and an optional foot. Rows are the shared `.row`: name, sentence, and the
control at the right edge.

## Saving

`env.ts` holds the settings file as the server answers it, and sends a change
as a patch with nothing but the changed fields. A field that is left out keeps
its value on the server, and an empty model or address goes back to the default.
After a change both the file and `/api/config` are read again.

- **Numbers** (`NumberSetting.vue`) save when the person leaves the field or
  presses Enter. A number outside its range is refused beside the field with
  the range, and the typed text stays. The ranges are those of the server. When
  the server refuses with another range, that one is shown.
- **Switches and lists** save at once and show the stored value until the
  server has taken the new one.
- **Harness cards** save on a button, because a new key is tested before it
  replaces one that works. Leaving the page with something unsaved asks first.

A setting that is also shown elsewhere has one source. The automation switches
are the ones of the board, the theme and the colors come from the `prefs`
store.

When the settings cannot be loaded, the page says so and shows no values.

## Execution

Automation (the six switches, and how many commits a push waits for), Limits
(tasks and tests at the same time, minutes between summaries), Review (critics,
rounds, tokens), System prompts, and the two actions for older tasks, which
write missing titles and summaries.

## System prompts

`SystemPromptsEditor.vue` is a dialog that Settings and the command palette
open. A list names each prompt by what it does and marks the changed ones; a
sentence says when it is used. The text is written in a
[Markdown field](text-fields.md), which shows the tags in a prompt as they are. A
prompt that is no valid template is refused beside the text. Restoring the original, choosing another prompt
with unsaved text, and closing with unsaved text each ask first.

## Models

The first card has the three default models. Then there is a card for each account
(`AccountCard.vue`), described by a table in `accountFields.ts`: its fields, its sign-in, and
what holds without a key. A card shows why agents cannot use the account. A stored key is never sent
back: the field is empty and names the masked key as its placeholder. Test runs
with what is typed, and shows its result in the card. The last card says where keys are kept.
[A person chooses a model](../models-not-programs.md) has the reasons.

## Appearance

The theme (Light, Dark, System) as a segmented control, and the palettes of the
`prefs` store as a group of radio buttons that each show their colors.

## GitHub

GitHub is connected in the latere.ai account. The tab signs in to it, shows the
connected account, and leads to the page that manages it. When the connection
cannot be read, it says that and not that there is none.

## About

The version, address, source and license, and what the server answers about the
present: agents running, tasks by status, memory, and a row while the starting
of agents is suspended.

## Tests

The tests in `src/settings/` drive the page as a person does and look at what
the server was sent: `settings.test.ts`, `models.test.ts`, `github.test.ts`,
`systemPrompts.test.ts`. `src/ui/PageTabs.test.ts` covers the tabs. The scenes
`settings` and `settings-…` in `frontend/scripts/ui-shots/scenes.mjs` open every
tab in a browser.

## Decisions

- Rows have no icon. The name already says what an icon would.
- Names of environment variables are in the guide and not on the page.
- A model name with a space is refused, because no provider has one.
- The language of the console is not a setting, since its text is in English
  only.
