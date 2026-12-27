// Whether a team shares what its people say about specs: through a server that this computer is
// connected to, or that whoever runs Wallfacer names, while sharing is on.
import { defineStore } from 'pinia';
import { computed, onScopeDispose, ref } from 'vue';
import { api } from '../api/client';
import type { CoordinationOptIn, CoordinationState, CoordinationStatus } from '../api/types';
import { useAuthStore } from '../stores/auth';
import { useConfigStore } from '../stores/config';

export const useSharingStore = defineStore('commentSharing', () => {
  const auth = useAuthStore();
  const config = useConfigStore();
  const status = ref<CoordinationStatus | null>(null);

  /** The server that this computer is connected to, and as whom. Nobody needs a sign-in then. */
  const joined = computed(() => status.value?.joined);
  /** There is a server for them. Without one, turning sharing on changes nothing. */
  const available = computed(() => !!status.value?.available);
  // The comments of a team came with a sign-in, and are not for a browser that is signed out.
  const signedOut = computed(() => available.value && !!config.server?.auth_enabled && !joined.value && auth.loaded && !auth.me);
  const on = computed(() => available.value && !signedOut.value && !!status.value?.opted_in);
  /** Why the comments of others do not arrive right now, or ''. */
  const trouble = computed(() => {
    if (!on.value) return '';
    const state = status.value?.state ?? 'connecting';
    return (joined.value && TROUBLE_JOINED[state]) || TROUBLE[state];
  });

  async function load() {
    status.value = await api<CoordinationStatus>('GET', '/api/coordination/status');
  }
  async function turnOn() {
    await api<CoordinationOptIn>('POST', '/api/coordination/opt-in', { enabled: true });
    await load();
  }
  return { status, joined, signedOut, available, on, trouble, load, turnOn };
});

/**
 * Asks again and again for as long as the caller lives: nothing tells when the connection to a
 * server comes or goes, nor that a command in a terminal has connected this computer to one.
 */
export function useSharingStatus() {
  const sharing = useSharingStore();
  // Without an answer nothing is said about sharing.
  const ask = () => { sharing.load().catch(() => {}); };
  ask();
  const timer = setInterval(ask, 5000);
  onScopeDispose(() => clearInterval(timer));
}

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
