// A server with chats and an agent that answers when the test says so.
import type { AttachedFile, ChatCommand, ChatMessage, ChatSession, WaitingChatMessage } from '../src/api/types';
import { aKept } from './files';
import { Refusal, serve, settle } from './page';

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

export const aSpec = (path: string, title: string) => ({ path, spec: { title }, children: [], is_leaf: true, depth: 0 });

/** The specs of a workspace with one folder. */
export const specTree = (...nodes: ReturnType<typeof aSpec>[]) => (
  { nodes, progress: {}, index: null, groups: [{ workspace: '/w/app', label: 'app', nodes, progress: {}, index: null }] });

const COMMANDS: ChatCommand[] = [
  { name: 'create', label: 'Draft a spec', description: 'Write a new spec', usage: '/create <what>', on_spec: false, needs_text: true },
  { name: 'break-down', label: 'Break it down', description: 'Divide the spec', usage: '/break-down', on_spec: true, needs_text: false },
  { name: 'explain', label: 'Explain this project', description: 'Explain how the project works', usage: '/explain', on_spec: false, needs_text: false },
];

/** Answers can be replaced and added in `answers`, as for serve(). */
export function serveChats(chats: ChatSession[], answers: Record<string, unknown> = {}) {
  const state = {
    chats, active: chats[0]?.id ?? '', busy: '',
    messages: {} as Record<string, ChatMessage[]>,
    /** What waits, the first sent first. */
    waiting: [] as (WaitingChatMessage & { thread: string })[],
    /** Why the agent will not take a message when its turn comes. */
    refuse: {} as Record<string, string>,
  };
  /** The messages that the agent was given. */
  const asked: { thread: string; text: string }[] = [];
  let changes = 0;
  /** The list says of each message in a chat that something has happened there. */
  const touch = (id: string) => {
    const updated = new Date(Date.now() + ++changes).toISOString();
    state.chats = state.chats.map((c) => (c.id === id ? { ...c, updated } : c));
  };
  function give(thread: string, text: string, spec?: string, files?: AttachedFile[]) {
    state.busy = thread;
    output = [];
    asked.push({ thread, text });
    (state.messages[thread] ??= []).push(message('user', text, { focused_spec: spec, files }));
    touch(thread);
  }
  function next() {
    const seen = new Set<string>();
    for (const m of state.waiting) {
      const first = !seen.has(m.thread);
      seen.add(m.thread);
      if (!first || m.refused) continue;
      if (state.refuse[m.text]) { m.refused = state.refuse[m.text]; continue; }
      state.waiting = state.waiting.filter((w) => w !== m);
      give(m.thread, m.text, m.focused_spec, m.files);
      return;
    }
  }
  const listed = () => state.chats.map((c) => {
    const waiting = state.waiting.filter((m) => m.thread === c.id).map((m) => ({ ...m }));
    return waiting.length ? { ...c, waiting } : c;
  });
  let sent = 0;
  let output: string[] = [];
  let readers: ReadableStreamDefaultController<Uint8Array>[] = [];
  const of = (url: URL) => url.searchParams.get('thread')!;

  const list: Record<string, unknown> = {
    'GET /agent/sessions': () => ({ threads: state.chats.length ? listed() : null, active_id: state.active, busy_thread_id: state.busy }),
    'POST /agent/sessions': (body: { name?: string; focused_task?: string }) => {
      const id = `made${state.chats.length}`;
      const chat = aChat(id, body.name ?? `Chat ${state.chats.length + 1}`, {
        updated: new Date().toISOString(), ...(body.focused_task && { mode: 'task', task_id: body.focused_task }),
      } as Partial<ChatSession>);
      state.chats = [...state.chats, chat];
      return chat;
    },
    'GET /agent/messages': (_: unknown, url: URL) => {
      const all = state.messages[of(url)] ?? null;
      return all && all.slice(Math.max(0, all.findIndex((m) => m.timestamp === url.searchParams.get('from'))));
    },
    'POST /agent/messages': (body: { thread: string; message: string; model?: string; focused_spec?: string; files?: string[] }) => {
      const files = body.files?.map((id) => aKept(id, `${id}.txt`));
      if (state.busy || state.waiting.some((m) => m.thread === body.thread)) {
        const { thread, message: text, model, focused_spec } = body;
        state.waiting = [...state.waiting, { id: `w${++sent}`, thread, text, files, model, focused_spec, sent: new Date().toISOString() } as typeof state.waiting[0]];
        return { status: 'waits' };
      }
      give(body.thread, body.message, body.focused_spec, files);
      return { status: 'accepted' };
    },
    'GET /agent/messages/stream': (_: unknown, url: URL) => {
      if (state.busy !== of(url)) return new Response(null, { status: 204 });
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
  };
  const patch = (id: string) => (body: { name?: string; state?: string }) => {
    state.chats = state.chats.map((c) => (c.id !== id ? c : {
      ...c, ...(body.name && { name: body.name }), ...(body.state && body.state !== 'active' && { archived: body.state === 'archived' }),
    }));
    return state.chats.find((c) => c.id === id);
  };
  const takeBack = (item: string) => () => {
    if (!state.waiting.some((m) => m.id === item)) return new Refusal(409, 'The agent has this message already, or it was taken back.', 'chat_message_gone');
    state.waiting = state.waiting.filter((m) => m.id !== item);
    if (!state.busy) next();
    return { status: 'taken_back' };
  };
  const PATCH = 'PATCH /agent/sessions/';
  const WAITING = /^DELETE \/agent\/sessions\/[^/]+\/messages\/(.+)$/;
  const server = serve(new Proxy(Object.assign(list, answers), {
    has: (all, call: string) => call in all || call.startsWith(PATCH) || WAITING.test(call),
    get: (all, call: string) => all[call] ?? (WAITING.test(call) ? takeBack(WAITING.exec(call)![1]) : patch(call.slice(PATCH.length))),
  }));

  return {
    ...server, state, asked, touch,
    /** A question and its answer that this page has not followed, as from a phone. */
    elsewhere(chat: string, question: string, answer: string) {
      (state.messages[chat] ??= []).push(message('user', question), message('assistant', answer));
      touch(chat);
    },
    /** The messages that were sent, with their chats. */
    posted: () => server.sent('POST /agent/messages') as { thread: string; message: string; model?: string; focused_spec?: string; focused_task?: string; files?: string[] }[],
    async print(...frames: unknown[]) {
      const lines = frames.map((f) => `${JSON.stringify(f)}\n`);
      output.push(...lines);
      for (const r of readers) for (const line of lines) r.enqueue(encoder.encode(line));
      await settle();
    },
    /** The agent is done; its answer is stored, and the next message that waits is given to it. */
    async finish(text = 'Done.', over: Partial<ChatMessage> = {}) {
      const chat = state.busy;
      if (text) {
        state.messages[chat].push(message('assistant', text, over));
        touch(chat);
      }
      state.busy = '';
      next();
      const open = readers;
      readers = [];
      for (const r of open) r.close();
      await settle();
    },
  };
}
