// Starts the console with a stand-in for its server. Everything that the console finds in the
// window is put in place before the console is loaded. The language and the storage are there, see page.ts.
import { createMemoryHistory } from 'vue-router';
import { plainPath } from './address';
import { recorded } from './answers';
import { hold } from './policy';
import { filmOf } from './film/films';
import { play } from './film/play';
import { keepScrollInside } from './film/still';
import { replaceMedia } from './media';
import { serverOf } from './server';
import { ShellSocket } from './shell';
import { answered, script, SIGN_OUT } from './stories';
import { beginWork } from './stories/atWork';
import { Talk } from './talk';
import { fetchFrom, socketFrom } from './transport';
import { hear, isTheme, tell } from './wayIn';
import { Board } from './work';
import { World } from './world';

const asked = new URLSearchParams(location.search);
const theme = asked.get('theme');
const film = filmOf(asked.get('film'));
/** A task has been worked on since before the demo was opened, and its agent ends once somebody has had a look. */
const ENDS_MS = 45_000;

// No await stands outside a function: the console shares files with this one, and would wait for it.
async function open() {
  hold();
  replaceMedia();
  keepScrollInside();
  if (isTheme(theme)) localStorage.setItem('wallfacer-theme', theme);

  const world = await World.open();
  const board = new Board(world, script);
  beginWork(world, board);
  const server = serverOf({ world, board, talk: new Talk(world, answered) });
  window.fetch = fetchFrom(server, window.fetch.bind(window));
  const [Live, isShell] = [socketFrom(server), (address: string) => plainPath(new URL(address).pathname) === '/terminal/ws'];
  window.WebSocket = new Proxy(Live, { construct: (_, [address]: [string]) => (isShell(address) ? new ShellSocket() : new Live(address)) }) as unknown as typeof WebSocket;
  const config = (await recorded('/api/config'))?.json as { version?: string } | undefined;
  window.__WALLFACER__ = { serverApiKey: '', version: config?.version ?? '' };

  // A link that is opened in a tab of its own has its page behind the #.
  const history = createMemoryHistory('#');
  history.replace(location.hash.startsWith('#/') ? location.hash.slice(1) : film?.at ?? '/board');
  const { start } = await import('../src/main');
  await start(history);
  tell({ demo: 'ready' });
  hear(film && play(film, asked.has('held')));
  setTimeout(() => { void board.finish(SIGN_OUT); }, ENDS_MS);
}

void open();
