// The comments that the people of a repository leave on its specs. They are
// shared through a comment server, which the person who runs Wallfacer names,
// once a person has turned that on. A change is sent off and comes back over
// the stream, so the list always is what the server has.
import { defineStore } from 'pinia';
import { computed, ref } from 'vue';
import { api } from '../api/client';
import type { CoordinationOptIn, CoordinationState, CoordinationStatus, SpecCommentList, SpecCommentThread } from '../api/types';
import { useAuthStore } from '../stores/auth';
import { useConfigStore } from '../stores/config';
import { inWorkspace } from '../stores/openWorkspace';
import { reason } from '../ui/action';

export const useCommentStore = defineStore('specComments', () => {
  const auth = useAuthStore();
  const config = useConfigStore();

  const threads = ref<SpecCommentThread[]>([]);
  const status = ref<CoordinationStatus | null>(null);

  // The server refuses comments to a browser that is signed out, wherever it
  // knows accounts at all.
  const signedOut = computed(() => !!config.server?.auth_enabled && auth.loaded && !auth.me);
  const allowed = computed(() => !!config.server && (!config.server.auth_enabled || !!auth.me));
  /** No comment server is set up, so signing in or turning comments on changes nothing. */
  const noServer = computed(() => status.value?.state === 'no-server');
  const available = computed(() => allowed.value && !!status.value?.available);
  const on = computed(() => available.value && !!status.value?.opted_in);
  const failed = ref('');
  /** Why comments do not arrive right now, or ''. */
  const trouble = computed(() => (on.value ? failed.value || TROUBLE[status.value?.state ?? 'connecting'] : ''));

  async function load() {
    await loadStatus();
    if (!status.value?.opted_in) {
      threads.value = [];
      return;
    }
    try {
      threads.value = (await api<SpecCommentList>('GET', inWorkspace('/spec-comments'))).threads ?? [];
      failed.value = '';
    } catch (e) {
      failed.value = `The comments could not be loaded. ${reason(e)}`;
    }
  }
  /** Whether the status can become another one while Wallfacer runs. */
  const mayChange = computed(() => allowed.value && status.value?.available !== false);
  async function loadStatus() {
    status.value = await api<CoordinationStatus>('GET', '/api/coordination/status');
  }
  async function turnOn() {
    await api<CoordinationOptIn>('POST', '/api/coordination/opt-in', { enabled: true });
    await load();
  }

  // The server knows people only by an ID, which says nothing to a person.
  const people = computed(() => {
    const said = threads.value.flatMap((t) => [t, ...t.comments ?? []]).sort((a, b) => a.created_at.localeCompare(b.created_at));
    return [...new Set(said.map((s) => s.author_sub))].filter((id) => id !== auth.me?.principal_id);
  });
  function authorOf(id: string): { name: string; me: boolean } {
    if (id && id === auth.me?.principal_id) return { name: auth.me.name || 'You', me: true };
    return { name: `Person ${people.value.indexOf(id) + 1}`, me: false };
  }

  const send = (body: Record<string, unknown>) => api('POST', inWorkspace('/spec-comments'), body);
  return {
    threads, status, signedOut, noServer, available, mayChange, on, trouble, authorOf, load, loadStatus, turnOn,
    create: (path: string, body: string, from: number, to: number) => send({ op: 'create', spec: path, body, start_line: from, end_line: to }),
    reply: (t: SpecCommentThread, body: string) => send({ op: 'reply', spec: t.spec_path, thread_id: t.id, body }),
    file: (t: SpecCommentThread, op: 'resolve' | 'reopen' | 'outdated') => send({ op, spec: t.spec_path, thread_id: t.id }),
  };
});

const TROUBLE: Record<CoordinationState, string> = {
  connected: '',
  connecting: 'Connecting to the comment server…',
  'no-server': '',
  'opted-out': '',
  'signed-out': 'Not connected: Wallfacer is not signed in to latere.ai.',
  unauthorized: 'Not connected: the comment server refuses your sign-in. Sign in again, or ask whoever runs the server.',
};
