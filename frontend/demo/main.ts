// Starts the console with a stand-in for its server. Everything that the console finds in the
// window is put in place before any part of the console is loaded.
import { createMemoryHistory } from 'vue-router';
import { recorded } from './answers';
import { hold } from './policy';
import { replaceMedia } from './media';
import { serverOf } from './server';
import { replaceStorage } from './storage';
import { answered, BEGINS, isStory, script, SIGN_OUT } from './stories';
import { Talk } from './talk';
import { fetchFrom, socketFrom } from './transport';
import { hear, isTheme, tell } from './wayIn';
import { Board } from './work';
import { World } from './world';

const asked = new URLSearchParams(location.search);
const [story, theme] = [asked.get('story'), asked.get('theme')];
const begins = isStory(story) ? BEGINS[story] : { at: '/board', kept: {} };
/** A task has been worked on since before the demo was opened, and its agent ends once somebody has had a look. */
const ENDS_MS = 45_000;

// No await stands outside a function: the console shares files with this one, and would wait for it.
async function open() {
  hold();
  replaceStorage();
  replaceMedia();
  if (isTheme(theme)) localStorage.setItem('wallfacer-theme', theme);
  for (const [key, value] of Object.entries(begins.kept ?? {})) localStorage.setItem(key, typeof value === 'string' ? value : JSON.stringify(value));

  const world = await World.open();
  const board = new Board(world, script);
  const server = serverOf({ world, board, talk: new Talk(world, answered) });
  window.fetch = fetchFrom(server, window.fetch.bind(window));
  window.WebSocket = socketFrom(server) as unknown as typeof WebSocket;
  const config = (await recorded('/api/config'))?.json as { version?: string } | undefined;
  window.__WALLFACER__ = { serverApiKey: '', version: config?.version ?? '' };

  // A link that is opened in a tab of its own has its page behind the #.
  const history = createMemoryHistory('#');
  history.replace(location.hash.startsWith('#/') ? location.hash.slice(1) : begins.at);
  hear();
  const { start } = await import('../src/main');
  await start(history);
  tell({ demo: 'ready', story: isStory(story) ? story : null });
  setTimeout(() => { void board.finish(SIGN_OUT); }, ENDS_MS);
}

void open();
