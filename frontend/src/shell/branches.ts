// What git says about each folder of the open workspace, and how far its branch is from its
// remote. The sidebar has the buttons for it, and on a phone the bar at the foot tells of them.
import { defineStore } from 'pinia';
import { computed, markRaw } from 'vue';
import type { FolderGit } from '../api/types.gen';
import { listed } from '../lib/format';
import { useSse } from '../lib/useSse';
import { useShippingStore } from '../shipping/state';
import { call } from '../stores/call';
import { inWorkspace, useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useResource } from '../ui/resource';
import { useWhileSeen } from '../ui/whileSeen';

const EVERY_MS = 120_000;

/** One in which a branch is checked out. */
export type Repository = FolderGit & { branch: string };

export const useBranchesStore = defineStore('branches', () => {
  const workspace = useOpenWorkspaceStore();
  // A failure is not shown: the stream brings the same list every few seconds.
  const folders = useResource(
    (signal) => (workspace.id ? call('GET /git/status', { signal }) : Promise.resolve([])),
    { forgetOn: [() => workspace.id] },
  );
  const repositories = computed(() => (folders.data.value ?? []).filter((f): f is Repository => f.is_git_repo && !!f.branch));

  /** What the navigation says about commits that are not on both sides, and '' for none. */
  const words = computed(() => {
    const has = (count: 'behind_count' | 'ahead_count') => repositories.value.some((f) => f.has_remote && f[count] > 0);
    const steps = [has('behind_count') && 'pull', has('ahead_count') && 'push'].filter((step) => step !== false);
    return steps.length ? `Commits to ${listed(steps)}` : '';
  });

  const { page: shipping } = useShippingStore();
  /** Follows them, and the checks of those that work lands on, for as long as the caller is there. */
  function follow() {
    useWhileSeen(shipping.reload, EVERY_MS);
    useSse({ url: () => inWorkspace('/git/stream'), listeners: { message: (data) => { folders.data.value = data as FolderGit[]; } } });
  }
  // Its parts are refs, which the store would take out.
  return { folders: markRaw(folders), repositories, words, follow };
});
