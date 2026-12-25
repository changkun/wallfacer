# Whiteboard

The Whiteboard is a large sheet to draw on: boxes and arrows for a design, notes, a photo with marks on it. Each workspace has one drawing. The drawing tool is [Excalidraw](https://excalidraw.com), with all its tools and keys.

![Whiteboard with its tools at the top](images/whiteboard.png)

A link to a video or to a page of a website that allows it can be embedded in the drawing. Posts from X and gists stay empty: they need scripts of their website, which the console does not run.

## Saving

The drawing is saved by itself, a second after you stop, and every ten seconds while you go on. The top bar says **Saved**, **Saving…** or **Not saved**.

When a save fails, a line above the drawing says why. It is tried again by itself, and **Try again** does so at once. What you drew is kept in this browser until the server has it, also when you leave the page or close the window. The next time you open the whiteboard in this browser, it is added to the drawing.

The browser asks before you close the window only when it has no room to keep the drawing. The drawing with its pictures can have up to 32 MiB.

## Two windows

You can have the whiteboard open in several windows, or draw together with somebody who uses the same server. Every save adds to what the others have saved:

- New shapes of all windows stay.
- A shape that one side has deleted goes, unless the other has changed it since.
- When both have changed the same shape, the one that was changed more often stays.

Windows of the same browser show each other's changes at once. Another browser shows them when you come back to its window, or when it saves.

## Library

The library holds shapes to use again. It is kept in the browser and not with the drawing, so it is the same in every workspace, and another browser has its own. To add a collection from the Excalidraw website, download its file there and open it in the library.

## Keys

While the focus is in the drawing, keys belong to Excalidraw: `p` takes the pen and does not open Plan. Its help, the button with the question mark, lists them. `Esc` closes a dialog.

The drawing follows the theme of the console.

## Where it is stored

In the data folder of the workspace, as `whiteboard.json`. It is no file of your repository, and it does not move to another computer. The menu at the top left saves the drawing as a file or a picture, and opens such a file.

## See also

[Workspaces](workspaces.md) for what else belongs to a workspace, and [Plan](plan.md) for designs in words.
