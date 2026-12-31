# Whiteboard

The Whiteboard is a large sheet to draw on: boxes and arrows for a design, the sketch of a screen, a photo with marks on it. It is a tab of **Ideas** in the sidebar. When the drawing says what you mean, give it to an agent. The drawing tool is [Excalidraw](https://excalidraw.com), with all its tools and keys.

![Whiteboard with its tools at the top](images/whiteboard.png)

## Several drawings

A workspace can have any number of drawings. The name of the drawing in the bar opens the list of them, with **New** at its top. The page opens with the one that was changed last.

**⋯** at the right of the bar has what can be done with the open drawing:

| | |
|---|---|
| **Shapes** | Opens the [shapes](#shapes) |
| **Find** | Looks for a text in the drawing |
| **Background** | The color behind the drawing |
| **Rename** | Gives it another name |
| **Save picture** | Saves a PNG or an SVG file, or copies the picture |
| **Download** | A file that ends in `.excalidraw`. Excalidraw opens it, on its website too |
| **Import…** | Makes a new drawing of such a file |
| **Clear** | Asks first, and removes everything from the drawing. Undo brings it back |
| **Delete** | Asks first. A deleted drawing cannot be brought back |

## On a phone

The page shows the whole drawing, without tools. Write into the field below it what should be different, or what to draw when there is nothing yet: an agent changes the drawing. See [Have an agent draw](#have-an-agent-draw).

**Edit** in the bar shows the tools, and **Done** puts them away.

## Shapes

**Shapes** in **⋯** opens a panel with symbols that are ready: servers, databases and queues, people and documents, the steps of a process, and the parts of a screen. Press one, and it is put where there is room, or drag it to its place. The field above finds them by name.

You can add shapes of your own. They stand above the others.

- Select something in the drawing, press **⋯** in the panel, and choose **Save selection**.
- To add a collection from the [libraries of Excalidraw](https://libraries.excalidraw.com), download its file there and choose **Import…**.

Your own shapes are kept in the browser. They are the same in every workspace, and another browser has its own.

## Give it to an agent

Press the chat button in the bar, or `c`. The [chat window](chat.md) opens with the drawing attached, and you write what you want to know. Remove the drawing with the **×** beside its name to ask about something else.

Two buttons in the bar begin the message for you. On a phone they are below the drawing.

| | |
|---|---|
| **Spec** | Asks for a spec of what is in the drawing |
| **Tasks** | Asks for tasks that build what is in the drawing. You start them from the answer |

When something is selected, **⋯** has **Spec from selection** and **Tasks from selection** for these shapes alone.

Nothing is sent before you press Enter, so you can add what the drawing does not say. The agent gets the drawing as it is when you send the message.

The agent gets two files: a picture, and a text with the words in the drawing and what its arrows connect. The text is for models that read no pictures. Arrows are understood best when they end at a shape.

## Have an agent draw

Ask for it in the chat with the drawing attached, for example: "Put a queue between the server and the database". The agent changes the drawing itself. You see the change when its answer is complete, and undo it with `Cmd+Z` or `Ctrl+Z`.

You can go on drawing meanwhile. If you did, both versions are there: the one of the agent keeps the name, and yours is a drawing beside it, for example "Sign-in 2". A notice and the chat name it.

## Saving

The drawing is saved by itself, a second after you stop, and every ten seconds while you go on. The bar says **Saved** beside its name then, and the tooltip of the name says when it was. `Cmd+S` or `Ctrl+S` saves at once.

When a save fails, the bar says **Not saved**, and a line above the drawing says why. It is tried again by itself, and **Retry** does so at once. What you drew is kept in this browser until the server has it, also when you leave the page or close the window. The next time you open the drawing in this browser, it is added.

The browser asks before you close the window only when it has no room to keep the drawing. A drawing with its pictures can have up to 32 MiB.

## Two windows

You can have a drawing open in several windows, or draw together with somebody who uses the same server. Every save adds to what the others have saved:

- New shapes of all windows stay.
- A shape that one side has deleted goes, unless the other has changed it since.
- When both have changed the same shape, both drawings stay. The one that was saved first keeps the name, and the other one is beside it, for example "Sign-in 2". A notice names it.

Windows of the same browser show each other's changes at once. Another browser shows them when you come back to its window, or when it saves.

## Videos and pages

A link to a video or to a page of a website that allows it can be embedded in the drawing. Posts from X and gists stay empty: they need scripts of their website, which the console does not run.

## Keys

While the focus is in the drawing, keys belong to Excalidraw: `p` takes the pen and does not open Plan. **Shortcuts** in the menu **⋯** lists them. `Esc` closes a dialog.

The drawing follows the theme of the console.

## Where it is stored

In the data folder of the workspace, under `whiteboards`. Each drawing has a folder with `drawing.excalidraw`, which Excalidraw opens, and `about.json` with its name. They are no files of your repository, and they do not move to another computer.

A drawing from an older version is there as the first one.

## See also

[Workspaces](workspaces.md) for what else belongs to a workspace, [Plan](plan.md) for designs in words, and [Artifacts](artifacts.md) for the slides, reports and charts that agents make.
