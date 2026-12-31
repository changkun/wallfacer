// The messages of a chat as the page shows them.
import type { AttachedFile, ChatChange, ChatMessage, ChatNews, NewSpec } from '../api/types';
import { fromServer } from '../i18n';
import { withCommentNames } from '../steps/events';
import { nothingYet, readTurn, type Turn } from './turn';

export interface Entry {
  key: string;
  /** A note is what the server says about the chat, such as that an answer was stopped. */
  who: 'person' | 'agent' | 'note';
  text: string;
  /** The comments on files that a person has sent with it, whose words are in the text. */
  comments: string[];
  files: AttachedFile[];
  at: string;
  /** The spec that the message is about, where it is another one than before. */
  spec: string;
  /** What the agent did, for an answer. */
  turn: Turn | null;
  /** The number of the change that came with the answer, or 0. */
  round: number;
  undone: boolean;
  /** The tasks that a command has made, for a note that says so. */
  tasks: string[];
  /** The specs that were made with it. */
  newSpecs: NewSpec[];
  /** What the agent wants done on the board. */
  changes: ChatChange[];
  /** The tasks that the next answer is about, for a note above one that nobody has asked for. */
  news: ChatNews[];
}

/** What the agent did for an answer, which never changes. Some megabytes can be read for it. */
const turns = new WeakMap<ChatMessage, Turn>();
function turnOf(m: ChatMessage): Turn {
  if (!turns.has(m)) turns.set(m, readAnswer(m));
  return turns.get(m)!;
}

function readAnswer(m: ChatMessage): Turn {
  const turn = m.events ? readTurn(m.events) : nothingYet();
  // What an answer that was stopped had said is among its steps already.
  const said = turn.answer || turn.failure || turn.steps.some((s) => s.kind === 'text');
  return said ? turn : { ...turn, answer: withCommentNames(m.content).trim() };
}

export function entriesOf(messages: ChatMessage[], undone: number[]): Entry[] {
  let spec = '';
  return messages.map((m, i) => {
    const who = m.role === 'user' ? 'person' : m.role === 'assistant' ? 'agent' : 'note';
    const about = who === 'person' ? m.focused_spec ?? '' : spec;
    const entry: Entry = {
      key: `${i}:${m.timestamp}`, who, text: [who === 'note' ? fromServer(m.content) : m.content, ...(m.comments ?? []).map((c) => c.words)].filter(Boolean).join('\n\n'),
      comments: (m.comments ?? []).map((c) => c.thread), files: m.files ?? [], at: m.timestamp,
      spec: about === spec || m.new_specs?.length ? '' : about,
      turn: who === 'agent' ? turnOf(m) : null,
      round: m.plan_round ?? 0,
      undone: undone.includes(m.plan_round ?? 0),
      tasks: m.tasks ?? [],
      newSpecs: m.new_specs ?? [],
      changes: m.changes ?? [],
      news: m.news ?? [],
    };
    spec = about;
    return entry;
  });
}

/** The last change that has not been taken back; only this one can be undone. */
export function lastChange(entries: Entry[]): number {
  return Math.max(0, ...entries.filter((e) => !e.undone).map((e) => e.round));
}
