// Which work belongs to a task, and which answer to a message.
import type { Task } from '../../src/api/types.gen';
import type { Work } from '../agent';
import { answer, QUESTION, reworkFor, workFor } from './ask';
import { atWork } from './atWork';
import { byTag, importing, month, signInOnPage, signOut } from './backlog';
import { ofTheDrawing } from './drawing';
import { inChat, onMessage, onTask } from './prepared';
import { TODAY, today } from './today';
import { EXPORTED, exportWeek } from './review';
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
  const written = WORK[task.id.slice(0, 8)] ?? atWork(task.title) ?? workFor(task.title) ?? (task.prompt === TODAY ? today : undefined);
  // It is the work of one turn, also after one that has failed or was stopped. A message begins another.
  if (written && !said && task.result !== written.answer) return written;
  return reworkFor(task.title, said) ?? (said || task.turns ? onMessage(said) : onTask(task.prompt));
}

export const answered = (message: string): Work => {
  if (message.trim() === QUESTION) return answer;
  return message.includes('How the parts talk') ? ofTheDrawing : inChat(message);
};
