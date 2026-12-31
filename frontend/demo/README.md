# The demo of the website

The real console, in a page without a server. What the console asks is answered in the page itself: from a recording of the real server, and from a state that changes with what the visitor does. No request leaves the window, and a reload puts everything back.

| Command, in the repository's folder | What it does |
|---|---|
| `cd frontend && bun run demo` | shows the demo on <http://localhost:5174/> while it is edited |
| `make site-dev` | shows it as a part of the website, on <http://localhost:8480/tools/wallfacer/demo/> |
| `make site` | builds the website with the demo in `site/dist/demo/` |
| `make demo-test` | opens every page in a browser, plays every film in both languages and on a phone, uses the console on the start page, and measures what is loaded |
| `make demo-answers` | records the answers again, after the demo data or an answer of the server has changed |

## Films

The console plays short films of itself: the pointer goes to a button and presses it, a text is written letter by letter, and the console does what it does for a person. `ship` goes from a request to a release and has five parts. Each of the others shows one function. They are the files in `film/`:

| File | What it does |
|---|---|
| `films.ts` | the list of the films: where each begins, how many seconds each part takes, and what happens |
| `ship.ts`, `short.ts` | the films. What a person writes in them is there in both languages |
| `stage.ts` | what a film can do: wait, reach a control, press it, write, scroll something into view |
| `find.ts` | finds a control by its name in the console, as a screen reader would |
| `play.ts` | plays one, and tells the page around it how far it is |

A film finds its controls by the names in the language tables of the console. When one of them is gone, the film ends there and says which, and `make demo-test` fails. The page puts the films together in five cases. Their names and explanations are in `site/src/text.ts`, which lists the same films with as many parts.

## Speaking to it

The address says what it begins with: `?film=board` plays a film, `&held` loads it and waits until it is let go, and so long the agents stay at what they do, `?theme=light` or `dark`, and `?lang=en` or `zh`. Without a language it takes that of the browser. Without a film it is the console on the board, or on the page behind the `#`, as in `#/inbox`.

The start page of the website has it in a frame, see `site/src/client/demo.ts`. The two speak with `postMessage`, and only a page of the same origin that holds the frame is heard.

| Message | Who says it | What it means |
|---|---|---|
| `{ demo: 'ready' }` | the demo | it can be used |
| `{ demo: 'part', part: 0, seconds: 18 }` | the demo | a part of the film begins, and takes about so long |
| `{ demo: 'over' }` | the demo | the film has ended. `missed` names what it did not find |
| `{ demo: 'hold' }`, `{ demo: 'go' }` | the page | the film waits, or goes on |
| `{ demo: 'leave' }` | the page | the film ends, and the person has the console as it is then |
| `{ demo: 'theme', theme: 'dark' }` | the page | the colors change |

## Where things are

| File | What it does |
|---|---|
| `page.ts` | puts the storage of the page in place, chooses the language and loads the rest |
| `main.ts` | puts the stand-in in place, then starts the console with a history in memory |
| `transport.ts`, `storage.ts`, `media.ts`, `policy.ts` | replace `fetch`, `WebSocket`, `localStorage` and the addresses of pictures, and forbid the network |
| `server.ts`, `routes/`, `streams.ts` | answer a request or a stream: from the state, else from the recording, else with a refusal |
| `world.ts`, `work.ts`, `talk.ts`, `shippingState.ts` | the state, and what becomes of a task, a chat and a pull request |
| `agent.ts`, `stories/` | how an agent goes through its steps, and what it does for each task |
| `computer.ts` | who is signed in, which accounts are connected, and how many tasks may run at a time |
| `shell.ts`, `exampleApp.ts` | the terminal with a few commands, and the app of the example project for the preview |
| `WhiteboardPage.vue`, `AppPage.vue` | stand in for the two parts of the console that load another program: the drawing board and the frame of an app |
| `film/` | the films |
| `history.ts` | the views that were open before and after, which the window around the demo must not have in its own history |
| `artifacts.ts` | the source of the artifacts, from the folder of the demo data that also has the pages |
| `recording/`, `answers.ts`, `clock.ts` | the recording, and its times, which are counted from now |

## Working on it

- A page that asks for something nobody recorded says so in the console of the browser and in `window.__WALLFACER_DEMO__`, which the test reads. Add the page to `frontend/scripts/ui-shots/demo-pages.mjs` and record again.
- A route that changes something gets an entry in `routes/`. Everything else that would change something is refused by itself.
- The recording is published. `recording.test.ts` fails when it has something of the computer that made it.
