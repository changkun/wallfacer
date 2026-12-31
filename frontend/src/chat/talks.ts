// What the page knows of each chat beside its place in the list: its messages,
// the answer that is being written, and what the browser keeps of it.
import { effectScope, markRaw, onScopeDispose, reactive, shallowReactive } from 'vue';
import type { AttachedFile, ChatChange, ChatMessage } from '../api/types';
import { call } from '../stores/call';
import { useResource, type Resource } from '../ui/resource';
import { titleFrom } from './chatList';
import { useCommands } from './commands';
import { nothingKept, onKeptElsewhere, readKept, writeKept, type Kept } from './kept';
import type { Turn } from './turn';

/** The chat that begins with the next message. The server knows nothing of it yet. */
export const NEW = 'new';
/** The one that will be about the prompt of a task. */
export const newAbout = (task: string) => `task:${task}`;
export const isNew = (key: string) => key === NEW || key.startsWith('task:');
/** The task that a new chat will be about, or ''. */
export const taskOfNew = (key: string) => (key.startsWith('task:') ? key.slice(5) : '');

/** What has the files of a chat, for filesOf. */
export const chatFiles = (id: string) => `/agent/sessions/${encodeURIComponent(id)}`;

export interface Message {
  text: string;
  /** What goes with it. One without a text has some. */
  files?: AttachedFile[];
  /** '' leaves it to the settings. */
  model: string;
  /** The spec it is about, or ''. */
  spec: string;
}

/** The answer that is being written. */
export interface Answer {
  turn: Turn;
  since: number;
  /** How many messages there are up to the one it answers; 0 while that is not known. */
  asked: number;
}

export interface Talk {
  history: Resource<ChatMessage[]>;
  /** The message that was just sent, until it is in the history. */
  sent: Message | null;
  answer: Answer | null;
  /** An answer has come that nobody has seen. */
  unread: boolean;
  stopping: boolean;
  /** Whether something has happened in the chat since its messages were asked for. */
  isBehind: () => boolean;
}

/**
 * What a chat has after the server was asked for its messages from the last known one on. The
 * answer begins with that one. When the chat was emptied meanwhile it has all there are, and
 * begins with one that is not known.
 */
function joined(have: ChatMessage[], got: ChatMessage[]): ChatMessage[] {
  const at = have.findIndex((m) => m.timestamp === got[0]?.timestamp);
  return at < 0 ? got : [...have.slice(0, at), ...got];
}

/**
 * project is the one that a new chat would be in. changed says when something last happened in a
 * chat, as the list has it, or ''.
 */
export function useTalks(workspace: () => string, project: () => string, changed: (key: string) => string) {
  const talks = shallowReactive(new Map<string, Talk>());
  const keptOf = reactive(new Map<string, Kept>());
  const scope = effectScope(true);
  onScopeDispose(() => scope.stop());

  /** The chat; its messages are loaded when it is asked for the first time. */
  function talk(key: string): Talk {
    if (!talks.has(key)) {
      let loaded = '';
      const history = scope.run(() => useResource(async (signal, have: ChatMessage[] = []) => {
        if (isNew(key)) return [];
        // Read before the messages are, so that one that comes meanwhile counts as new.
        const now = changed(key);
        const messages = await call('GET /agent/messages', { query: { thread: key, from: have.at(-1)?.timestamp }, signal });
        loaded = now;
        return joined(have, messages);
      }))!;
      const isBehind = () => !!changed(key) && changed(key) !== loaded;
      talks.set(key, reactive({ history: markRaw(history), sent: null, answer: null, unread: false, stopping: false, isBehind }) as Talk);
    }
    return talks.get(key)!;
  }

  /**
   * What is written in a chat is kept under. Each project has its own new chat, so whoever still
   * needs that of now after a request asks for its name before.
   */
  const nameIn = (key: string) => (key === NEW ? ['new', workspace(), project()].filter(Boolean).join(':') : key);
  function kept(key: string): Kept {
    const name = nameIn(key);
    if (!keptOf.has(name)) keptOf.set(name, readKept(name));
    return keptOf.get(name)!;
  }
  function keep(key: string, change: Partial<Kept>) {
    writeKept(nameIn(key), Object.assign(kept(key), change));
  }
  /** Names the chat after its first message, or a file of that, until the server has a name. */
  function title(key: string, { text, files }: Message) {
    if (!kept(key).title) keep(key, { title: titleFrom(useCommands().said(text) || (files?.[0]?.name ?? '')) });
  }

  onScopeDispose(onKeptElsewhere((name) => {
    const mine = keptOf.get(name);
    // What is not sent is left alone: somebody may be typing it here.
    if (mine) Object.assign(mine, readKept(name), { text: mine.text, files: mine.files, writtenFor: mine.writtenFor });
  }));

  /** Empties a chat whose messages the server has deleted. */
  function forget(id: string) {
    keep(id, nothingKept());
    const known = talks.get(id);
    if (!known) return;
    Object.assign(known, { sent: null, answer: null, unread: false });
    known.history.data.value = [];
  }

  /** Shows what became of a change that the agent of a chat has written. */
  function settle(key: string, change: ChatChange) {
    const history = talks.get(key)?.history.data;
    if (!history?.value) return;
    for (const m of history.value) if (m.changes) m.changes = m.changes.map((c) => (c.id === change.id ? { ...c, state: change.state, task: change.task } : c));
    history.value = [...history.value];
  }

  /** Whether the chat still belongs to the open workspace. */
  const holds = (key: string, mine: Talk) => talks.get(key) === mine;
  const known = (key: string) => talks.get(key);

  function reset() {
    talks.clear();
    keptOf.clear();
  }

  return { talk, known, holds, nameIn, kept, keep, title, settle, forget, reset };
}

export type Talks = ReturnType<typeof useTalks>;
