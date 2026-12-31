---
title: One Purpose for Each Page
status: complete
depends_on:
  - specs/shared/console-redesign.md
affects:
  - frontend/src/shell/nav.ts
  - frontend/src/board/
  - frontend/src/plan/
  - frontend/src/plan/map/
  - frontend/src/notes/
  - frontend/src/shipping/
  - frontend/src/files/
  - frontend/src/whiteboard/
  - internal/handler/whiteboard.go
  - docs/guide/
effort: large
created: 2026-12-28
updated: 2026-12-30
author: changkun
dispatched_task_id: null
---

# One Purpose for Each Page

## Problem

The console had eleven pages in its navigation, and most of them showed all they
knew. Whoever opened one for the first time could not say what it is for or what
to do first. Seen in use:

- An empty board and an empty chat were the same screen: a heading and a box.
- Notes had two buttons and a list, and nothing that said a meeting can be
  recorded. One had to make a note first and then find **Record** in it.
- Shipping began with a list of commits.
- Mission Control showed the specs and tasks of Plan in another form, on a page
  of its own, with a name that says nothing.
- The files of the workspace were behind an icon on the board.
- Artifacts said neither where they are nor how one comes to be.
- A drawing could be made and then not be used for anything.

## The rule

A page answers one question. Its answer is at the top, without a scroll, and the
usual next step is one press. What answers another question goes to the page of
that question, or folds to one line that says what is inside.

A page has one leading button at most, and it is the usual next step. A page with
nothing in it yet shows that same step, in the same place that it has later, so
that nothing has to be learned twice.

## The pages

| Page | Its question | The step that is one press away |
|---|---|---|
| Chat | What do I want? | Write |
| Plan | What comes next? | The next step of a spec or a task |
| Board | What is worked on, and what waits for me? | Look at what waits |
| Shipping | What do the people who use it not have yet, and what holds it up? | Release, or what is needed for it |
| Schedule | What happens when? | New entry |
| Notes | What was said? | Record, or write |
| Files | What is in the folder? | Open a file |
| Artifacts | What have agents made for me to look at? | Open one, or have one made |
| Whiteboard | How do I draw it for an agent? | The chat, with the drawing attached |
| Agents | Who works on a task, in which order? | Try it |

*Changed on 2026-12-29:* each page kept its question, but the navigation no longer lists nine of them.
A person works on a project and not on a function ([Pages around the project](around-projects.md)):

- **Inbox** is new: *What waits for me?*, over all projects and workspaces, with the usual step of each. The calendar of Schedule has only what has a time.
- **Chat** is the conversation on the page of a project. **Plan** has no entry; a project and the search lead to it.
- **Notes and Whiteboard** are Ideas, and **Files and Artifacts** are the Library: two entries, with a tab for each page.
- **Agents** is a page of Settings.
- **Board and Shipping** are below the projects, because they are about all of them.

Usage and Docs are in the menu at the foot, with Settings.

Search stays above both. A page that has gone leads to where its content is now:
`/mission` to `/plan?view=map`, `/chat` with a chat of a project to that project, `/agents` to
`/settings?tab=agents`.

## Board

Without a task the board shows its four columns, and **New task** as the first
row of Backlog, where it always is. The offer of the team's board for the same
repository stands above the columns. The box and its heading go: a chat is where a
wish is written, and `N` opens the form.

## Plan

**List**, **Columns** and **Map**, in the menu View, are three views of the same thing. The map is what
was Mission Control, with all that it could do: the search, the filter by state,
the archived ones, the longest chain of what waits for each other, the next
steps. The view is in the address (`view=map`) and is kept for the browser.

Without a chosen spec, the list has the next steps beside it, each with the
button that does it. They come from the same function as those of the map.

Finished specs whose code has changed since are one row above the list, which
says how many there are. It is pressed as a whole and shows only those.
**They are still right** for all of them stands there and nowhere else, because
it is a statement about something that one should have seen.

## Notes

The page begins with a field to write in. Below its text are **Record**,
**Transcript** and **Save**. A note exists once it has something in it: the text,
a recording or a transcript. Its title is the first line of what was written, for
a recording the event that it belongs to, or else its day and time, until the
write-up names it. A note that is empty when one leaves it is deleted, without a
question, since nothing is lost.

## Shipping

*Changed on 2026-12-29:* the page had a large number of commits with a chart, and the tabs Activity
and Setup. Somebody who opened it for the first time did not see what to look at. The number asked
nothing of anybody, and the same commits stood in two tabs in two designs.

The page has three parts, in this order:

1. **What waits for the person**, each in one row with its button: a branch that fails, a pull request
   to merge, failed checks, a review, a deployment, an error in production. On a phone a row is at
   most 56 px high. Nothing is there when nothing waits.
2. **What can go out**, in tasks and not in commits: "9 tasks to release", with Release. With
   nothing to release it is one grey line with the last release, and no button. Where the way to a
   release is not chosen, the button is "Set up…", or there is one row with what was found.
3. **What is out**: the releases. A release opens in its place, to a line that names its kinds of
   commits, its workflows, its hooks and its commits.

Between them stand Pending, what is on its way and needs nobody, and Deployments; Errors is the last,
where a source is connected. All of it is one page with headings and no tabs: tabs hid two of the three
answers, and each had a design of its own. An address with `?tab=releases` or `?tab=errors`, as
notifications have it, scrolls to that part. A row is a mark, a name, a few grey words, and the
action at the end of the column (`ShippingRow.vue`), on one left edge and without a card.

- **A change is one row everywhere**, with the same title. A release opens to the same rows.
- **Only what is missing has a mark**: not tested, not approved, an exception. What every
  row lacks is grey and calls nobody. The filter stands above the rows.
- **No chart.** Bars of colors for the kinds of commits needed a legend, and nobody compares two
  releases by them. The open release says it in words.
- **How the work ships is a setting**: two rows, Merge and Release, whose lists say what each choice does.
  They are on the page Shipping of the settings of the workspace, and the same two rows
  open in place of the suggestion when a person changes it.
- **The navigation** counts what waits for the person here in the number at Inbox, on every device. What
  runs is not counted.

With several repositories, the page shows one, and their names in a line lead to the others.

The page of a commit begins with the task that it is the work of, as a link, and the
list of its files with a bar for the size of each change. A press opens one, and a
commit of one file has it open. A new Markdown file is shown as it reads, and any other
new file with one column of numbers. Then come the words of the commit, and at the side who
accepted it and its checks.

## Files

A page with the tree at the side and the open files beside it, under one tab
each. It takes over what stood beside the board: the tree, the comments on code
and the editor. The list of the prompts of tasks goes, because Plan has the same
one. `E` leads there from everywhere, and a place
such as `main.go:12` in an answer opens there. The address names the file and the
line, so that a file can be linked to: from an answer, from the changes of a
commit, and from a spec that is behind the code. **Find a file** takes a few
letters of a name, and so does the search.

The page begins with the files that tasks changed last, each below its task. **New** is one
menu for a file, a folder and an artifact. On a phone each folder is a page. A web page of a
repository is shown as a browser shows it, and **Source** shows its text.

## Artifacts

Slides, reports and charts that an agent made for the person to look at (`files/ArtifactsPage.vue`).
Wallfacer keeps them for each workspace, because a report for a person does not belong into the
commits of a repository ([Pages](../../docs/internals/data-and-storage.md#pages)). The words of the
console are artifact and 成果; the folder and the API call them pages.

`/artifacts` shows all of them as small pictures, the one that changed last first. **New** begins a
chat with the beginning of a request, and an agent makes the artifact. Without one, the page says
what comes here.

`/artifacts?file=<whole path>` has one open. It is the editor of Files with nothing beside it: the
artifact as a browser shows it, **Source**, and a menu with Open, Download, Delete and, while
something is not saved, Discard changes. An artifact has no tab in Files, so the list says which has
changes that are not saved, and the menu takes them back. The bar has the way back to the list.

What the two pages have in common is in `files/fileOnTop.ts`: the address names the open file and the
line, and both follow each other. An address of Files that names an artifact leads to Artifacts, so
every link from before works. A file that is no whole path, `/artifacts?file=report.html`, is one in
the folder `artifacts/` of the first repository, and leads to Files.

## Whiteboard

- **Several drawings**, each with a name. They are files in the folder
  `whiteboards/` of the data of the workspace: for each a folder with
  `drawing.excalidraw`, as the drawing program writes it, and `about.json` with
  the name. The drawing that existed becomes the first one. A workspace always
  has one: without a file, an empty one answers in its place.
- **What is saved is always said**, beside the name: when it was saved, or why
  not.
- **Shapes** opens a panel with symbols that come with Wallfacer: machines,
  databases, queues, people, screens, documents, arrows of a process. They are
  drawn from data in the program and ask no other site for anything. What one
  adds to the library of the drawing program stands above them, in the same
  panel, and the button for its own library goes.
- **The chat button of the bar** opens the chat with the drawing attached, for any
  question. **Spec** and **Tasks** beside it begin the message too. When the person sends it, the agent gets two files: a picture of the
  drawing, or of what is selected, and an outline in words with its texts and what its
  arrows connect, so that an agent whose model reads no pictures has them too.
- **One menu**, that of the page. What the menu of the drawing program had is in
  it: finding a text, the color behind the drawing, a picture, an empty sheet. The
  sheet has no words of welcome and no hints; the help of the drawing program lists
  its keys.
- **An agent changes a drawing** when the person asks for it. Every chat is told where
  the drawings are. The page reads the drawing again when an answer ends, and the
  person can undo what came. What a person draws is never lost: when both have
  changed a drawing, the agent's version keeps the name and the person's is beside it.
- **On a phone** the drawing is there to look at, as a whole. A line below it asks an
  agent for a change, with **Spec** and **Tasks** beside it. The tools come after
  **Edit**.

## Agents

Has a spec of its own, because it is about what runs and not about a page.

## Order of the work

1. The navigation, the empty board, the two views of Plan.
2. Notes and Shipping.
3. Files with the artifacts.
4. The whiteboard.
5. Agents.

Each step brings its tests, its guide and its pictures.

## Decisions

- **The board loses its panel of files.** A file beside the board was useful to
  few and hid the way for everybody. What was open there is open on the page.
- **Whiteboard stays a page.** It could have become a kind of note. A drawing
  needs the whole width, and its next step is a chat and not a write-up.
- **No page is removed without its functions having a place.** The table above
  says where each is now.
