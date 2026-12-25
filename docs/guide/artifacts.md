# Artifacts

Artifacts shows web pages that lie in your workspace: slides, a report, a chart that you can move. Agents make them when you ask, and you can put them there yourself. They need no build and no server of their own.

## Where they come from

The page shows the files in the folder `artifacts` of the first folder of the workspace, its subfolders included. Its first lines name that folder.

- An agent in [Chat](chat.md) or [Plan](plan.md) works in that folder. Ask for a page there, for example: "Make slides about our release plan as one HTML file at `artifacts/release-plan.html`."
- A [task](board.md) works in a copy of its own. Its pages come here when its work is merged.

New files appear within a few seconds.

## Looking at one

The list at the top right has the pages first, the newest at the top, and then the other files, each with its size and age. The page that you choose is shown below. The address names it, so you can send a link to it.

**Open in a new tab** shows it alone, for slides in full screen or a page with keys of its own. The address of that tab is good for at least six hours, and until the server is started again. After that, open the file again from this page. Whoever has the address and can reach the server can read the files of the folder for that time, but do nothing else with it. To send somebody a link that lasts, use the address of the Artifacts page.

When the file changes while you look at it, the page says so. **Show the new version** loads it. Until then it stays as it is, so that you do not lose your place.

## What a page needs

A page can be one HTML file with everything in it, or several files next to each other: styles, scripts, pictures, fonts, data and further pages. Refer to them by relative addresses, such as `style.css` or `report/data.json`. An address that begins with `/` leads out of the folder.

A page can load files from other websites, such as a library for charts. It cannot keep anything in the browser: `localStorage`, cookies and the like are not available to it.

Files that a browser can show are listed: HTML, CSS, JavaScript, JSON, text, XML, pictures and fonts. Other files are neither listed nor served, and nothing outside the folder can be reached, also not through a link.

## Trust

A page runs its scripts, but without the rights of the console. It can read the files of the folder `artifacts`. It cannot read your tasks, files or settings, change anything, or use the terminal, in the frame as well as in a tab of its own.

It can send what it shows, and what you type into it, to other websites. Open only pages that you or your agents have made.
