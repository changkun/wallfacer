// Whether others see what is said about the specs of the open workspace: those of the
// organization that it belongs to, or, while this computer has joined none, those at the server
// that whoever runs Wallfacer names. That one has the comments of some workspaces only.
import { defineStore } from 'pinia';
import { computed, watch } from 'vue';
import type { ConnectionState } from '../api/types';
import { t } from '../i18n';
import { useAuthStore } from '../stores/auth';
import { useConfigStore } from '../stores/config';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useOrganizationsStore } from '../stores/organizations';

export const useSharingStore = defineStore('commentSharing', () => {
  const auth = useAuthStore();
  const config = useConfigStore();
  const organizations = useOrganizationsStore();
  const workspace = useOpenWorkspaceStore();

  /** The organization that sees them. Nobody needs a sign-in for it. */
  const organization = computed(() => organizations.of(workspace.state?.workspace.organization));
  /** How the connection is over which they come. Without one there is nobody to share with. */
  const state = computed<ConnectionState | undefined>(() => {
    const here = organizations.here.data.value;
    return organization.value?.state ?? (here?.comments_in.includes(workspace.id) ? here.comments : undefined);
  });
  watch(() => [workspace.id, workspace.state?.workspace.organization], () => { void organizations.here.reload(); });
  const available = computed(() => !!state.value);
  // The comments of others come with a sign-in.
  const signedOut = computed(() => available.value && !!config.server?.auth_enabled && !organization.value && auth.loaded && !auth.me);
  const on = computed(() => available.value && !signedOut.value && state.value !== 'off');
  /** Why the comments of others do not arrive right now, or ''. */
  const trouble = computed(() => (on.value && state.value ? (organization.value ? TROUBLE_JOINED : TROUBLE)[state.value] : ''));

  return { organization, signedOut, available, on, trouble };
});

const TROUBLE: Record<ConnectionState, string> = {
  connected: '',
  off: '',
  connecting: t('Connecting to the comment server…'),
  'signed-out': t('Not connected. Sign in to latere.ai.'),
  refused: t('Not connected: the comment server rejected your sign-in. Sign out, then sign in again in Wallfacer.'),
};
const TROUBLE_JOINED: Record<ConnectionState, string> = {
  connected: '',
  off: '',
  connecting: t('Connecting to the server…'),
  'signed-out': t('Not connected: the sign-in data on this computer cannot be read. Join the organization again.'),
  refused: t('Not connected: this computer was removed. Join the organization again.'),
};
