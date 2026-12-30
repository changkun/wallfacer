// What a note has to do with the team whose board the workspace shows.
import { t } from '../i18n';
import { nameOf, titleOf } from '../team/board';
import { leadOf, may } from '../team/rights';
import type { useTeamStore } from '../team/team';
import type { Note } from './server';

type Team = Pick<ReturnType<typeof useTeamStore>, 'board'>;

/** Somebody else has shared it, or this person on another computer. Only they have its recording and its transcript. */
export const isCopy = ({ shared }: Pick<Note, 'shared'>) => !!shared?.from;

/** Who has shared it, in a list, or ''. */
export function sharedBy({ shared }: Pick<Note, 'shared'>, { board }: Team): string {
  if (!shared || !board) return '';
  return shared.from && shared.from !== board.view.you ? t('Shared by {0}', nameOf(board.view, shared.from)) : t('Shared');
}

/** Who has shared it, at the beginning of a sentence. */
export const authorOf = ({ shared }: Pick<Note, 'shared'>, { board }: Team) => (board && shared ? titleOf(board.view, shared.from || board.view.you) : '');

/** Whether this person can end that it is shared. */
export function canTakeBack({ shared, project = '' }: Pick<Note, 'shared' | 'project'>, { board }: Team): boolean {
  return !!shared && !!board && may(board.view, 'unshare', { author: shared.from || board.view.you, lead: leadOf(board.view, project) });
}
