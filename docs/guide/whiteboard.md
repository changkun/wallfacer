# Whiteboard

The Whiteboard is a large sheet to draw on: boxes and arrows for a design, the sketch of a screen, a photo with marks on it. When the drawing says what you mean, give it to an agent. The drawing tool is [Excalidraw](https://excalidraw.com), with all its tools and keys.

![Whiteboard with its tools at the top](images/whiteboard.png)

## Several drawings

A workspace can have any number of drawings. The name of the drawing in the bar opens the list of them, with **New drawing** at its top. The page opens with the one that was changed last.

**…** at the right of the bar has what can be done with the open drawing:

| | |
|---|---|
| **Create spec**, **Propose tasks** | [Asks an agent](#give-it-to-an-agent) |
| **Rename** | Gives it another name |
| **Download** | A file that ends in `.excalidraw`. Excalidraw opens it, on its website too |
| **Open file…** | Makes a new drawing of such a file |
| **Delete** | Asks first. A deleted drawing cannot be brought back |

The menu in the drawing itself, at its top left, saves a picture as PNG or SVG.

## Shapes

**Shapes**, in the bar or in **…** on a phone, opens a panel with symbols that are ready: servers, databases and queues, people and documents, the steps of a process, and the parts of a screen. Press one, and it is put where there is room, or drag it to its place. The field above finds them by name.

You can add shapes of your own. They stand above the others.

- Select something in the drawing, press **…** in the panel, and choose **Save selection as shape**.
- To add a collection from the [libraries of Excalidraw](https://libraries.excalidraw.com), download its file there and choose **Import Excalidraw library…**.

Your own shapes are kept in the browser. They are the same in every workspace, and another browser has its own.

## Give it to an agent

Press the chat button in the bar, or `c`. The [chat window](chat.md) opens with the drawing attached, and you write what you want to know. Remove the drawing with the **×** beside its name to ask about something else.

Requests in **…** begin the message for you:

| | |
|---|---|
| **Create spec** | For what is in the drawing |
| **Propose tasks** | To build what is in the drawing. You start them from the answer |
| **Create spec from selection**, **Propose tasks from selection** | The same for the selected shapes alone. They are there when something is selected |

Nothing is sent before you press Enter, so you can add what the drawing does not say. The agent gets the drawing as it is when you send the message.

The agent gets two files: a picture, and a text with the words in the drawing and what its arrows connect. The text is for models that read no pictures. Arrows are understood best when they end at a shape.

## Saving

The drawing is saved by itself, a second after you stop, and every ten seconds while you go on. Beside its name you see when that was. `Cmd+S` or `Ctrl+S` saves at once.

When a save fails, the bar says **Not saved**, and a line above the drawing says why. It is tried again by itself, and **Try again** does so at once. What you drew is kept in this browser until the server has it, also when you leave the page or close the window. The next time you open the drawing in this browser, it is added.

The browser asks before you close the window only when it has no room to keep the drawing. A drawing with its pictures can have up to 32 MiB.

## Two windows

You can have a drawing open in several windows, or draw together with somebody who uses the same server. Every save adds to what the others have saved:

- New shapes of all windows stay.
- A shape that one side has deleted goes, unless the other has changed it since.
- When both have changed the same shape, the one that was changed more often stays.

Windows of the same browser show each other's changes at once. Another browser shows them when you come back to its window, or when it saves.

## Videos and pages

A link to a video or to a page of a website that allows it can be embedded in the drawing. Posts from X and gists stay empty: they need scripts of their website, which the console does not run.

## Keys

While the focus is in the drawing, keys belong to Excalidraw: `p` takes the pen and does not open Plan. Its help, the button with the question mark, lists them. `Esc` closes a dialog.

The drawing follows the theme of the console.

## Where it is stored

In the data folder of the workspace, under `whiteboards`. Each drawing has a folder with `drawing.excalidraw`, which Excalidraw opens, and `about.json` with its name. They are no files of your repository, and they do not move to another computer.

A drawing from an older version is there as the first one.

## See also

[Workspaces](workspaces.md) for what else belongs to a workspace, [Plan](plan.md) for designs in words, and [Files](files.md) for the web pages that agents make.
