// A server with chats, and agents that answer when the test says so.
import type { AttachedFile, ChatCommand, ChatMessage, ChatSession, NewSpec, SpecNode, WaitingChatMessage } from '../src/api/types';
import { aKept } from './files';
import { press, Refusal, serve, settle, type Answers } from './page';
import { aTree } from './specs';

const encoder = new TextEncoder();
let clock = 0;

export function aChat(id: string, name = `Chat ${id}`, over: Partial<ChatSession> = {}): ChatSession {
  const at = new Date(Date.now() - 1000 * clock++).toISOString();
  return { id, name, created: at, updated: at, archived: false, mode: 'spec', ...over } as ChatSession;
}

export const said = (text: string, model?: string) => ({ kind: 'assistant', text, model });
export const used = (name: string, input: Record<string, unknown> = {}) => ({ kind: 'tool_start', tool: { name, input } });

export function message(role: string, content: string, over: Partial<ChatMessage> = {}): ChatMessage {
  return { role, content, timestamp: new Date().toISOString(), ...over } as ChatMessage;
}

/** The specs of a workspace with one folder. */
export const specTree = (...nodes: SpecNode[]) => aTree({ '/w/app': nodes });

const COMMANDS: ChatCommand[] = [
  { name: 'create', label: 'New spec', description: 'Write a new spec', usage: '/create <what>', on_spec: false, needs_text: true },
  { name: 'break-down', label: 'Break down', description: 'Divide the spec', usage: '/break-down', on_spec: true, needs_text: false },
  { name: 'explain', label: 'Explain project', description: 'Explain how the project works', usage: '/explain', on_spec: false, needs_text: false },
];

/** Attaches what the menu of the field has: "This note", or a spec by its name. */
export async function attach(what: string) {
  await press('Insert');
  if (what.startsWith('This ')) await press(what);
  else {
    await press('Spec…');
    await press(what);
  }
}

/** Answers can be replaced and added in `answers`, as for serve(). */
export function serveChats<Call extends string>(chats: ChatSession[], answers?: Answers<Call>) {
  const state = {
    chats, active: chats[0]?.id ?? '',
    /** Those in which an agent answers, the first asked first. */
    busy: [] as string[],
    messages: {} as Record<string, ChatMessage[]>,
    /** What waits, the first sent first. */
    waiting: [] as (WaitingChatMessage & { thread: string })[],
    /** Why the agent will not take a message when its turn comes. */
    refuse: {} as Record<string, string>,
    /** The spec that a message makes. */
    makes: {} as Record<string, NewSpec>,
  };
  /** The messages that the agents were given. */
  const asked: { thread: string; text: string }[] = [];
  let changes = 0;
  /** The list says of each message in a chat that something has happened there. */
  const touch = (id: string) => {
    const updated = new Date(Date.now() + ++changes).toISOString();
    state.chats = state.chats.map((c) => (c.id === id ? { ...c, updated } : c));
  };
  function give(thread: string, text: string, spec?: string, files?: AttachedFile[]) {
    state.busy.push(thread);
    written.set(thread, { output: [], readers: [] });
    asked.push({ thread, text });
    const made = state.makes[text];
    (state.messages[thread] ??= []).push(message('user', text, { focused_spec: made?.path ?? spec, files, ...(made && { new_specs: [made] }) }));
    touch(thread);
  }
  /** Gives each agent that is free the first message that waits in its chat. */
  function next() {
    const seen = new Set<string>(state.busy);
    for (const m of state.waiting) {
      const first = !seen.has(m.thread);
      seen.add(m.thread);
      if (!first || m.refused) continue;
      if (state.refuse[m.text]) { m.refused = state.refuse[m.text]; continue; }
      state.waiting = state.waiting.filter((w) => w !== m);
      give(m.thread, m.text, m.focused_spec, m.files);
    }
  }
  const listed = () => state.chats.map((c) => {
    const waiting = state.waiting.filter((m) => m.thread === c.id).map((m) => ({ ...m }));
    return waiting.length ? { ...c, waiting } : c;
  });
  let sent = 0;
  /** What each agent has printed, and who reads it. */
  const written = new Map<string, { output: string[]; readers: ReadableStreamDefaultController<Uint8Array>[] }>();
  function answerOf(chat: string) {
    if (!written.has(chat)) written.set(chat, { output: [], readers: [] });
    return written.get(chat)!;
  }
  async function printIn(chat: string, ...frames: unknown[]) {
    const lines = frames.map((f) => `${JSON.stringify(f)}\n`);
    const { output, readers } = answerOf(chat);
    output.push(...lines);
    for (const r of readers) for (const line of lines) r.enqueue(encoder.encode(line));
    await settle();
  }
  const of = (url: URL) => url.searchParams.get('thread')!;

  const usual = {
    'GET /agent/sessions': () => ({ threads: listed(), active_id: state.active, busy_thread_ids: [...state.busy] }),
    'POST /agent/sessions': (body: { name?: string; focused_task?: string }) => {
      const id = `made${state.chats.length}`;
      const chat = aChat(id, body.name ?? `Chat ${state.chats.length + 1}`, {
        updated: new Date().toISOString(), ...(body.focused_task && { mode: 'task', task_id: body.focused_task }),
      } as Partial<ChatSession>);
      state.chats = [...state.chats, chat];
      return chat;
    },
    'GET /agent/messages': (_: unknown, url: URL) => {
      const all = state.messages[of(url)] ?? [];
      return all.slice(Math.max(0, all.findIndex((m) => m.timestamp === url.searchParams.get('from'))));
    },
    'POST /agent/messages': (body: { thread: string; message: string; model?: string; focused_spec?: string; files?: string[] }) => {
      const files = body.files?.map((id) => aKept(id, `${id}.txt`));
      if (state.busy.includes(body.thread) || state.waiting.some((m) => m.thread === body.thread)) {
        const { thread, message: text, model, focused_spec } = body;
        state.waiting = [...state.waiting, { id: `w${++sent}`, thread, text, files, model, focused_spec, sent: new Date().toISOString() } as typeof state.waiting[0]];
        return { status: 'waits' as const };
      }
      give(body.thread, body.message, body.focused_spec, files);
      return { status: 'accepted' as const };
    },
    'GET /agent/messages/stream': (_: unknown, url: URL) => {
      if (!state.busy.includes(of(url))) return new Response(null, { status: 204 });
      const { output, readers } = answerOf(of(url));
      return new Response(new ReadableStream<Uint8Array>({
        start(c) {
          readers.push(c);
          for (const line of output) c.enqueue(encoder.encode(line));
        },
      }));
    },
    'GET /agent/commands': COMMANDS,
    'GET /agent/starts': [{ command: COMMANDS[2] }, { command: COMMANDS[0] }],
    'GET /tasks': [],
    'GET /files': { files: ['app/token.go', 'app/rail.go'] },
    'GET /specs/tree': specTree(),
    'PATCH /agent/sessions/{id}': (body: { name?: string; state?: string }, url: URL) => {
      const id = url.pathname.split('/').at(-1);
      state.chats = state.chats.map((c) => (c.id !== id ? c : {
        ...c, ...(body.name && { name: body.name }), ...(body.state && body.state !== 'active' && { archived: body.state === 'archived' }),
      }));
      return state.chats.find((c) => c.id === id)!;
    },
    'DELETE /agent/sessions/{id}/messages/{message}': (_: unknown, url: URL) => {
      const item = url.pathname.split('/').at(-1);
      if (!state.waiting.some((m) => m.id === item)) return new Refusal(409, 'This message was already sent or deleted.', 'chat_message_gone');
      state.waiting = state.waiting.filter((m) => m.id !== item);
      next();
      return { status: 'taken_back' as const };
    },
  };
  const server = serve(usual, answers);

  return {
    ...server, state, asked, touch,
    /** A question and its answer that this page has not followed, as from a phone. */
    elsewhere(chat: string, question: string, answer: string) {
      (state.messages[chat] ??= []).push(message('user', question), message('assistant', answer));
      touch(chat);
    },
    /** The messages that were sent, with their chats. */
    posted: () => server.sent('POST /agent/messages') as { thread: string; message: string; model?: string; focused_spec?: string; focused_task?: string; files?: string[] }[],
    /** The agent of a chat writes. Without a name it is the one that was asked first. */
    async print(...frames: unknown[]) { await printIn(state.busy[0], ...frames); },
    printIn,
    /** An agent is done; its answer is stored, and the next message that waits in the chat is given to it. */
    async finish(text = 'Done.', over: Partial<ChatMessage> = {}, chat = state.busy[0]) {
      if (text) {
        state.messages[chat].push(message('assistant', text, over));
        touch(chat);
      }
      state.busy = state.busy.filter((id) => id !== chat);
      const { readers } = answerOf(chat);
      written.delete(chat);
      next();
      for (const r of readers) r.close();
      await settle();
    },
  };
}
