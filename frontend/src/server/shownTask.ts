// A task on the board of an organization, with whose it is and where.
import type { SharedRemark, SharedTask, TeamPerson, TeamWorkspace } from '../api/types';

export interface ShownTask {
  task: SharedTask;
  workspace: TeamWorkspace;
  person: TeamPerson;
}

export const titleOf = (task: SharedTask) => task.title || 'Untitled task';

/** Whether me, the one who looks, has written it. What the person of the task writes names nobody. */
export const isMine = (r: SharedRemark, { person }: ShownTask, me: string | undefined) => (r.person || person.id) === me;

/** What the person of the task has to do with it, for the one who looks. */
export const needs = ({ task, person }: ShownTask, me: string | undefined) => (task.needs_person ? `Needs ${person.id === me ? 'you' : person.name}` : '');

/** What the address of a pull request is called. */
export const pullName = (address: string) => `#${/\/(\d+)\/?$/.exec(address)?.[1] ?? ''}`;
