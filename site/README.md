# The website

This folder makes <https://changkun.de/tools/wallfacer/>: the start page in English and Chinese, the guide and the technical reference from `docs/`, and the changelog from `CHANGELOG.md`.

| Command, in the repository's folder | What it does |
|---|---|
| `make site-dev` | shows the site on <http://localhost:8480/tools/wallfacer/> and builds it again when a file changes |
| `make site-test` | checks the types, builds the site and tests it |
| `make site-deploy` | tests, builds and publishes it |

The site is a folder of files, `site/dist`, that any web server can hand out under any address. The build stops when a link leads nowhere.

## Where things are

| File | What it holds |
|---|---|
| `build.ts` | the list of pages |
| `src/text.ts` | every sentence of the start page, in both languages |
| `src/landing.ts`, `src/docs.ts`, `src/layout.ts` | the start page, the documents, and the frame around both |
| `src/style.css` | the whole look; the colors are those of the console |
| `src/client/` | the scripts of the pages: theme, film, switches, pictures, diagrams |
| `card.html` | the picture that is shown when somebody shares a link |
| `film/` | the recording of the film on the start page, see [film/README.md](film/README.md) |
| `public/` | the font with its licence, the film and the card that is shown when somebody shares a link |

The pictures of the console are those of the guide, from `docs/guide/images`. `frontend/scripts/ui-shots/regen.sh` takes them and the card again.

## Publishing

Publish from a clean checkout of `main`, after a release and whenever the guide or the site has changed: the server shows the state of the last `make site-deploy`. The command copies `site/dist` with `rsync` to `/www/changkun.de/tools/wallfacer` on the host that the SSH settings call `changkunde`; `SITE_HOST=…` names another. Pages that are no longer part of the site are deleted there.

Pictures, scripts and styles carry a hash of their content in their name, because the cache in front of the server and the browser keep them for hours. A page can come from that cache once after a change, and the next request brings the new one. The old page names the old files, so these stay on the server in the folder `a`. It can be deleted there at any time; the next `make site-deploy` fills it again.
