// A server with chats and an agent that answers when the test says so.
import type { ChatMessage, ChatSession } from '../src/api/types';
import { Refusal, serve, settle } from './page';

const encoder = new TextEncoder();
let clock = 0;

export function aChat(id: string, name = `Chat ${id}`, over: Partial<ChatSession> = {}): ChatSession {
  const at = new Date(Date.now() - 1000 * clock++).toISOString();
  return { id, name, created: at, updated: at, archived: false, mode: 'spec', ...over } as ChatSession;
}

export const said = (text: string) => ({ type: 'assistant', message: { content: [{ type: 'text', text }] } });
export const used = (name: string, input: Record<string, unknown> = {}) => ({ type: 'assistant', message: { content: [{ type: 'tool_use', name, input }] } });

export function message(role: string, content: string, over: Partial<ChatMessage> = {}): ChatMessage {
  return { role, content, timestamp: new Date().toISOString(), ...over } as ChatMessage;
}

export const aSpec = (path: string, title: string) => ({ path, spec: { title }, children: [], is_leaf: true, depth: 0 });

/** The specs of a workspace with one folder. */
export const specTree = (...nodes: ReturnType<typeof aSpec>[]) => (
  { nodes, progress: {}, index: null, groups: [{ workspace: '/w/app', label: 'app', nodes, progress: {}, index: null }] });

/** Answers can be replaced and added in `answers`, as for serve(). */
export function serveChats(chats: ChatSession[], answers: Record<string, unknown> = {}) {
  const state = {
    chats, active: chats[0]?.id ?? '', busy: '',
    messages: {} as Record<string, ChatMessage[]>,
  };
  let output: string[] = [];
  let readers: ReadableStreamDefaultController<Uint8Array>[] = [];
  const of = (url: URL) => url.searchParams.get('thread')!;

  const list: Record<string, unknown> = {
    'GET /api/agent/sessions': () => ({ threads: state.chats.length ? state.chats : null, active_id: state.active, busy_thread_id: state.busy }),
    'POST /api/agent/sessions': (body: { name?: string; focused_task?: string }) => {
      const id = `made${state.chats.length}`;
      const chat = aChat(id, body.name ?? `Chat ${state.chats.length + 1}`, {
        updated: new Date().toISOString(), ...(body.focused_task && { mode: 'task', task_id: body.focused_task }),
      } as Partial<ChatSession>);
      state.chats = [...state.chats, chat];
      return chat;
    },
    'GET /api/agent/messages': (_: unknown, url: URL) => state.messages[of(url)] ?? null,
    'POST /api/agent/messages': (body: { thread: string; message: string; focused_spec?: string }) => {
      if (state.busy) return new Refusal(409, 'The agent is answering in another chat.', 'chat_busy', { thread_id: state.busy });
      state.busy = body.thread;
      output = [];
      (state.messages[body.thread] ??= []).push(message('user', body.message, { focused_spec: body.focused_spec }));
      return { status: 'accepted' };
    },
    'GET /api/agent/messages/stream': (_: unknown, url: URL) => {
      if (state.busy !== of(url)) return new Response(null, { status: 204 });
      return new Response(new ReadableStream<Uint8Array>({
        start(c) {
          readers.push(c);
          for (const line of output) c.enqueue(encoder.encode(line));
        },
      }));
    },
    'GET /api/agent/commands': [
      { name: 'create', description: 'Write a new spec', usage: '/create <what>' },
      { name: 'break-down', description: 'Divide the spec', usage: '/break-down' },
    ],
    'GET /api/files': { files: ['app/token.go', 'app/rail.go'] },
    'GET /api/specs/tree': specTree(),
  };
  const patch = (id: string) => (body: { name?: string; state?: string }) => {
    state.chats = state.chats.map((c) => (c.id !== id ? c : {
      ...c, ...(body.name && { name: body.name }), ...(body.state && body.state !== 'active' && { archived: body.state === 'archived' }),
    }));
    return state.chats.find((c) => c.id === id);
  };
  const PATCH = 'PATCH /api/agent/sessions/';
  const server = serve(new Proxy(Object.assign(list, answers), {
    has: (all, call: string) => call in all || call.startsWith(PATCH),
    get: (all, call: string) => all[call] ?? patch(call.slice(PATCH.length)),
  }));

  return {
    ...server, state,
    /** The messages that were sent, with their chats. */
    posted: () => server.sent('POST /api/agent/messages') as { thread: string; message: string; harness?: string; focused_spec?: string; focused_task?: string }[],
    async print(...frames: unknown[]) {
      const lines = frames.map((f) => `${JSON.stringify(f)}\n`);
      output.push(...lines);
      for (const r of readers) for (const line of lines) r.enqueue(encoder.encode(line));
      await settle();
    },
    /** The agent is done; its answer is stored. */
    async finish(text = 'Done.', over: Partial<ChatMessage> = {}) {
      const chat = state.busy;
      if (text) state.messages[chat].push(message('assistant', text, over));
      state.busy = '';
      const open = readers;
      readers = [];
      for (const r of open) r.close();
      await settle();
    },
  };
}
