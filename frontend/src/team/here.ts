// What a person on the team has to do with a task that is on this computer.
import type { Task } from '../api/types';
import { instant } from '../lib/format';
import type { Note } from '../task/notes';
import { isOver, titleOf } from './board';
import type { useTeamStore } from './team';

/** For so long a new task may be here alone, until the server of the team has it. */
const ON_ITS_WAY = 15_000;

/** Who has a task now that was the person's, at the beginning of a sentence. */
export function whoHas({ shared }: Pick<Task, 'shared'>, { board, find }: ReturnType<typeof useTeamStore>): string {
  const owner = shared && find(shared.id)?.owner;
  return board && owner ? titleOf(board.view, owner) : '';
}

/** What a card says about it. */
export function teamNotes(task: Task, team: ReturnType<typeof useTeamStore>, now: number): Note[] {
  const { shared } = task;
  if (shared?.left) {
    const who = whoHas(task, team);
    return [{ text: who ? `${who} has it now` : 'Not yours any more', tone: 'warn', title: 'What was done here stays until you delete it' }];
  }
  if (!team.board) return [];
  if (shared?.changed_by) return [{ text: `${titleOf(team.board.view, shared.changed_by)} has changed the text`, tone: 'warn', title: 'The automation waits until you have read it' }];
  if (shared || task.kind === 'routine' || isOver(task) || team.state !== 'here' || now - instant(task.created_at) < ON_ITS_WAY) return [];
  return [{ text: 'Only on this computer', tone: 'warn', title: 'The others do not see it yet. The server log has the reason' }];
}
