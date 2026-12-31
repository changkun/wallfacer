// The chats: a message is answered by an agent, one at a time, and what comes meanwhile waits.
import type { AgentEvent, ChatMessage, ChatSession, WaitingChatMessage } from '../src/api/types.gen';
import { type Work, perform } from './agent';
import { changesIn, make } from './changes';
import { Output } from './output';
import { Refusal } from './refusal';
import type { Board } from './work';
import { type World, newID, now } from './world';

/** Who writes down what is answered to a message. */
export type Answerer = (message: string) => Work;

const titleOf = (message: string) => {
  const line = message.trim().split('\n')[0];
  return line.length > 48 ? `${line.slice(0, 47).trimEnd()}…` : line;
};

export class Talk {
  private readonly outputs = new Map<string, Output>();
  private stopAgent = () => {};
  private events: AgentEvent[] = [];

  constructor(private readonly world: World, private readonly board: Board, private readonly answerer: Answerer) {}

  /** What the agent of a chat writes at the moment. */
  output(chat: string): Output {
    const known = this.outputs.get(chat) ?? new Output();
    this.outputs.set(chat, known);
    return known;
  }

  begin(task: string | undefined, name: string | undefined, project: string | undefined): ChatSession {
    const { chats } = this.world;
    const chat: ChatSession = { id: newID(), name: name || `Chat ${chats.length + 1}`, created: now(), updated: now(), archived: false, active: true, mode: 'spec', task_id: task, project: project || undefined };
    for (const other of chats) other.active = false;
    chats.push(chat);
    this.world.messages.set(chat.id, []);
    return chat;
  }

  send(id: string, message: string, about: Pick<ChatMessage, 'focused_spec' | 'focused_task'>): 'accepted' | 'waits' {
    const chat = this.world.chat(id);
    if (!message.trim()) throw new Refusal(400, 'chat_message_required', 'Write a message.');
    if (this.world.answering) {
      const waits: WaitingChatMessage = { id: newID(), text: message, focused_spec: about.focused_spec, sent: now() };
      chat.waiting = [...chat.waiting ?? [], waits];
      return 'waits';
    }
    this.answer(chat, message, about);
    return 'accepted';
  }

  takeBack(id: string, message: string) {
    const chat = this.world.chat(id);
    chat.waiting = chat.waiting?.filter((m) => m.id !== message);
  }

  interrupt(id: string) {
    if (this.world.answering !== id) throw new Refusal(409, 'chat_not_running', 'No agent answers in this chat.');
    this.stopAgent();
    const said = this.events.flatMap((e) => (e.kind === 'assistant' && e.text ? [e.text] : [])).join('\n\n');
    this.end(id, said ? [{ role: 'assistant', content: said }, { role: 'system', content: 'Stopped' }] : [{ role: 'system', content: 'Stopped' }]);
  }

  private answer(chat: ChatSession, message: string, about: Pick<ChatMessage, 'focused_spec' | 'focused_task'>) {
    const { world } = this;
    const messages = world.messages.get(chat.id) ?? [];
    messages.push({ role: 'user', content: message, timestamp: now(), ...about });
    world.messages.set(chat.id, messages);
    chat.updated = now();
    const output = this.output(chat.id);
    output.clear();
    output.begin();
    this.events = [];
    world.answers(chat.id);
    const work = this.answerer(message);
    this.stopAgent = perform(work, {
      say: (event) => { this.events.push(event); output.say(event); },
      done: () => {
        if (/^Chat \d+$/.test(chat.name)) chat.name = titleOf(message);
        this.end(chat.id, [{ role: 'assistant', content: work.answer }]);
      },
    });
  }

  /** Keeps what was said, and goes on with the message that has waited longest. */
  private end(id: string, said: Pick<ChatMessage, 'role' | 'content'>[]) {
    const { world } = this;
    const events = this.events.map((event) => `${JSON.stringify(event)}\n`).join('');
    const messages = said.map((one): ChatMessage => ({ ...one, timestamp: now(), ...(one.role === 'assistant' && { events, changes: changesIn(one.content) }) }));
    world.messages.get(id)?.push(...messages);
    if (world.project.alone) for (const { id: change } of messages.flatMap((m) => m.changes ?? [])) make(world, this.board, id, change, true, 'chat');
    const chat = world.chats.find((c) => c.id === id);
    if (chat) chat.updated = now();
    world.answerComments(id);
    world.answers('');
    this.output(id).end();
    const next = world.chats.filter((c) => c.waiting?.length).sort((a, b) => a.waiting![0].sent.localeCompare(b.waiting![0].sent))[0];
    const [message, ...rest] = next?.waiting ?? [];
    if (!message) return;
    next.waiting = rest;
    this.answer(next, message.text, { focused_spec: message.focused_spec });
  }
}
