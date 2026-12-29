// The board of a team that the open workspace shows, in step with the stream of its tasks.
// The tasks that this computer works on are among those of the workspace, too.
import { defineStore } from 'pinia';
import type { RouteLocationPathRaw } from 'vue-router';
import { computed, ref, shallowRef, watch } from 'vue';
import type { BoardTask, SharedBoardView, TeamBoardNews, TeamBoardState } from '../api/types';
import { keepFile } from '../attachments/files';
import { BOARD } from '../lib/links';
import { useProjectsStore } from '../projects/projects';
import { call } from '../stores/call';
import { inWorkspace, useOpenWorkspaceStore } from '../stores/openWorkspace';
import { merged, needsOf, type BoardRequests, type TeamBoard } from './board';

const ask: BoardRequests = {
  read: (task, signal) => call('GET /team/tasks/{task}', { task, signal }),
  write: (body) => call('POST /team/tasks', { body }),
  rewrite: (task, body) => call('PATCH /team/tasks/{task}', { task, body }),
  withdraw: (task) => call('DELETE /team/tasks/{task}', { task }),
  handOn: (task, body) => call('POST /team/tasks/{task}/owner', { task, body }),
  move: (task, after) => call('POST /team/tasks/{task}/move', { task, body: { after } }),
  say: (task, text) => call('POST /team/tasks/{task}/messages', { task, body: { text } }),
  change: (body) => call('PATCH /team', { body }),
  takeDown: () => call('DELETE /team'),
};

/** The board of the workspace with a task open that is not on this computer. */
export const teamTaskLink = (team: string): RouteLocationPathRaw => ({ path: BOARD, query: { team } });

export const useTeamStore = defineStore('team', () => {
  const workspace = useOpenWorkspaceStore();
  const projects = useProjectsStore();
  const state = ref<TeamBoardState>();
  const view = shallowRef<SharedBoardView>();

  function clear() {
    state.value = undefined;
    view.value = undefined;
  }
  // At once, so that nothing is asked of the board of another workspace.
  watch(() => workspace.id, clear, { flush: 'sync' });

  /** News of the board, and null when the workspace shows none. */
  function tell(news: TeamBoardNews | null) {
    if (!news) return clear();
    state.value = news.state;
    view.value = merged(view.value, news.view);
  }

  /** The board as it is known, which is also there while the server of the team is away. */
  const board = computed<TeamBoard | null>(() => (view.value && (state.value === 'here' || state.value === 'away') ? {
    view: view.value, here: true, ask,
    link: teamTaskLink,
    keep: (file) => keepFile(file), files: inWorkspace('/team/files'),
    projects: projects.all, beside: projects.nameBeside,
  } : null));

  const byId = computed(() => new Map(view.value?.tasks.map((t) => [t.id, t])));
  const find = (id: string): BoardTask | undefined => byId.value.get(id);

  /** The tasks of others that have to be over before one that is here can start. */
  const needsFor = (needs: string[] | undefined) => (view.value && needs ? needsOf(view.value, { needs }) : []);

  /** What the board is called, also when it is not there any more. */
  const name = computed(() => view.value?.board.name ?? '');

  return { state, name, board, tell, find, needsFor };
});
