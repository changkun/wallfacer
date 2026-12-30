// A board that the team shares, live from this server.
import { computed, ref, shallowRef, toValue, watch, type MaybeRefOrGetter } from 'vue';
import type { SharedBoardView } from '../api/types';
import { keepFile } from '../attachments/files';
import { t } from '../i18n';
import { useSse } from '../lib/useSse';
import { merged, projectsOn, type BoardRequests, type TeamBoard } from '../team/board';
import type { Resource } from '../ui/resource';
import { useProfileStore } from './profile';

/** Follows a board for as long as the caller is there. onGone is called when it is not there for the person any more. */
export function useBoardLive(org: string, id: MaybeRefOrGetter<string>, onGone: () => void): Resource<TeamBoard> {
  const profile = useProfileStore();
  const view = shallowRef<SharedBoardView>();
  const error = ref('');
  const loading = ref(true);
  const at = () => `/api/o/${org}/boards/${toValue(id)}`;
  const here = () => ({ org, board: toValue(id) });
  const ask: BoardRequests = {
    read: (task, signal) => profile.ask('GET /api/o/{org}/boards/{board}/tasks/{task}', { ...here(), task, signal }),
    write: (body) => profile.ask('POST /api/o/{org}/boards/{board}/tasks', { ...here(), body }),
    rewrite: (task, body) => profile.ask('PATCH /api/o/{org}/boards/{board}/tasks/{task}', { ...here(), task, body }),
    withdraw: (task) => profile.ask('DELETE /api/o/{org}/boards/{board}/tasks/{task}', { ...here(), task }),
    handOn: (task, body) => profile.ask('POST /api/o/{org}/boards/{board}/tasks/{task}/owner', { ...here(), task, body }),
    move: (task, after) => profile.ask('POST /api/o/{org}/boards/{board}/tasks/{task}/move', { ...here(), task, body: { after } }),
    say: (task, text) => profile.ask('POST /api/o/{org}/boards/{board}/tasks/{task}/messages', { ...here(), task, body: { text } }),
    change: (body) => profile.ask('PATCH /api/o/{org}/boards/{board}', { ...here(), body }),
    takeDown: () => profile.ask('DELETE /api/o/{org}/boards/{board}', here()),
  };

  watch(() => toValue(id), () => { view.value = undefined; loading.value = true; }, { flush: 'sync' });
  const stream = useSse({
    url: () => (toValue(id) ? `${at()}/live` : ''),
    listeners: {
      board: (news) => { view.value = merged(view.value, news as SharedBoardView); loading.value = false; },
      gone: () => { view.value = undefined; onGone(); },
    },
    onOpen: () => { error.value = ''; },
    // Signed out, no longer a member, or without access to the code: the page follows what is asked again.
    onRefused: (status) => {
      if (status === 401) void profile.loaded.reload();
      if (status === 404) onGone();
      error.value = t('Retrying in a moment.');
      loading.value = false;
    },
  });

  const data = computed<TeamBoard | undefined>(() => view.value && {
    view: view.value, here: false, ask,
    link: (task) => ({ query: { board: toValue(id), task } }),
    keep: (file) => keepFile(file, `${at()}/files`), files: `${at()}/files`,
    projects: projectsOn(view.value), beside: (id) => (id && view.value!.projects.find((p) => p.id === id)?.name) || '',
  });
  return { data, error, loading, reload: async () => { loading.value = true; stream.retry(); } };
}
