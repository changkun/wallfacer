---
title: Text Fields for Markdown
status: complete
depends_on:
  - specs/shared/console-redesign/tokens-and-primitives.md
affects:
  - frontend/src/ui/markdown/
  - frontend/src/ui/shortcuts.ts
  - frontend/src/ui/icons.ts
  - frontend/src/task/TaskForm.vue
  - frontend/src/task/open/
  - frontend/src/chat/
  - frontend/src/comments/CommentForm.vue
  - frontend/src/agents/AgentEditor.vue
  - frontend/src/settings/PromptRow.vue
effort: large
created: 2026-12-25
updated: 2026-12-30
author: changkun
dispatched_task_id: null
---

# Text Fields for Markdown

## Overview

What a person writes to an agent or to another person is Markdown. While it is
written it looks the way it reads: `**bold**` is bold and `- ` is a bullet. Tools do the
same for somebody who does not know the marks.

One part does this for every such field: `MarkdownField` in `ui/markdown/`.

## Constraints

- **The text is the Markdown, byte for byte.** Agents, files and GitHub get what the
  field holds. An editor that keeps a document of its own and writes Markdown from it
  would change what nobody touched: the marks of a list, line ends, tags such as
  `<goal>`, and `{{.Prompt}}` in the instructions of an agent.
- **`@` and `/` work on the text.** Their menus need the characters before the cursor.
- **The keys of the console stay as they are.** Enter sends in a chat, ⌘Enter sends
  elsewhere, Escape closes the layer on top, and Tab leaves the field.
- **An input method composes in the field**, for example for Chinese, so nothing may
  redraw the line under it by hand.

## Decision

CodeMirror 6, which the file editor uses already. Its document is the text. What a
person sees is laid over it as decorations: a mark is hidden, a word gets a class, a
line gets an indent. The text is never written from what is shown.

| Considered | Why not |
|---|---|
| Tiptap, ProseMirror, Lexical | Their document is a tree, so the text is written anew from it on every change. Also a second editor library. |
| `contenteditable` with own code | Input methods, undo and selection differ in every browser. |
| A preview beside the text | It was there as a button. The person has to leave the text to see it. |

## The shape

A field with a frame is one line until there is more to see (`field-shape.css`):

```
( Spec: Sign in with a device code  × )
[ +  Message the agent…                              mic  send ]
```

With a line of its own for the buttons (`stacked`) it has room for two more:

```
[ Describe the task                                         ]
[                                                           ]
[ +  Aa  @                    Backlog v  Auto v  mic    Add ]
```

- **One button for all that can be added**, **+** at its left (`Insert`): files, what the
  screen adds to them, the sources of `@` and `/`, **Formatting**, and last, below a line, what
  the screen sets beside the text (`adds` from the first that is `separated`). Everything in the
  menu has a second way: a file is dropped, a sign is typed, a tool has a key.
- **What is used while writing is in the line of the buttons where there is one**: **Aa** for the
  tools of the format, and `@`. Neither is in the menu then; only the narrow field
  of a new task, which has two values in the line, keeps `@` there (`crowded`). A menu with nothing left, as that
  of a comment, is not there.
- **At its right it speaks and sends.** Between the two is what is chosen for the text
  (the slot `beside`): when a task starts, and what the agent runs on, as the word "Auto" with an arrow, or the logo of the model. It is as high as the other
  buttons, and at the foot of a phone it is there while somebody writes. `SendButton` is an arrow everywhere, with what a press
  does as its label. It is a grey mark until there is something to send, so a field at rest has
  no dark button. While an agent answers and nothing is written, Stop has its place. A form has
  its one button there (`SubmitButton.vue`), as a word: **Add**, **Start**, **Save**. It too is
  only grey letters until it can be pressed.
- **It grows with the text**, and the buttons stay on the last line. A field narrower than 440px,
  and one at the foot of a phone, gives the text the whole width while somebody writes and puts
  the buttons below it. The narrow one does so all the time when what the agent runs on is in it. One with several lines from the beginning (`rows`) has them below on a
  computer too. Files stand above the text.
- **What goes with a message stands above it**, since the field is the lowest thing of a page. Each is a
  chip as that of a file (`.attached` in `primitives.css`): a mark, what it is in grey, its name, and × to take it off. So
  stand the spec, what was attached, the files and the comments, and in a thread, as a
  line of words, who reads it. A field that is about nothing has nothing above it.
- A button lies in the corner of the field with the corners of the field less the room between
  them. `small` is the same shape in a form, as low as its other fields.

The shape is the same for a chat, its window, a message to a task, a comment, an answer, a note,
a new task and what an agent should do. A screen gives the field its words and its menu, and no
size. A title that is written on a sheet is a line in the same shape (`TitleField.vue`).

Two texts have another shape:

- `bare` is a text that is the page itself, such as an open note (`page-shape.css`). It has the look
  of every field and is as high as what is left of the window, so that it is clear where one writes.
  A press beside or below the lines writes too (`pressed.ts`). On a phone it is as wide as the window,
  and the text loses no width to a second margin.
- `plain` is the value of a row in a form, such as the requirements of a task. It has no menu and
  no tools, and their keys work.

## How it looks and works

| Markdown | In the field |
|---|---|
| Bold, italic, struck out, code, a link | Styled. The marks are shown while the cursor touches it, so that they can be changed. |
| Heading | Larger. `##` is shown while the cursor is on the line. |
| List, numbered list, `- [ ]` | A bullet, the number, a box that can be ticked. Lines that wrap stay indented. |
| Quote | A line at its left. |
| Code block | On a ground of its own, colored by its language. The fences are shown while the cursor is in it. |
| Table, Mermaid diagram | Drawn. The source is shown while the cursor is in it. |
| HTML, `{{…}}` | As it was typed. |

- **Enter** goes on with a list or a quote and ends it on an empty item. An empty line
  stays below what was ended, and a tool that takes a mark away leaves one too: right
  below a list or a quote, Markdown counts a plain line as part of it. **Backspace** at
  the start of an item removes its bullet.
- **Tab** at the start of an item puts it below the item before it, and **Shift+Tab**
  takes it back. Anywhere else Tab leaves the field, so that nobody is caught in it.
- **A number is shown as it will be read**: `1.`, `1.`, `1.` are 1, 2 and 3.
- **An address pasted over a selected text** makes it a link.
- **The tools** are bold, italic, strikethrough, the style of the line (text and three
  headings), link, numbered list, bullets, quote, code, code block and divider. A tool
  is pressed while the cursor is in what it makes, and pressing it again undoes it.
  Underline is not among them: Markdown has no mark for it.
- The tools come when they are of use: over a text that is selected, once the pointer has let go
  (`SelectionTools.vue`). On a phone the system has its own menu there, so they are above the
  text in the field, which grows upwards. **Formatting**, in the menu or as **Aa**, keeps the row
  in the field in which it is pressed. The choice is remembered for what is written there (`kind`):
  the next field for a chat begins as the last one was left, and one for a comment does not.
- The row is one stop for Tab; the arrow keys move in it. In a narrow field the last
  four tools are in a menu, and on a phone all of it fits into 390px.
- **A text that is the page itself** (`bare`) has all its tools above it, dictation and **Aa** too,
  so that nothing stands under the last line. The row is there from the beginning, and **Aa** hides
  it, with a choice of its own.
- **A hairline is between the row and the text**, in every field, with at least 12px below it. The text
  begins where the icon of the first button does.
- **A screen can draw an entry of a list itself** (`parts`). A note does that with what there
  is to do, which has a button and a state. The text keeps the entry as it is written.
- **Preview** is gone from the text of a task and from the instructions. The field
  shows all that it showed.

## Where it is used

A new task, a changed one, a routine and the first task of a workspace; the reply to
an agent and the comments on its changed lines; what a test should check; a message
in a chat, and one that waits; a comment on a spec and on a pull request; the
instructions of an agent, and those in the settings.

The file editor shows a file as it is, with numbers beside its lines, and is not
changed. Fields for a name, a tag or a path are plain.

What was written this way is shown the same way after it was sent: a message that
waits, and a comment on a line.

## Structure

| File in `ui/markdown/` | Job |
|---|---|
| `MarkdownField.vue` | The box: tools, text, menu for `@` and `/`, bar |
| `field-shape.css`, `page-shape.css` | The shape of a field, and of a text that is the page itself |
| `pressed.ts` | What a press beside the lines does |
| `FormatBar.vue` | The row of tools |
| `SelectionTools.vue`, `selected.ts` | The same tools over a selected text |
| `formats.ts` | What a tool does to the text, and which ones the cursor is in |
| `live.ts` | What lies over the text |
| `keys.ts` | What Enter, Backspace and Tab do in a list, a quote and a code block |
| `editor.ts` | Puts these together with the language |
| `useSuggestions.ts` | The menu for `@` and `/` |

`ui/` knows no feature, so a field gets the sources of its menu from outside.

## When it is right

- The text that is sent equals the text that was typed, for every construct above.
- A tool pressed twice leaves the text as it was.
- Each field can be used with the keyboard alone, and has its name.
- Typing into a text of 100 KB stays fluent: a key takes less than 50 ms.
