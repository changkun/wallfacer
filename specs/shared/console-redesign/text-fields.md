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
  - frontend/src/plan/CommentForm.vue
  - frontend/src/agents/AgentDialog.vue
  - frontend/src/settings/SystemPromptsEditor.vue
effort: large
created: 2026-12-25
updated: 2026-12-29
author: changkun
dispatched_task_id: null
---

# Text Fields for Markdown

## Overview

What a person writes to an agent or to another person is Markdown. While it is
written it looks the way it reads: `**bold**` is bold and `- ` is a bullet. A row of
tools above the text does the same for somebody who does not know the marks.

One part does this for every such field: `MarkdownField` in `ui/markdown/`.

## Constraints

- **The text is the Markdown, byte for byte.** Agents, files and GitHub get what the
  field holds. An editor that keeps a document of its own and writes Markdown from it
  would change what nobody touched: the marks of a list, line ends, tags such as
  `<goal>`, and `{{.Prompt}}` in a system prompt.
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
- The row is one stop for Tab; the arrow keys move in it. In a narrow field the last
  four tools are in a menu.
- **Aa** in the bar below the text hides the row, in every field, and is remembered. In the
  field of the chat and in the form of a task the row is hidden until it is asked for,
  with a choice of its own.
- **Without a frame** (`bare`) the field is the content of its window, as in the form of a
  task. Where the text is the page itself, as an open note, all its tools are above it,
  dictation and **Aa** too, so that nothing stands under the last line.
- **A screen can draw an entry of a list itself** (`parts`). A note does that with what there
  is to do, which has a button and a state. The text keeps the entry as it is written.
- **Preview** is gone from the prompt of a task and from the system prompts. The field
  shows all that it showed.

## Where it is used

A new task, a changed one, a routine and the first task of a workspace; the reply to
an agent and the comments on its changed lines; what a test should check; a message
in a chat, and one that waits; a comment on a spec and on a pull request; the prompt
of an agent; the system prompts.

The file editor shows a file as it is, with numbers beside its lines, and is not
changed. Fields for a name, a tag or a path are plain.

What was written this way is shown the same way after it was sent: a message that
waits, and a comment on a line.

## Structure

| File in `ui/markdown/` | Job |
|---|---|
| `MarkdownField.vue` | The box: tools, text, menu for `@` and `/`, bar |
| `FormatBar.vue` | The row of tools |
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
