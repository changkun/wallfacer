// What this browser keeps for the console, in its present form. What an earlier version has
// left is converted here, once, before anything reads it, so that nothing else knows the
// forms of before.
import { readKept, writeKept, type Kept } from './chat/kept';
import { getStored, removeStored, setStored, storedKeys } from './lib/storage';
import { defaultLayout, serialize } from './terminal/layout';
import { DOCK_LAYOUT_KEY } from './terminal/types';

/** Names the form of what is kept. */
const FORMAT_KEY = 'wallfacer-format';
const FORMAT = '5';

const CHAT = 'wallfacer-chat:';
const PANEL_HEIGHT = 'wallfacer-panel-height';
const PLAN_LAYOUT = 'wallfacer-plan-view';
const PLAN_FILTER = 'wallfacer-spec-filter';
const PLAN = 'wallfacer-display:plan';
const BOARD = 'wallfacer-display:board';
const DRAFT = 'wallfacer-whiteboard-draft:';
const TEXT_TOOLS = 'wallfacer-text-tools';

/** Messages waited in the browser before the server had them; `at` is when one was sent. */
type EarlierKept = Kept & { waiting?: { text: string; at: number }[] };

/** Puts the messages that were not sent in front of the text that is being written. */
function takeBackWaiting(chat: string) {
  const { waiting = [], ...kept } = readKept(chat) as EarlierKept;
  if (!waiting.length) return;
  const unsent = waiting.sort((a, b) => a.at - b.at).map((message) => message.text);
  writeKept(chat, { ...kept, text: [...unsent, kept.text].filter(Boolean).join('\n\n') });
}

/** The terminal had one place, whose height was kept alone. */
function takeOverHeight() {
  const height = Number(getStored(PANEL_HEIGHT));
  if (height && !getStored(DOCK_LAYOUT_KEY)) setStored(DOCK_LAYOUT_KEY, serialize({ ...defaultLayout(), sizes: { bottom: height } }));
  removeStored(PANEL_HEIGHT);
}

/**
 * A workspace had one drawing, and what was not saved of it was kept by the workspace. It is
 * the first of several now, and each keeps it by its address. The organization of a workspace
 * is not known here: of a team's, what was not saved is not found again.
 */
function nameDrafts() {
  for (const key of storedKeys(DRAFT)) {
    const [workspace, window] = key.slice(DRAFT.length).split(':');
    if (workspace.includes('/')) continue;
    setStored(`${DRAFT}/api/o/local/w/${workspace}/whiteboards/first:${window}`, getStored(key)!);
    removeStored(key);
  }
}

/** The plan kept its layout and which specs it lists apart. */
function joinChoicesOfPlan() {
  const [layout, status] = [getStored(PLAN_LAYOUT), getStored(PLAN_FILTER)];
  const chosen = {
    ...(layout === 'map' && { layout }),
    ...(status && status !== 'all' && { status: status === 'incomplete' ? 'open' : status }),
  };
  if (Object.keys(chosen).length) setStored(PLAN, JSON.stringify(chosen));
  removeStored(PLAN_LAYOUT);
  removeStored(PLAN_FILTER);
}

/**
 * The board had rows across its columns, which are its lanes now. Their columns are the states, so
 * where the states were the rows, the lanes are what the columns were. Of the parts of a card that
 * could be chosen, the text makes a card a large one.
 */
function arrangeBoard() {
  let kept: { layout?: unknown; group?: unknown; rows?: unknown; shown?: unknown };
  try { kept = Object(JSON.parse(getStored(BOARD) ?? '{}')); } catch { return; }
  const { rows, shown, ...others } = kept;
  const lanes = rows === 'status' ? others.group : rows;
  const chosen = {
    ...others,
    ...(others.layout !== 'list' && ['project', 'person', 'tag', 'model'].some((by) => by === lanes) && { layout: 'lanes', lanes }),
    ...(Array.isArray(shown) && shown.includes('text') && { cards: 'large' }),
  };
  if (rows || shown) setStored(BOARD, JSON.stringify(chosen));
}

/** One choice for the tools of a text was for every field. Only a note has them from the beginning, so it is for notes. */
function keepToolsOfNotes() {
  const chosen = getStored(TEXT_TOOLS);
  if (chosen) setStored(`${TEXT_TOOLS}-note`, chosen);
  removeStored(TEXT_TOOLS);
  removeStored(`${TEXT_TOOLS}-quiet`);
}

export function convertKept() {
  if (getStored(FORMAT_KEY) === FORMAT) return;
  for (const key of storedKeys(CHAT)) takeBackWaiting(key.slice(CHAT.length));
  takeOverHeight();
  joinChoicesOfPlan();
  arrangeBoard();
  nameDrafts();
  keepToolsOfNotes();
  setStored(FORMAT_KEY, FORMAT);
}
