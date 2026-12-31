# Artifacts

An artifact is something to look at that an agent has made for you: slides, a report, a chart that you can move, or a picture. It is an HTML file or a picture, and needs no build and no server of its own.

**Artifacts** is a tab of the **Library** in the sidebar. It shows all of them as small pictures, the one that changed last first. A click opens one, and **All artifacts** in the bar leads back.

Wallfacer keeps the artifacts for the workspace. They are not in your repositories, so nothing has to be committed or ignored. The [backup](backup.md) has them, and they are deleted with the workspace.

## Where they come from

- **New** in the bar opens the chat with the beginning of a request. Say what the artifact should show and send it. An agent makes it.
- An agent in a [chat](chat.md) or a [task](board.md) makes one when you ask for something to look at, for example: "Make slides about our release plan."

A new artifact appears within a few seconds. In the answer of the agent, and in the steps of its work, press the name of an artifact to open it. Type `@` and a part of its name to have an agent work on it again. The [search](board.md) finds artifacts by their name.

A web page that belongs into the project, such as one of a website, is a file like any other: say so, and the agent writes it into the repository. It is in [Files](files.md#web-pages-in-a-repository) then.

## Looking at one

An artifact is shown as a browser shows it. **Source** shows its text, which you can change. **Save** writes it, and no commit is made. What you have not saved stays when you leave the page, and the artifact says **Not saved** in the list.

The menu in the bar has what else you can do:

| Command | What it does |
|---|---|
| **Open** | Shows the artifact alone in a new tab, for slides in full screen or a page with keys of its own |
| **Download** | Saves its file on your computer, to send it to somebody or to put it into a repository |
| **Discard changes** | Goes back to the text that was saved last. It is there while something is not saved |
| **Delete** | Deletes it for good, with the files in its folder when it has one |

To ask an agent about the open artifact, press the chat button in the bar. The [chat](chat.md#what-goes-with-a-message) opens with the artifact attached. On a phone, write into the field below it.

The address of the new tab is good for at least six hours, and until the server is started again. Whoever has the address and can reach the server can read the artifacts of the workspace for that time, but do nothing else with it. For a file of a repository, these are the web files in its folder and below. To send somebody a link that lasts, use the address of the page Artifacts.

When the file changes while you look at it, **Reload** loads it. Until then the artifact stays as it is, so that you do not lose your place.

## What an artifact needs

An artifact can be one HTML file with everything in it, or a folder with an `index.html` and further files: styles, scripts, pictures, fonts, data and more pages. Refer to them by relative addresses, such as `style.css` or `report/data.json`. An address that begins with `/` leads out of the folder.

It can load files from other websites, such as a library for charts. It cannot keep anything in the browser: `localStorage`, cookies and the like are not available to it.

It gets HTML, CSS, JavaScript, JSON, text, XML, pictures and fonts from the folder that the artifacts are in. Other files are not served to it, and nothing outside the folder can be reached, also not through a symbolic link.

## Trust

An artifact runs its scripts, but without the rights of the console. It can read the other web files in its folder and below. It cannot read your tasks, other files or settings, change anything, or use the terminal, in the console as well as in a tab of its own.

It can send what it shows, and what you type into it, to other websites. Open only artifacts that you or your agents have made.
