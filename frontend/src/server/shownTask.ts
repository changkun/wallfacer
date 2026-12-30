// A task on the board of an organization, with whose it is and where.
import type { SharedRemark, SharedTask, TeamPerson, TeamWorkspace } from '../api/types';
import { t } from '../i18n';

/** What the address of the page calls the boards that members show, in place of the ID of a board. */
export const SHOWN = 'shown';

export interface ShownTask {
  task: SharedTask;
  workspace: TeamWorkspace;
  person: TeamPerson;
}

export const titleOf = (task: SharedTask) => task.title || t('Untitled task');

/** Whether me, the one who looks, has written it. What the person of the task writes names nobody. */
export const isMine = (r: SharedRemark, { person }: ShownTask, me: string | undefined) => (r.person || person.id) === me;

/** What the person of the task has to do with it, for the one who looks. */
export const needs = ({ task, person }: ShownTask, me: string | undefined) => {
  if (!task.needs_person) return '';
  return person.id === me ? t('Waiting for you') : t('Waiting for {0}', person.name);
};
