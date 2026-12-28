# Files

Files shows what is in the folders of your workspace. You can read and change every file, comment on code, and look at web pages that agents have made. **Files** in the sidebar, or `e`, leads there.

## Finding a file

- **The list** has every folder of the workspace. A click opens a folder or shows a file. With the keyboard, the arrow keys move through the list, `Space` shows a file, and `Enter` opens it to write in.
- **Find a file** takes a few letters of a name or of a path. `Enter` opens the first file that was found. The [search](board.md) finds files as well.
- A place in an answer, such as `main.go:12`, opens the file at this line. So does a file in the changes of a [commit](shipping.md).

The address names the file, so you can send a link to it.

## Changing a file

A file that you only look at has a tab in italics, whose place the next one takes. A double click, or a change to the file, keeps the tab.

**Save**, or `⌘S` (`Ctrl+S`), writes the file. In a git repository each save also makes a commit. When an agent has changed the file while you were writing, nothing is overwritten: **See the differences** compares both texts, **Reload** takes the one on disk, and **Overwrite** keeps yours. A file that you have not changed follows the disk.

The editor takes text files up to 2 MiB. A picture is shown, up to 20 MiB, and is not changed here.

## Comments on code

Press **+** beside the number of a line to say what should be different there. **Comments**, below the list, has those that are not resolved, and a click opens the file at the comment. [Comments](comments.md) describes how an agent gets them.

## Pages

A page is an HTML file: slides, a report, a chart that you can move. It needs no build and no server of its own.

Pages are files in the folder `artifacts` of the first folder of the workspace, its subfolders included. They stand above the list, the one that changed last at the top.

### Where they come from

- **New page** opens the chat with the beginning of a request. Say what the page should show and send it. An agent writes the file.
- An agent in [Chat](chat.md) or [Plan](plan.md) makes one when you ask for it, for example: "Make slides about our release plan as one HTML file at `artifacts/release-plan.html`."
- A [task](board.md) works in a copy of its own. Its pages come here when its work is merged.
- You can put an HTML file into the folder yourself.

New pages appear within a few seconds.

### Looking at one

A page is shown as a browser shows it. **Source** shows its text, which you can change like that of any other file. Pictures in the folder are shown too.

**Open in a new tab** shows it alone, for slides in full screen or a page with keys of its own. The address of that tab is good for at least six hours, and until the server is started again. Whoever has the address and can reach the server can read the files of the folder `artifacts` for that time, but do nothing else with it. To send somebody a link that lasts, use the address of the page Files.

When the file changes while you look at it, **Show the new version** loads it. Until then the page stays as it is, so that you do not lose your place.

### What a page needs

A page can be one HTML file with everything in it, or several files next to each other: styles, scripts, pictures, fonts, data and further pages. Refer to them by relative addresses, such as `style.css` or `report/data.json`. An address that begins with `/` leads out of the folder.

A page can load files from other websites, such as a library for charts. It cannot keep anything in the browser: `localStorage`, cookies and the like are not available to it.

A page gets HTML, CSS, JavaScript, JSON, text, XML, pictures and fonts from the folder. Other files are not served to it, and nothing outside the folder can be reached, also not through a link.

### Trust

A page runs its scripts, but without the rights of the console. It can read the files of the folder `artifacts`. It cannot read your tasks, other files or settings, change anything, or use the terminal, in the page Files as well as in a tab of its own.

It can send what it shows, and what you type into it, to other websites. Open only pages that you or your agents have made.
