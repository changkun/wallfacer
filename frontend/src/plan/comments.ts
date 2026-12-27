// The comments that the people of a repository leave on its specs. They are
// shared through a server that this computer is connected to, or that whoever
// runs Wallfacer names, while sharing is on. A change is sent off and comes back over
// the stream, so the list always is what the server has.
import { defineStore } from 'pinia';
import { computed, ref } from 'vue';
import { api } from '../api/client';
import type { CoordinationOptIn, CoordinationState, CoordinationStatus, SpecCommentList, SpecCommentPerson, SpecCommentThread } from '../api/types';
import { useAuthStore } from '../stores/auth';
import { useConfigStore } from '../stores/config';
import { inWorkspace } from '../stores/openWorkspace';
import { reason } from '../ui/action';

export const useCommentStore = defineStore('specComments', () => {
  const auth = useAuthStore();
  const config = useConfigStore();

  const threads = ref<SpecCommentThread[]>([]);
  const named = ref<Record<string, SpecCommentPerson>>({});
  /** The repositories here whose comments do not come, because the person cannot read them at their host. */
  const unreadable = ref<string[]>([]);
  const status = ref<CoordinationStatus | null>(null);

  /** The server that this computer is connected to, and as whom. Nobody needs a sign-in then. */
  const joined = computed(() => status.value?.joined);
  const needsSignIn = computed(() => !!config.server?.auth_enabled && !joined.value);
  // The server refuses comments to a browser that is signed out, where they go
  // by a sign-in.
  const signedOut = computed(() => needsSignIn.value && auth.loaded && !auth.me);
  const allowed = computed(() => !!config.server && (!needsSignIn.value || !!auth.me));
  /** There is no server for them, so signing in or turning comments on changes nothing. */
  const noServer = computed(() => status.value?.state === 'no-server');
  const available = computed(() => allowed.value && !!status.value?.available);
  const on = computed(() => available.value && !!status.value?.opted_in);
  const failed = ref('');
  /** Why comments do not arrive right now, or ''. */
  const trouble = computed(() => {
    if (!on.value) return '';
    const state = status.value?.state ?? 'connecting';
    return failed.value || (joined.value && TROUBLE_JOINED[state]) || TROUBLE[state];
  });

  async function load() {
    await loadStatus();
    if (!status.value?.opted_in) {
      threads.value = [];
      return;
    }
    try {
      const list = await api<SpecCommentList>('GET', inWorkspace('/spec-comments'));
      threads.value = list.threads ?? [];
      named.value = list.people ?? {};
      unreadable.value = list.unreadable ?? [];
      failed.value = '';
    } catch (e) {
      failed.value = `The comments could not be loaded. ${reason(e)}`;
    }
  }
  async function loadStatus() {
    status.value = await api<CoordinationStatus>('GET', '/api/coordination/status');
  }
  async function turnOn() {
    await api<CoordinationOptIn>('POST', '/api/coordination/opt-in', { enabled: true });
    await load();
  }

  const me = computed(() => {
    if (joined.value) return { id: joined.value.person_id, name: joined.value.person };
    return { id: auth.me?.principal_id, name: auth.me?.name };
  });
  // An older server names nobody, and an ID says nothing to a person.
  const nameless = computed(() => {
    const said = threads.value.flatMap((t) => [t, ...t.comments ?? []]).sort((a, b) => a.created_at.localeCompare(b.created_at));
    return [...new Set(said.map((s) => s.author_sub))].filter((id) => id !== me.value.id && !named.value[id]);
  });
  function authorOf(id: string): { name: string; picture?: string; me: boolean } {
    const picture = named.value[id]?.picture;
    if (id && id === me.value.id) return { name: me.value.name || 'You', picture, me: true };
    return { name: named.value[id]?.name || `Person ${nameless.value.indexOf(id) + 1}`, picture, me: false };
  }

  const send = (body: Record<string, unknown>) => api('POST', inWorkspace('/spec-comments'), body);
  return {
    threads, unreadable, status, joined, signedOut, noServer, available, on, trouble, authorOf, load, loadStatus, turnOn,
    create: (path: string, body: string, from: number, to: number) => send({ op: 'create', spec: path, body, start_line: from, end_line: to }),
    reply: (t: SpecCommentThread, body: string) => send({ op: 'reply', spec: t.spec_path, thread_id: t.id, body }),
    file: (t: SpecCommentThread, op: 'resolve' | 'reopen' | 'outdated') => send({ op, spec: t.spec_path, thread_id: t.id }),
  };
});

/** What is said otherwise when the computer has a connection of its own. */
const TROUBLE_JOINED: Partial<Record<CoordinationState, string>> = {
  connecting: 'Connecting to the server…',
  'signed-out': 'Not connected: this computer cannot read what it needs to sign in. Connect it to the server again.',
  unauthorized: 'Not connected: the server no longer knows this computer. Connect it again.',
};
const TROUBLE: Record<CoordinationState, string> = {
  connected: '',
  connecting: 'Connecting to the comment server…',
  'no-server': '',
  'opted-out': '',
  'signed-out': 'Not connected: Wallfacer is not signed in to latere.ai.',
  unauthorized: 'Not connected: the comment server refuses your sign-in. Sign in again, or ask whoever runs the server.',
};
