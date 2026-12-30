// The four stories, and which work belongs to a task.
import type { Task } from '../../src/api/types.gen';
import type { Work } from '../agent';
import { answer, QUESTION, workFor } from './ask';
import { byTag, importing, month, signInOnPage, signOut } from './backlog';
import { inChat, onMessage, onTask } from './prepared';
import { COMMENT, EXPORTED, exportWeek } from './review';
import { runningEntry } from './running';

/** The tasks of the demo data for which work is written down, by the beginning of their IDs. */
const CSV = '44444444-4444-4444-8444-444444444444';
const RUNNING = '99999999-9999-4999-8999-999999999999';
export const SIGN_OUT = '33333333-3333-4333-8333-333333333333';
const WORK: Record<string, Work> = {
  '33333333': signOut, '55555555': byTag, '66666666': signInOnPage, '77777777': month, '88888888': importing,
};

export function script(task: Task, said: string): Work {
  // These two wait with open problems, so whatever is said to their agents has them repaired.
  if (task.id === CSV && !task.result?.startsWith(EXPORTED)) return exportWeek(said);
  if (task.id === RUNNING && task.result !== runningEntry.answer) return runningEntry;
  const written = WORK[task.id.slice(0, 8)] ?? workFor(task.title);
  // It is the work of one turn, also after one that has failed or was stopped. A message begins another.
  if (written && !said && task.result !== written.answer) return written;
  return said || task.turns ? onMessage(said) : onTask(task.prompt);
}

export const answered = (message: string): Work => (message.trim() === QUESTION ? answer : inChat(message));

export const STORIES = ['ask', 'review', 'automate', 'release'] as const;
export type Story = typeof STORIES[number];
export const isStory = (name: unknown): name is Story => STORIES.includes(name as Story);

const LINE = '| `tally export` | Prints the hours of this week as CSV. |';
/** A comment that is written and not sent yet, on the first line that the export has changed. */
const WRITTEN = {
  at: ['', 'docs/usage.md', 'new', 9, LINE].join('\n'), repository: '', path: 'docs/usage.md', line: 9, removed: false, code: LINE,
  text: COMMENT,
};

/** Where each story begins, and what is written there already. */
export const BEGINS: Record<Story, { at: string; kept?: Record<string, unknown> }> = {
  ask: { at: '/projects/first', kept: { 'wallfacer-chat-at-new': 'latere', 'wallfacer-chat:new:latere': { text: QUESTION } } },
  review: { at: `/board?task=${CSV}&tab=changes`, kept: { 'wallfacer-replies': { [CSV]: { text: '', files: [], comments: [WRITTEN], at: Date.now() } } } },
  automate: { at: '/board' },
  release: { at: '/shipping' },
};
