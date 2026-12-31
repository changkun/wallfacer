// What git says about each folder of the open workspace, and how far its branch is from its
// remote. The sidebar has the buttons for it, and on a phone the bar at the foot tells of them.
import { defineStore } from 'pinia';
import { computed, markRaw, watch } from 'vue';
import type { FolderGit, TaskRecord } from '../api/types.gen';
import { isOver } from '../lib/taskStatus';
import { useSse } from '../lib/useSse';
import { useShippingStore } from '../shipping/state';
import { call } from '../stores/call';
import { inWorkspace, useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useTaskStore } from '../stores/tasks';
import { useResource } from '../ui/resource';
import { useWhileSeen } from '../ui/whileSeen';
import { t } from '../i18n';

const EVERY_MS = 120_000;

/** One in which a branch is checked out. */
export type Repository = FolderGit & { branch: string };

/** From here on a number of commits takes the room of the mark beside it in the folded sidebar. */
export const MANY = 100;

/** The task that resolves the conflicts of a branch with its remote. */
export type SyncTask = Pick<TaskRecord, 'id' | 'status'>;

export const useBranchesStore = defineStore('branches', () => {
  const workspace = useOpenWorkspaceStore();
  // A failure is not shown: the stream brings the same list every few seconds.
  const folders = useResource(
    (signal) => (workspace.id ? call('GET /git/status', { signal }) : Promise.resolve([])),
    { forgetOn: [() => workspace.id] },
  );
  const repositories = computed(() => (folders.data.value ?? []).filter((f): f is Repository => f.is_git_repo && !!f.branch));

  const tasks = useTaskStore();
  const syncTask = (f: Repository): SyncTask | undefined => tasks.tasks.find((t) => t.syncs?.folder === f.path && !t.archived && !isOver(t));

  // The stream looks every few seconds only, and until then the counts are those from before the merge.
  watch(() => repositories.value.filter(syncTask).length, (now, before) => { if (now < before) void folders.reload(); });

  /** What the navigation says about commits that are not on both sides, and '' for none. */
  const words = computed(() => (repositories.value.some((f) => f.has_remote && (f.behind_count > 0 || f.ahead_count > 0)) ? t('Commits to sync') : ''));

  const { page: shipping } = useShippingStore();
  /** Follows them, and the checks of those that work lands on, for as long as the caller is there. */
  function follow() {
    useWhileSeen(shipping.reload, EVERY_MS);
    useSse({ url: () => inWorkspace('/git/stream'), listeners: { message: (data) => { folders.data.value = data as FolderGit[]; } } });
  }
  // Its parts are refs, which the store would take out.
  return { folders: markRaw(folders), repositories, syncTask, words, follow };
});
