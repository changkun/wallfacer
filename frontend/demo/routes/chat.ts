import type { ChatSession } from '../../src/api/types.gen';
import { make } from '../changes';
import type { Table } from './table';

/** A chat as it is now, because the console keeps what it is given. */
const copy = (chat: ChatSession) => structuredClone(chat);

export const chat: Table = {
  'GET /agent/sessions': ({ world }) => ({ threads: structuredClone(world.chats), active_id: world.chats.find((c) => c.active)?.id ?? '', busy_thread_id: world.answering }),
  'POST /agent/sessions': ({ talk }, { body }) => copy(talk.begin(body?.focused_task, body?.name, body?.project)),
  'PATCH /agent/sessions/{id}': ({ world }, { at: { id }, body }) => {
    const chat = world.chat(id);
    if (body.name) chat.name = body.name;
    if (body.state === 'read') chat.unread = false;
    else if (body.state === 'active') for (const other of world.chats) other.active = other === chat;
    else if (body.state) chat.archived = body.state === 'archived';
    return copy(chat);
  },
  'DELETE /agent/sessions/{id}': ({ world }, { at: { id } }) => {
    world.chats = world.chats.filter((c) => c !== world.chat(id));
    return null;
  },
  'GET /agent/messages': ({ world }, { query }) => {
    const [thread, from] = [query.get('thread') ?? '', query.get('from')];
    return structuredClone((world.messages.get(thread) ?? []).filter((m) => !from || m.timestamp >= from));
  },
  'POST /agent/messages': ({ talk }, { body: { thread, message, focused_spec, focused_task } }) => ({ status: talk.send(thread, message, { focused_spec, focused_task }) }),
  'DELETE /agent/messages': ({ world }, { query }) => {
    world.messages.set(query.get('thread') ?? '', []);
    return { status: 'cleared' };
  },
  'POST /agent/messages/interrupt': ({ talk }, { query }) => { talk.interrupt(query.get('thread') ?? ''); return { status: 'interrupted' }; },
  'POST /agent/sessions/{id}/changes/{change}': ({ world, board }, { at: { id, change }, body }) => make(world, board, id, change, !!body?.start, 'user'),
  'DELETE /agent/sessions/{id}/messages/{message}': ({ talk }, { at: { id, message } }) => { talk.takeBack(id, message); return { status: 'taken_back' }; },
};
