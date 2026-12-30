# The demo of the website

The real console, in a page without a server. What the console asks is answered in the page itself: from a recording of the real server, and from a state that changes with what the visitor does. No request leaves the window, and a reload puts everything back.

| Command, in the repository's folder | What it does |
|---|---|
| `cd frontend && bun run demo` | shows the demo on <http://localhost:5174/> while it is edited |
| `make site-dev` | shows it as a part of the website, on <http://localhost:8480/tools/wallfacer/demo/> |
| `make site` | builds the website with the demo in `site/dist/demo/` |
| `make demo-test` | opens every page in a browser, plays the stories, starts the demo on the start page, and measures what is loaded |
| `make demo-answers` | records the answers again, after the demo data or an answer of the server has changed |

## Speaking to it

The address says how it begins: `?story=ask`, `review`, `automate` or `release`, `?theme=light` or `dark`, and `?lang=en` or `zh`. Without a language it takes that of the browser. Without a story it begins on the board, or on the page behind the `#`, as in `#/inbox`. To begin again, load it again.

The start page of the website has it in a frame, see `site/src/client/demo.ts`, and gives it the language of the page. When it can be used, it says `{ demo: 'ready' }` with `postMessage`. It hears `{ demo: 'theme', theme: 'dark' }`, and only from a page of the same origin that holds the frame.

## Where things are

| File | What it does |
|---|---|
| `page.ts` | puts the storage of the page in place, chooses the language and loads the rest |
| `main.ts` | puts the stand-in in place, then starts the console with a history in memory |
| `transport.ts`, `storage.ts`, `media.ts`, `policy.ts` | replace `fetch`, `WebSocket`, `localStorage` and the addresses of pictures, and forbid the network |
| `server.ts`, `routes/`, `streams.ts` | answer a request or a stream: from the state, else from the recording, else with a refusal |
| `world.ts`, `work.ts`, `talk.ts`, `shippingState.ts` | the state, and what becomes of a task, a chat and a pull request |
| `agent.ts`, `stories/` | how an agent goes through its steps, and what it does for each task |
| `recording/`, `answers.ts`, `clock.ts` | the recording, and its times, which are counted from now |

## Working on it

- A page that asks for something nobody recorded says so in the console of the browser and in `window.__WALLFACER_DEMO__`, which the test reads. Add the page to `frontend/scripts/ui-shots/demo-pages.mjs` and record again.
- A route that changes something gets an entry in `routes/`. Everything else that would change something is refused by itself.
- The recording is published. `recording.test.ts` fails when it has something of the computer that made it.
