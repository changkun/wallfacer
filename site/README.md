# The website

This folder makes <https://changkun.de/tools/wallfacer/>: the start page, the guide from `docs/guide` and the changelog, in English and Chinese, and the technical reference from `docs/internals`, in English.

| Command, in the repository's folder | What it does |
|---|---|
| `make site-dev` | shows the site on <http://localhost:8480/tools/wallfacer/> and builds it again when a file changes |
| `make site-test` | checks the types, builds the site and tests it |
| `make site-deploy` | has GitHub test, build and publish the site of the newest release, or of `SITE_REF=…` |

The start page shows the console at work: it plays short films of itself, one after the other, and whoever presses the window can use it. It runs without a server, in `site/dist/demo/`, and is built from `frontend/`, see [frontend/demo/README.md](../frontend/demo/README.md).

The site is a folder of files, `site/dist`, that any web server can hand out under any address. The build stops when a link leads nowhere.

## Where things are

| File | What it holds |
|---|---|
| `build.ts` | the list of pages |
| `src/text.ts` | every sentence of the start page and of the frame around the documents, in both languages |
| `src/landing.ts`, `src/docs.ts`, `src/layout.ts` | the start page, the documents, and the frame around both |
| `src/style.css` | the look. The colors come from the console: the build puts `tokens.css` and `syntax.css` of `frontend/src/styles` before this file |
| `src/client/` | the scripts of the pages: theme, the window with the console, switches, pictures, diagrams |
| `card.html` | the picture that is shown when somebody shares a link |
| `public/` | the font with its licence, the pictures of the window until the console is loaded, and the card that is shown when somebody shares a link |

The pictures of the console are those of the guide, from `docs/guide/images` and `docs/guide/zh/images`. `frontend/scripts/ui-shots/regen.sh` takes them, those of the window and the card again.

`test/languages.test.ts` compares the Chinese guide and changelog with the English ones, see [docs/internals/languages.md](../docs/internals/languages.md).

## Publishing

Every release publishes the site of its commit, so the guide describes what people can install. `.github/workflows/website.yml` does it: it tests and builds the site, copies `site/dist` with `rsync` to the server, and waits until the new pages arrive from <https://changkun.de/tools/wallfacer/>. Pages that are no longer part of the site are deleted there.

There are two ways to publish at another time. Neither needs access to the server, so a session of Claude in the cloud can do it too.

- `make site-deploy` publishes the newest release again, and `make site-deploy SITE_REF=origin/main` what is on `main`. The command moves the branch `website` to that commit, and a push to this branch starts the workflow. The commit must have the workflow, so releases up to v0.8.0 cannot be published in this way. What is on `main` can describe functions that no release has yet.
- **Run workflow**, on the page of the workflow at GitHub, takes a tag, a branch or a commit. With **dry-run** it only lists what would change.

The workflow signs in to the server as the user `wallfacer-site`, who can write to `/www/changkun.de/tools/wallfacer` and to no other folder of the server's websites, and whose key can only start `rsync` in that folder. The key (`SITE_KEY`), the address (`SITE_HOST`, as `user@host`) and the public keys of the server (`SITE_HOST_KEYS`) are secrets of the environment `website` at GitHub. Only `main`, `website` and the tags of releases can use it.

Pictures, scripts and styles carry a hash of their content in their name, because the cache in front of the server and the browser keep them for hours. A page can come from that cache once after a change, and the next request brings the new one. The old page names the old files, so these stay on the server in the folders `a` and `demo/a`. They can be deleted there at any time; the next time the site is published fills them again.
