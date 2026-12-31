// Starts the console with a stand-in for its server. Everything that the console finds in the
// window is put in place before the console is loaded. The language and the storage are there, see page.ts.
import { plainPath } from './address';
import { recorded } from './answers';
import { historyFrom } from './history';
import { hold } from './policy';
import { filmOf } from './film/films';
import { play } from './film/play';
import { keepScrollInside } from './film/still';
import { replaceMedia } from './media';
import { serverOf } from './server';
import { ShellSocket } from './shell';
import { answered, script } from './stories';
import { beginWork } from './stories/atWork';
import { Talk } from './talk';
import { fetchFrom, socketFrom } from './transport';
import { hear, isTheme, tell } from './wayIn';
import { Board } from './work';
import { World } from './world';

const asked = new URLSearchParams(location.search);
const theme = asked.get('theme');
const film = filmOf(asked.get('film'));

// No await stands outside a function: the console shares files with this one, and would wait for it.
async function open() {
  hold();
  replaceMedia();
  keepScrollInside();
  if (isTheme(theme)) localStorage.setItem('wallfacer-theme', theme);

  const world = await World.open();
  const held = film && asked.has('held');
  let go = () => {};
  const board = new Board(world, script, held ? new Promise((resolve) => { go = resolve; }) : undefined);
  beginWork(world, board);
  const server = serverOf({ world, board, talk: new Talk(world, board, answered) });
  window.fetch = fetchFrom(server, window.fetch.bind(window));
  const [Live, isShell] = [socketFrom(server), (address: string) => plainPath(new URL(address).pathname) === '/terminal/ws'];
  window.WebSocket = new Proxy(Live, { construct: (_, [address]: [string]) => (isShell(address) ? new ShellSocket() : new Live(address)) }) as unknown as typeof WebSocket;
  const config = (await recorded('/api/config'))?.json as { version?: string } | undefined;
  window.__WALLFACER__ = { serverApiKey: '', version: config?.version ?? '' };

  // A link that is opened in a tab of its own has its page behind the #.
  const history = historyFrom(location.hash.startsWith('#/') ? location.hash.slice(1) : film?.at ?? '/board');
  const { start } = await import('../src/main');
  await start(history);
  tell({ demo: 'ready' });
  const playing = film && play(film, !!held);
  hear(playing && {
    hold: (on) => { playing.hold(on); if (!on) go(); },
    leave: () => { playing.leave(); go(); },
  });
}

void open();
