// Who may do what on a board of a team. The table comes with the board (internal/teamboard), so
// that a page offers what its server allows. Whether it is possible at the moment is another
// question.
import type { BoardAct, BoardPart, BoardTask, SharedBoardView } from '../api/types';
import { personOf } from './board';

/** Who holds what an act is about, by their IDs. The owner of the board is known. */
export type Held = Partial<Record<Exclude<BoardPart, 'holder'>, string>>;

export function may(view: SharedBoardView, act: BoardAct, held: Held = {}): boolean {
  const all: Partial<Record<BoardPart, string>> = { ...held, holder: view.board.owner };
  return view.rights[act].some((part) => all[part] === view.you);
}

/** Somebody who has left holds nothing any more. One whose computer is off has not left. */
export const hasLeft = (view: SharedBoardView, person: string) => !!personOf(view, person)?.gone;

/** Who leads a project: the owner of the board when nobody else does. */
export function leadOf(view: SharedBoardView, project: string): string {
  const lead = view.projects.find((p) => p.id === project)?.lead;
  return lead && !hasLeft(view, lead) ? lead : view.board.owner;
}

/** Those who hold a task. */
export const holdersOf = (view: SharedBoardView, task: BoardTask): Held => (
  { owner: task.owner, reporter: task.reporter, asked: task.asked, asker: task.asked_by, lead: leadOf(view, task.project) });

/** Whether the person may change a project. One that the board does not have yet is their own. */
export const mayChangeProject = (view: SharedBoardView, project: string) => (
  (!!project && !view.projects.some((p) => p.id === project)) || may(view, 'project', { lead: leadOf(view, project) }));
