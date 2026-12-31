# Files

Files shows what is in the folders of your workspace. You can read and change every file, and comment on code. It is a tab of the **Library** in the sidebar, and `e` leads there from everywhere.

The page begins with **Changed**: the files that tasks changed last, below the name of the task. A click on the name opens the task. A file that somebody has changed since, or that has changes without a commit, is not listed. **More** shows all of them.

## Finding a file

- **The list** has every folder of the workspace. A click opens a folder or shows a file. With the keyboard, the arrow keys move through the list, `Space` shows a file, and `Enter` opens it to write in.
- **Find a file** takes a few letters of a name or of a path. `Enter` opens the first file that was found. The [search](board.md) finds files as well. Both find [artifacts](artifacts.md) by their name too.
- A place in an answer, such as `main.go:12`, opens the file at this line. So does a file in the changes of a [commit](shipping.md).

On a phone and in a narrow window, the folders are below **Changed**. Each folder is a page of its own, with the way back in the bar. **Find a file** is behind the magnifying glass.

The address names the file, so you can send a link to it.

To ask an agent about the open file, press the chat button in the bar. The [chat](chat.md#what-goes-with-a-message) opens with the file attached. On a phone, write into the field below the file. This begins a new chat with the file attached.

## Changing a file

The open files have their tabs in the bar. **Save** is at its right as soon as there is something to save. A file that you only look at has a tab in italics, whose place the next one takes. A double click, or a change to the file, keeps the tab.

**Save**, or `⌘S` (`Ctrl+S`), writes the file. In a git repository each save also makes a commit. A file that you have not changed follows the disk. When the file was changed on disk while you were writing, nothing is overwritten. A line above the text names the task that changed it, if one did. **Compare** shows the differences between both texts. There, **Reload** takes the one on disk, and **Overwrite** keeps yours.

In a git repository, the end of the line with the cursor shows who changed this line last, when, and the subject of the commit: `You, 3d ago · cart: add the tax`. A line with changes that are in no commit yet shows `Not committed yet`. Hold the pointer over it for the date and the number of the commit. A phone does not show this.

A Markdown file is shown as it looks, with its links and pictures, and so are a [web page](#web-pages-in-a-repository) and an SVG picture. **Source** shows the text, where you change it and comment on it. On a phone, both are in the menu of the bar, with **Rename** and **Delete**. Files are listed there without tabs, and those with changes that are not saved are at the top of the page.

The editor takes text files up to 2 MiB. A picture is shown, up to 20 MiB, and is not changed here.

## New files and folders

**New** in the bar makes a file or a folder in the folder of what you chose last in the list, or on a phone in the folder that is shown. Type its name and press `Enter`; `Esc` makes nothing. **Artifact** in the same menu begins an [artifact](artifacts.md).

The menu at the end of a row, or a right click on it, has **New file** and **New folder** for a folder, and **Rename** and **Delete** for both. `F2` renames the row that has the focus, and `Delete` deletes it. A file that is open stays open under its new name, with what you wrote in it. On a phone, the menu in the bar has **Rename** and **Delete** for the open file or folder.

A file or folder that you delete is gone, and does not go to the trash of your system. Wallfacer names what is lost before it deletes a folder with something in it, or a file with changes that are not saved. In a git repository you can get back what was committed. It makes no commit for any of this, and does not delete a folder that has a repository in it, or `.git`.

## Comments on code

Press **+** beside the number of a line to say what should be different there. On a phone, put the cursor on the line and choose **Comment** in the menu of the bar. **Comments**, below the list, has those that are not resolved, and a click opens the file at the comment. [Comments](comments.md) describes how an agent gets them.

## Web pages in a repository

Every `.html` file in your folders is shown as a browser shows it, wherever it is: a report of your tests, a page of a website, or one that an earlier version of Wallfacer wrote into the folder `artifacts`. **Source** shows its text. Saving it makes a commit, as for every file of a git repository.

**Open** in the menu of the bar shows the page alone in a new tab, and **Download** saves its file on your computer. The page can read the web files in its own folder and below, except hidden ones. What it takes from a folder above is missing. The address of the new tab is good for as long as that of an [artifact](artifacts.md#looking-at-one), and the page has the same [rights](artifacts.md#trust).

What agents make for you to look at, and what is no part of a project, is in [Artifacts](artifacts.md).
