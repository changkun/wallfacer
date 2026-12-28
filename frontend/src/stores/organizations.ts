// The organizations that this computer has joined, and how the connection to each is. A
// workspace names the one that it belongs to by its ID, or none when it is its person's alone.
import { defineStore } from 'pinia';
import { computed, markRaw, onScopeDispose, watch } from 'vue';
import { api } from '../api/client';
import type { OrganizationHere, OrganizationsHere } from '../api/types';
import { useResource } from '../ui/resource';
import { useOpenWorkspaceStore } from './openWorkspace';
import { useWorkspacesStore } from './workspaces';

/** Stands beside them for a workspace that belongs to none. */
export const ONLY_YOU = { id: '', name: 'Only you' };

export const useOrganizationsStore = defineStore('organizations', () => {
  const here = markRaw(useResource((signal) => api<OrganizationsHere>('GET', '/api/organizations', undefined, signal)));
  const list = computed<OrganizationHere[]>(() => here.data.value?.organizations ?? []);
  /** The organization with this ID, or undefined for the person alone. */
  const of = (id: string | undefined) => (id ? list.value.find((o) => o.id === id) : undefined);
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

  async function change(method: 'POST' | 'PUT' | 'DELETE', path: string, body?: unknown) {
    await api(method, path, body);
    await here.reload();
  }
  /** Asks a server for the code under which this computer can join. */
  const join = (server: string) => change('POST', '/api/organizations', { server });
  const stopJoining = () => change('DELETE', '/api/organizations/joining');
  /** Has this computer connect to all of them, or to none. */
  const connect = (on: boolean) => change('PUT', '/api/organizations', { on });
  /** Leaves one, and says whether its server knows that. */
  async function leave(id: string): Promise<boolean> {
    const { told } = await api<{ told: boolean }>('DELETE', `/api/organizations/${encodeURIComponent(id)}`);
    await here.reload();
    return told;
  }
  return { here, list, of, changing, join, stopJoining, connect, leave };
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
