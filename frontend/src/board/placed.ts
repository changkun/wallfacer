// The cards on the board of a workspace: its own tasks, and those on the board of the team
// that are not on this computer.
import type { BoardTask, SharedBoardView, Task } from '../api/types';
import { instant } from '../lib/format';
import { personOf } from '../team/board';
import type { ColumnId } from './columns';
import { COLUMN_OF } from './columns';
import { isSystemRoutineCard } from './boardVisibility';
import { passes, type TaskFilter } from './taskFilter';

export type Placed = { id: string; tags: string[]; place: number; made: number; changed: number } & (
  { task: Task; team?: undefined } | { task?: undefined; team: BoardTask }
);

const own = (task: Task, place = task.position): Placed => ({
  id: task.id, tags: task.tags ?? [], place, made: instant(task.created_at), changed: instant(task.updated_at), task,
});
const ofTeam = (team: BoardTask): Placed => ({ id: team.id, tags: team.tags, place: team.position, made: instant(team.since), changed: instant(team.since), team });

/** The ID of a task on the board of the team, and undefined for one that is not on it. */
export const onTeam = ({ task, team }: Placed): string | undefined => team?.id ?? (task?.shared && !task.shared.left ? task.shared.id : undefined);

export const columnOf = ({ task, team }: Placed): ColumnId => COLUMN_OF[(task ?? team!).status];

/** All of them. A task that is on both sides has one card, that of this computer. */
export function cardsOf(tasks: readonly Task[], view: SharedBoardView | undefined): Placed[] {
  // The team says where one of its tasks stands, before the task here has heard of it.
  const places = new Map(view?.tasks.map((t) => [t.id, t.position]));
  const mine = tasks.filter((t) => !isSystemRoutineCard(t)).map((t) => own(t, places.get(t.shared?.id ?? '')));
  const here = new Set(mine.map(onTeam));
  // One that is here can be archived, and is not on the board then.
  return [...mine, ...(view?.tasks ?? []).filter((t) => !here.has(t.id) && t.carried !== 'here').map(ofTeam)];
}

/** Whether a card passes the filter. Those of the team are also found by the names of its people. */
export function found({ task, team }: Placed, filter: TaskFilter, view: SharedBoardView | undefined): boolean {
  if (task) return passes(task, filter);
  const people = [team.owner, team.reporter].map((id) => (view && personOf(view, id)?.name) ?? '');
  return passes({ id: team.id, title: team.title, prompt: people.join('\n'), tags: team.tags }, filter);
}
