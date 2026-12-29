// The messages that began a turn of an agent, at their place among the steps. What a person wrote
// stands there as in a chat; of one that Wallfacer or another task has sent there is a line.
import type { AttachedFile, Message, Task, TaskEvent } from '../../api/types';
import { filesOf } from '../../attachments/files';
import type { ActivityRow } from '../../steps/events';
import { presentOf, received, wordsIn } from './events';

interface Given { id: string; turn: number; row: ActivityRow }

/** What the agent was given in the present attempt, in this order. */
export function givenTo(task: Task, events: TaskEvent[]): Given[] {
  return presentOf(events, task).filter((e) => e.event_type === 'message').map(({ data }) => {
    const message = data as unknown as Message;
    const { text, task: of } = received(data as Record<string, unknown>);
    const row: ActivityRow = message.from?.kind === 'person'
      ? { kind: 'message', label: text, summary: wordsIn(data as Record<string, unknown>), files: filesOf(`/tasks/${task.id}`, message.files as AttachedFile[] | undefined) }
      : { kind: 'turn', label: of ? `${text} ${of.name}` : text };
    return { id: message.id, turn: message.turn ?? 0, row };
  });
}

/**
 * The steps with what was given to the agent in place of the numbers of the turns. One that was
 * given twice, because the agent stopped before its answer, is there once. With `waits`, what
 * the agent was given last and has done nothing about yet is at the end.
 */
export function withMessages(rows: ActivityRow[], given: Given[], waits: boolean): ActivityRow[] {
  const seen = new Set<string>();
  const of = (is: (turn: number) => boolean) => given.filter((g) => is(g.turn) && !seen.has(g.id) && seen.add(g.id)).map((g) => g.row);
  const all = rows.flatMap((row) => {
    const heads = row.turn ? of((turn) => turn === row.turn) : [];
    return heads.length ? heads : [row];
  });
  const last = rows.findLast((r) => r.turn)?.turn ?? 1;
  return waits && rows.length ? [...all, ...of((turn) => turn > last)] : all;
}
