// What this browser keeps for the console, in its present form. What an earlier version has
// left is converted here, once, before anything reads it, so that nothing else knows the
// forms of before.
import { readKept, writeKept, type Kept } from './chat/kept';
import { getStored, removeStored, setStored, storedKeys } from './lib/storage';
import { defaultLayout, serialize } from './terminal/layout';
import { DOCK_LAYOUT_KEY } from './terminal/types';

/** Names the form of what is kept. */
const FORMAT_KEY = 'wallfacer-format';
const FORMAT = '1';

const CHAT = 'wallfacer-chat:';
const PANEL_HEIGHT = 'wallfacer-panel-height';
const SPEC_FILTER = 'wallfacer-spec-filter';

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

export function convertKept() {
  if (getStored(FORMAT_KEY) === FORMAT) return;
  for (const key of storedKeys(CHAT)) takeBackWaiting(key.slice(CHAT.length));
  takeOverHeight();
  if (getStored(SPEC_FILTER) === 'incomplete') setStored(SPEC_FILTER, 'open');
  setStored(FORMAT_KEY, FORMAT);
}
