// The organizations that this computer has joined, how the connection to each is, and those at
// latere.ai. A workspace names the one that it belongs to by its ID, or none when it is its
// person's alone.
import { defineStore } from 'pinia';
import { computed, markRaw, onScopeDispose, watch } from 'vue';
import type { OrganizationHere, OrganizationsHere } from '../api/types';
import { useResource } from '../ui/resource';
import { useAuthStore } from './auth';
import { call } from './call';
import { useOpenWorkspaceStore } from './openWorkspace';
import { useWorkspacesStore } from './workspaces';
import { t } from '../i18n';

export interface Owner {
  id: string;
  name: string;
  /** This computer has joined it, and it is not only known at latere.ai. */
  joined: boolean;
  /** The person can give it a workspace. */
  open: boolean;
}

/** Stands beside them for a workspace that belongs to none. */
export const ONLY_YOU = { id: '', name: t('Only you') };

export const useOrganizationsStore = defineStore('organizations', () => {
  const here = markRaw(useResource((signal) => call('GET /api/organizations', { signal })));
  const list = computed<OrganizationHere[]>(() => here.data.value?.organizations ?? []);
  /** The one with this ID that this computer has joined, or undefined. */
  const of = (id: string | undefined) => (id ? list.value.find((o) => o.id === id) : undefined);
  /**
   * Everybody whom a workspace belongs to or can belong to, beside its person. One at latere.ai
   * that the person is not in is there because of the workspaces that it has.
   */
  const owners = computed<Owner[]>(() => {
    const joined = list.value.map(({ id, name }) => ({ id, name, joined: true, open: true }));
    const names = new Set(joined.map((o) => o.name));
    return [...joined, ...(here.data.value?.latere ?? []).map((o) => ({
      id: o.id, name: names.has(o.name) ? `${o.name} · latere.ai` : o.name || t('Unknown organization'), joined: false, open: o.member,
    }))];
  });
  const ownerOf = (w: { organization: string }) => owners.value.find((o) => o.id === w.organization) ?? ONLY_YOU;
  /** A code waits to be confirmed, or a connection begins. */
  const changing = computed(() => here.data.value?.joining?.failure === '' || list.value.some((o) => o.state === 'connecting'));

  // Workspaces that belonged to nobody are given to the first one that is joined, and nobody
  // else's are those of one that was left.
  const ids = (of: OrganizationsHere) => of.organizations.map((o) => o.id).join('\n');
  watch(here.data, (now, before) => {
    if (!now || !before || ids(now) === ids(before)) return;
    void useWorkspacesStore().list();
    void useOpenWorkspaceStore().load();
  });

  // Another person is in other organizations.
  const auth = useAuthStore();
  watch(() => auth.loaded && (auth.me?.sub ?? ''), (_, before) => { if (before !== false) void here.reload(); });

  async function changed(change: Promise<unknown>) {
    await change;
    await here.reload();
  }
  /** Asks a server for the code under which this computer can join. */
  const join = (server: string) => changed(call('POST /api/organizations', { body: { server } }));
  const stopJoining = () => changed(call('DELETE /api/organizations/joining'));
  /** Has this computer connect to all of them, or to none. */
  const connect = (on: boolean) => changed(call('PUT /api/organizations', { body: { on } }));
  /** Leaves one, and says whether its server knows that. */
  async function leave(id: string): Promise<boolean> {
    const { told } = await call('DELETE /api/organizations/{organization}', { organization: id });
    await here.reload();
    return told;
  }
  return { here, list, of, owners, ownerOf, changing, join, stopJoining, connect, leave };
});

/**
 * Asks again and again for as long as the caller lives: nothing tells when a connection comes or
 * goes, that somebody has confirmed the code, or what a command in a terminal has done.
 */
export function useOrganizationsNow() {
  const organizations = useOrganizationsStore();
  let timer: ReturnType<typeof setInterval> | undefined;
  watch(() => organizations.changing, (soon) => {
    clearInterval(timer);
    timer = setInterval(() => { void organizations.here.reload(); }, soon ? 2000 : 5000);
  }, { immediate: true });
  onScopeDispose(() => clearInterval(timer));
}
