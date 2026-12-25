<script setup lang="ts">
// The branch of each folder of the workspace that is a git repository, how far
// it is from its remote, and what brings them together again.
import { computed } from 'vue';
import { api, ApiError } from '../api/client';
import AppIcon from '../ui/AppIcon.vue';
import { useAction } from '../ui/action';
import { plural } from '../lib/format';
import { useSse } from '../lib/useSse';
import { useResource } from '../ui/resource';
import BranchMenu from './BranchMenu.vue';
import { inWorkspace, useOpenWorkspaceStore } from '../stores/openWorkspace';
import { branchFact } from '../shipping/facts';
import { useShippingStore } from '../shipping/state';
import { useWhileSeen } from '../shipping/whileSeen';

/** One folder, as …/git/status reports it. */
interface Folder {
  path: string;
  name: string;
  is_git_repo: boolean;
  branch: string;
  has_remote: boolean;
  ahead_count: number;
  behind_count: number;
  main_branch?: string;
  behind_main_count?: number;
}

const workspace = useOpenWorkspaceStore();
// A failure is not shown: the stream below brings the same list every few seconds.
const folders = useResource((signal) => api<Folder[] | null>('GET', inWorkspace('/git/status'), undefined, signal), { forgetOn: [() => workspace.id] });
const repositories = computed(() => (folders.data.value ?? []).filter((f) => f.is_git_repo && f.branch));
useSse({ url: () => inWorkspace('/git/stream'), listeners: { message: (data) => { folders.data.value = data as Folder[] | null; } } });

// The checks of the branch that work lands on. A branch that passes needs no sign.
const EVERY_MS = 120_000;
const { page: shipping } = useShippingStore();
useWhileSeen(shipping.reload, EVERY_MS);
function stateOf(f: Folder) {
  const repository = shipping.data.value?.repositories.find((r) => r.folder === f.path);
  const fact = repository && branchFact(repository);
  return fact?.dot === 'err' || fact?.dot === 'run' ? fact : undefined;
}

interface Operation { label: string; path: string; done: string; failed: string }
const OPERATIONS = {
  sync: { label: 'Pull', path: '/git/sync', done: 'is up to date with its remote', failed: 'was not pulled' },
  push: { label: 'Push', path: '/git/push', done: 'was pushed', failed: 'was not pushed' },
  rebase: { label: 'Rebase', path: '/git/rebase-on-main', done: 'was rebased', failed: 'was not rebased' },
} satisfies Record<string, Operation>;

function offered(f: Folder): { id: keyof typeof OPERATIONS; title: string }[] {
  if (!f.has_remote) return [];
  const all: { id: keyof typeof OPERATIONS; title: string }[] = [];
  if (f.behind_count > 0) all.push({ id: 'sync', title: `Pull ${plural(f.behind_count, 'commit')} from the remote` });
  if (f.ahead_count > 0) all.push({ id: 'push', title: `Push ${plural(f.ahead_count, 'commit')} to the remote` });
  if (f.main_branch && f.branch !== f.main_branch) {
    const behind = f.behind_main_count ? `, which has ${plural(f.behind_main_count, 'new commit')}` : '';
    all.push({ id: 'rebase', title: `Rebase ${f.branch} on ${f.main_branch}${behind}` });
  }
  return all;
}

const operation = useAction(async (f: Folder, id: keyof typeof OPERATIONS) => {
  try {
    await api('POST', inWorkspace(OPERATIONS[id].path), { workspace: f.path });
  } catch (e) {
    throw withTasks(e);
  } finally {
    await folders.reload();
  }
}, {
  failed: 'Git changed nothing.',
  done: (_, f, id) => `${f.branch} ${OPERATIONS[id].done}.`,
  key: (f) => f.path,
});

/** Tasks that need the folder as it is keep git from changing it; the person needs their names. */
function withTasks(e: unknown): unknown {
  const blocking = e instanceof ApiError && e.details.blocking_tasks;
  if (!Array.isArray(blocking) || blocking.length === 0) return e;
  const names = blocking.map((t: { id: string; title?: string }) => t.title || t.id.slice(0, 8));
  return new Error(`${(e as ApiError).message} (${names.join(', ')})`);
}
</script>

<template>
  <ul v-if="repositories.length" class="branches" aria-label="Branches">
    <li v-for="f in repositories" :key="f.path">
      <BranchMenu
        :folder="f.path" :branch="f.branch" :label="repositories.length > 1 ? `${f.name}: ${f.branch}` : f.branch"
        :state="stateOf(f)" @changed="folders.reload()"
      />
      <span v-if="f.behind_count > 0" class="branch-count" :title="`${plural(f.behind_count, 'commit')} behind the remote`">
        <AppIcon name="down" :size="10" />{{ f.behind_count }}
      </span>
      <span v-if="f.ahead_count > 0" class="branch-count" :title="`${plural(f.ahead_count, 'commit')} ahead of the remote`">
        <AppIcon name="up" :size="10" />{{ f.ahead_count }}
      </span>
      <button
        v-for="o in offered(f)" :key="o.id" type="button" class="btn quiet" :title="o.title"
        :disabled="operation.busy(f.path)" @click="operation.run(f, o.id)"
      >{{ OPERATIONS[o.id].label }}</button>
    </li>
  </ul>
</template>

<style scoped>
.branches {
  display: flex;
  flex-direction: column;
  gap: 2px;
  margin: 0;
  padding: 4px 2px 0;
  list-style: none;
}
.branches li {
  display: flex;
  align-items: center;
  gap: 4px;
  min-width: 0;
}
.branch-count {
  display: inline-flex;
  align-items: center;
  gap: 1px;
  flex: none;
  font: var(--fw-medium) var(--fs-10) / 1 var(--font-sans);
  font-variant-numeric: tabular-nums;
  color: var(--ink-3);
}
.branches .btn {
  height: 22px;
  padding: 0 8px;
  font-size: var(--fs-10);
}
</style>
