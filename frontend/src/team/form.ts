// What a person writes for a task on the board of a team, and who should do it.
import { defineStore } from 'pinia';
import { reactive } from 'vue';
import type { BoardTask, BoardText, SharedBoardView } from '../api/types';
import type { TeamBoard } from './board';

export const emptyText = (): BoardText => ({ title: '', text: '', criteria: '', project: '', tags: [], needs: [], files: [] });

/** Why the text cannot be sent yet, or ''. */
export const problemOf = ({ text }: BoardText) => (text.trim() ? '' : 'Write what is to be done.');

/** Who does a new task: the person who writes it, whoever takes it, or somebody who is asked, by their ID. */
export const ME = 'me';
export const ANYBODY = '';

/** Those who can be asked to take a task. */
export const othersOf = ({ people, you }: SharedBoardView) =>
  people.filter((p) => p.sees && p.id !== you).map((p) => ({ value: p.id, label: p.name, hint: 'Is asked, and can decline' }));

export function whoChoices(view: SharedBoardView, here: boolean) {
  return [
    { value: ME, label: 'Me', hint: here ? 'With an agent on this computer' : 'It comes to your computer, where the board is open' },
    { value: ANYBODY, label: 'Whoever takes it' },
    ...othersOf(view),
  ];
}

/** Puts a new task on the board. */
export const writeTask = (board: TeamBoard, text: BoardText, who: string) =>
  board.ask<BoardTask>('POST', '/tasks', { ...text, ...(who === ME ? { mine: true } : who === ANYBODY ? {} : { ask: who }) });

/** What is being written for each board, so that closing the form loses nothing. */
export const useTeamDraftStore = defineStore('team-drafts', () => {
  const drafts = reactive<Record<string, { text: BoardText; who: string }>>({});
  const of = (board: string) => drafts[board] ??= { text: emptyText(), who: ANYBODY };
  const clear = (board: string) => { delete drafts[board]; };
  return { of, clear };
});
