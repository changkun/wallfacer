// What a person writes for a task on the board of a team, and who should do it.
import { defineStore } from 'pinia';
import { reactive } from 'vue';
import type { BoardText, SharedBoardView } from '../api/types';
import { t } from '../i18n';
import type { TeamBoard } from './board';

export const emptyText = (): BoardText => ({ title: '', text: '', criteria: '', project: '', tags: [], needs: [], files: [] });

/** Why the text cannot be sent yet, or ''. */
export const problemOf = ({ text }: BoardText) => (text.trim() ? '' : t('Enter a description.'));

/** Who does a new task: the person who writes it, whoever takes it, or somebody who is asked, by their ID. */
export const ME = 'me';
export const ANYBODY = '';

/** Those who can be asked to take a task. */
export const othersOf = ({ people, you }: SharedBoardView) =>
  people.filter((p) => p.sees && p.id !== you).map((p) => ({ value: p.id, label: p.name, hint: t('Can decline') }));

export function whoChoices(view: SharedBoardView, here: boolean) {
  return [
    { value: ME, label: t('Me'), hint: here ? t('Runs on this computer') : t('Runs on your computer') },
    { value: ANYBODY, label: t('Unassigned') },
    ...othersOf(view),
  ];
}

/** Puts a new task on the board. */
export const writeTask = (board: TeamBoard, text: BoardText, who: string) =>
  board.ask.write({ ...text, ...(who === ME ? { mine: true } : who === ANYBODY ? {} : { ask: who }) });

/** What is being written for each board, so that closing the form loses nothing. */
export const useTeamDraftStore = defineStore('team-drafts', () => {
  const drafts = reactive<Record<string, { text: BoardText; who: string }>>({});
  function of(board: string) {
    drafts[board] ??= { text: emptyText(), who: ANYBODY };
    return drafts[board]; // not what was assigned, whose changes nobody would see
  }
  const clear = (board: string) => { delete drafts[board]; };
  return { of, clear };
});
