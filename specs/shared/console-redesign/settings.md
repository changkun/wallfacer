---
title: Settings
status: complete
depends_on:
  - specs/shared/console-redesign/shell.md
affects:
  - frontend/src/settings/
  - frontend/src/ui/PageList.vue
effort: medium
created: 2026-09-05
updated: 2026-12-29
author: changkun
dispatched_task_id: null
---

# Settings

## Overview

What holds for the whole installation and what holds for one workspace, with a page for each
subject. A page is
one column of 720px with groups of rows, and a row pairs a name with one control.

## Page

`SettingsPage.vue` is a `PageList`, the part that the docs are made of too: the names of the
pages at the side in groups with a small grey title, and the open one beside them under
its own name.

| Group | Pages |
|---|---|
| Preferences | Execution, Models, System prompts, General, Notifications, Recording |
| the name of the workspace | General, Hooks, Shipping, Team, Linear teams, [Analytics](secondary-screens.md#analytics) |
| System | Connections, Organizations, Devices, This computer |

Where the page is narrower than 620px, the list and a page take turns: the address without a
page has the list, and a page has the way back to it in the bar. A page is hidden and not taken
away meanwhile, so text that was typed is still there.

The address names the open page (`?tab=`). Beside the list, one without a page opens the first,
and so does an unknown name. `harness` and `sandbox`, earlier names of Models, still open it.
`github`, `linear` and `calendars` lead to their rows on Connections, and `storage`, `backup` and
`about` to their groups on This computer. Each name in the list is a link, so the way
back in the browser leads to the page before. A page that was opened stays alive while another
is looked at, so text that was typed is still there. Analytics is the exception: nothing is
typed there, and its numbers are counted again at each look.

### The pages of a workspace

`workspace/pages.ts` says whose the pages are and which there are. A page that would hold
nothing for this person is not in the list: Hooks and Shipping need a folder, Team an
organization or a board of a team, Linear teams a connection to Linear, and Analytics the
workspace that is on screen, since the costs of no other are known. The address of a page that
the workspace does not have opens General.

`?of=` names the workspace, and without it the pages are about the one on screen. They act on
the workspace that they are given, so one can be set up while another is open; the links of the
list carry the name along until one leads elsewhere. A workspace that is not there is said to
be missing, and no other takes its place. `workspaceSettings()` in `lib/links.ts` makes these
addresses.

The name of the workspace stands over its group and nowhere else on the page. Where the list is
not beside the page, it stands under the name of the page. Each change is saved at once, for which
`workspace/saving.ts` is the one way, and a page has no button that ends it. **Delete
workspace…** is the last thing on General.

### Groups

`SettingsCard.vue` is a group: a title with an optional icon and state, the
rows, and an optional foot, all on the page itself without a frame
([Classes](tokens-and-primitives.md#classes)). Rows are the shared `.row`: the name, a sentence only
where a person could choose wrongly without it, and the control at the right edge. A choice is words
with an arrow (`small` of `AppSelect.vue` and `ModelField.vue`); a frame means that something is
written there.

`OpenRow.vue` is a row with more behind it than one control: one line that is pressed anywhere,
and below it what it opens, which begins under the name. It says how it stands only when that
matters: connected, something goes on, or something is wrong. That nothing is connected, installed
or tested yet is seen by the missing word, and what to do about it is behind the row.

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
- **Accounts** save on a button, because a new key is tested before it
  replaces one that works. Leaving the page with something unsaved asks first.

A setting that is also shown elsewhere has one source. The automation switches
are the ones of the board, the theme and the colors come from the `prefs`
store.

A setting that nearly nobody changes is not on a page. Its value is the default, and the
settings file or the record of the workspace can have another. While one of them has,
`ChangedSetting.vue` is its row: the name, the value in grey, and **Reset**. So what somebody has
set before still counts, can be seen, and can be taken back. These are the checks at the same
time, the models for reviews and for titles, the search for a newer version, how long
recordings are kept, and for a workspace the unattended turns and whether agents read the
notes.

When the settings cannot be loaded, the page says so and shows no values.

## Execution

Automation (the switches of the board) and Agents (tasks at the same time, and whether the
computer stays awake). Titles and summaries that are missing are written without a press. How work
is reviewed, and by which models, is set for each workspace with its [hooks](../task-hooks.md).

The number of tasks for one workspace is on its page, to which the board leads.

## System prompts

A page of its own (`PromptsTab.vue`), which the command palette opens too, with an `OpenRow` for each
prompt (`PromptRow.vue`): its name, and whether it was changed or is not saved. Its text is below it, in a
[Markdown field](text-fields.md), which shows the tags in a prompt as they are. A prompt that is
no valid template is refused below the text. What is typed stays when the row is closed or
another page of the settings is opened. Reset asks first, and so does leaving the settings with
unsaved text.

## Models

The first group has the default model and where keys are kept. While no model is chosen it has no
logo, since "First connected account" is no model. The second has a row for each account
(`AccountRow.vue`, an `OpenRow`): its logo, its name, what the agents get in with, and its state in
one word when it has one (`accountState.ts`). A press
opens the rest below it, described by a table in `accountFields.ts`: the last test and why it
failed, the sign-in, and the fields. Text that is typed and not saved stays when the row is
closed, and its state is "Not saved". A stored key is never sent back: the field is empty and
names the masked key as its placeholder. Test runs with what is typed, and shows its result in
the foot.
[A person chooses a model](../models-not-programs.md) has the reasons.

## General

The theme (Light, Dark, System) as a segmented control, the palettes of the
`prefs` store as a group of radio buttons that each show their colors, and the key that sends
a chat message. Its address is still `appearance`.

## Notifications

Where notifications go, and about what. Only the places have a picture. Slack is an `OpenRow` like
the connections.

## Recording

Who transcribes. The language is there once somebody does.

## Connections

One group with an `OpenRow` for GitHub, Linear and the calendars: whose account it is and how it
stands in one line, and behind it what can be done. When a connection cannot be read, the row
is "Not loaded", since no word means that nothing is connected.

What works without an app of one's own comes first, and the form for an own app is the last
row, closed. For the calendars that is Apple Calendar and an iCal address; Google is offered
once there is an app. GitHub has no way without an app, and Wallfacer ships none, so its row
says that one is needed.

An account of the calendars has one menu for everything that is done to it, also for being
asked whether events may be changed. Its calendars are a row each. A computer has one Apple
Calendar, so its row has **Reconnect** and it is not offered a second time.

## This computer

Three groups. **Storage** is one number and one button: what the working copies of all tasks take,
and **Free space** for all that nothing uses. Files that nobody has used for 7 days go by
themselves, so there is no list to work through. The button asks first, because what git ignores
is lost.

**Backup** has one row for the folder: a field while there is none, and the path after that.
The command that puts a backup back is behind **Restore** on the latest one, so it is not there
before there is one.

**Wallfacer** is the version, a newer one where there is one, the source and the license. The
address is in the browser, and what the server is doing is on the board.

## Tests

The tests in `src/settings/` drive the page as a person does and look at what
the server was sent: `settings.test.ts`, `workspace/workspace.test.ts`, `models.test.ts`, `github.test.ts`,
`prompts.test.ts`. `src/ui/PageList.test.ts` covers the list. The scenes
`settings`, `settings-…` and `workspace-…` in `frontend/scripts/ui-shots/scenes.mjs` open every
page in a browser.

## Decisions

- Rows have no icon, and neither have the names of the pages, except for the logo of a service and
  the place that a notification goes to. The name already says what an icon would.
- Groups were cards, with lines between their rows and frames around their lists to choose from: a
  frame in a frame in a frame. Nothing was found faster by them, and space says the same.
- Names of environment variables are in the guide and not on the page.
- A model name with a space is refused, because no provider has one.
- The language of the console is not a setting, since its text is in English
  only.
