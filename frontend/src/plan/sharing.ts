// Whether others see what is said about the specs of the open workspace: those of the
// organization that it belongs to, or, while this computer has joined none, those at the server
// that whoever runs Wallfacer names.
import { defineStore } from 'pinia';
import { computed } from 'vue';
import type { ConnectionState } from '../api/types';
import { useAuthStore } from '../stores/auth';
import { useConfigStore } from '../stores/config';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useOrganizationsStore } from '../stores/organizations';

export const useSharingStore = defineStore('commentSharing', () => {
  const auth = useAuthStore();
  const config = useConfigStore();
  const organizations = useOrganizationsStore();
  const workspace = useOpenWorkspaceStore();

  /** The organization that sees them. Nobody needs a sign-in in this browser for it. */
  const organization = computed(() => organizations.of(workspace.state?.workspace.organization));
  /** How the connection is over which they come. Without one there is nobody to share with. */
  const state = computed<ConnectionState | undefined>(() => organization.value?.state ?? organizations.here.data.value?.comments);
  const available = computed(() => !!state.value);
  // The comments of others came with a sign-in, and are not for a browser that is signed out.
  const signedOut = computed(() => available.value && !!config.server?.auth_enabled && !organization.value && auth.loaded && !auth.me);
  const on = computed(() => available.value && !signedOut.value && state.value !== 'off');
  /** Why the comments of others do not arrive right now, or ''. */
  const trouble = computed(() => (on.value && state.value ? (organization.value ? TROUBLE_JOINED : TROUBLE)[state.value] : ''));

  return { organization, signedOut, available, on, trouble };
});

const TROUBLE: Record<ConnectionState, string> = {
  connected: '',
  off: '',
  connecting: 'Connecting to the comment server…',
  'signed-out': 'Not connected: Wallfacer is not signed in to latere.ai.',
  refused: 'Not connected: the comment server refuses your sign-in. Sign in again, or ask whoever runs the server.',
};
const TROUBLE_JOINED: Record<ConnectionState, string> = {
  connected: '',
  off: '',
  connecting: 'Connecting to the server…',
  'signed-out': 'Not connected: this computer cannot read what it needs to sign in. Join the organization again.',
  refused: 'Not connected: the server no longer knows this computer. Join the organization again.',
};
