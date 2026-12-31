// What the agent of a chat wants done on the board. In the demo an answer asks for new tasks only.
import type { ChatChange } from '../src/api/types.gen';
import { Refusal } from './refusal';
import { newTask } from './routes/tasks';
import type { Board } from './work';
import { newID, type World } from './world';

const TASK = /^(`{3,})task (.+)\n([^]*?)\n\1$/gm;
const linesOf = (text: string) => text.split('\n').length;

export const changesIn = (answer: string): ChatChange[] => [...answer.matchAll(TASK)].map((block) => (
  { id: newID(), kind: 'task', title: block[2], text: block[3], line: linesOf(answer.slice(0, block.index)) - 1, lines: linesOf(block[0]) }));

/** Makes the task that a change asks for, by the person who presses or by the agent. */
export function make(world: World, board: Board, chat: string, id: string, start: boolean, by: 'user' | 'chat') {
  const change = world.messages.get(chat)?.flatMap((m) => m.changes ?? []).find((c) => c.id === id);
  if (!change || change.state) throw new Refusal(409, 'chat_change_refused', 'This was done already.');
  const task = newTask({ title: change.title, prompt: change.text ?? '', project: world.chat(chat).project, from_chat: { chat, proposal: id } });
  world.add(task);
  Object.assign(change, { state: 'done', task: task.id } satisfies Partial<ChatChange>);
  void world.happened(task.id, 'state_change', { from: '', to: 'backlog', trigger: by });
  if (start) board.start(task.id, by);
  else board.automate();
  return structuredClone({ change, task: world.task(task.id) });
}
