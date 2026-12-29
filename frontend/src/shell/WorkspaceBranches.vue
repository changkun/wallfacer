<script setup lang="ts">
// The branch of each folder of the workspace that is a git repository, how far
// it is from its remote, and what brings them together again.
import { computed, ref } from 'vue';
import LineQuestion from '../landing/LineQuestion.vue';
import AppIcon from '../ui/AppIcon.vue';
import type { IconName } from '../ui/icons';
import type { FolderGit } from '../api/types.gen';
import { useAction } from '../ui/action';
import { plural } from '../lib/format';
import { useSse } from '../lib/useSse';
import { useResource } from '../ui/resource';
import BranchMenu from './BranchMenu.vue';
import { call } from '../stores/call';
import { inWorkspace, useOpenWorkspaceStore } from '../stores/openWorkspace';
import { branchFact } from '../shipping/facts';
import { useShippingStore } from '../shipping/state';
import { useWhileSeen } from '../ui/whileSeen';

/** Folded, the sidebar has room only for what there is to do. */
defineProps<{ folded?: boolean }>();

/** One in which a branch is checked out. */
type Repository = FolderGit & { branch: string };

const workspace = useOpenWorkspaceStore();
// A failure is not shown: the stream below brings the same list every few seconds.
const folders = useResource((signal) => call('GET /git/status', { signal }), { forgetOn: [() => workspace.id] });
const repositories = computed(() => (folders.data.value ?? []).filter((f): f is Repository => f.is_git_repo && !!f.branch));
useSse({ url: () => inWorkspace('/git/stream'), listeners: { message: (data) => { folders.data.value = data as FolderGit[]; } } });

// The checks of the branch that work lands on. A branch that passes needs no sign.
const EVERY_MS = 120_000;
const { page: shipping } = useShippingStore();
useWhileSeen(shipping.reload, EVERY_MS);
function stateOf(f: Repository) {
  const repository = shipping.data.value?.repositories.find((r) => r.folder === f.path);
  const fact = repository && branchFact(repository);
  return fact?.dot === 'err' || fact?.dot === 'run' ? fact : undefined;
}

interface Operation { label: string; doing: string; icon: IconName; route: 'POST /git/sync' | 'POST /git/push' | 'POST /git/rebase-on-main'; done: string; failed: string }
const OPERATIONS = {
  sync: { label: 'Pull', doing: 'Pulling…', icon: 'down', route: 'POST /git/sync', done: 'is up to date with its remote', failed: 'was not pulled' },
  push: { label: 'Push', doing: 'Pushing…', icon: 'up', route: 'POST /git/push', done: 'was pushed', failed: 'was not pushed' },
  rebase: { label: 'Rebase', doing: 'Rebasing…', icon: 'branch', route: 'POST /git/rebase-on-main', done: 'was rebased', failed: 'was not rebased' },
} satisfies Record<string, Operation>;

interface Offer { id: keyof typeof OPERATIONS; commits: number; title: string }
/** What there is to do between a branch and its remote. Nothing is offered that would change nothing. */
function offered(f: Repository): Offer[] {
  if (!f.has_remote) return [];
  const of = repositories.value.length > 1 ? `${f.name}: ` : '';
  const all: Offer[] = [
    { id: 'sync', commits: f.behind_count, title: `${of}Pull ${plural(f.behind_count, 'commit')} from the remote` },
    { id: 'push', commits: f.ahead_count, title: `${of}Push ${plural(f.ahead_count, 'commit')} to the remote` },
  ];
  if (f.main_branch && f.branch !== f.main_branch) {
    all.push({ id: 'rebase', commits: f.behind_main_count ?? 0, title: `${of}Rebase ${f.branch} on ${f.main_branch}, which has ${plural(f.behind_main_count ?? 0, 'new commit')}` });
  }
  return all.filter((o) => o.commits > 0);
}

/** The operation that a folder is at. */
const at = ref<Record<string, keyof typeof OPERATIONS>>({});
const isAt = (f: Repository, o: Offer) => operation.busy(f.path) && at.value[f.path] === o.id;
const operation = useAction(async (f: Repository, id: keyof typeof OPERATIONS) => {
  at.value[f.path] = id;
  try {
    await call(OPERATIONS[id].route, { body: { workspace: f.path } });
  } finally {
    await folders.reload();
  }
}, {
  failed: 'Git changed nothing.',
  done: (_, f, id) => `${f.branch} ${OPERATIONS[id].done}.`,
  key: (f) => f.path,
});
</script>

<template>
  <ul v-if="repositories.length" class="branches" :class="{ 'branches--folded': folded }" aria-label="Branches">
    <li v-for="f in repositories" :key="f.path">
      <BranchMenu
        v-if="!folded"
        :folder="f.path" :branch="f.branch" :label="repositories.length > 1 ? `${f.name}: ${f.branch}` : f.branch"
        :state="stateOf(f)" @changed="folders.reload()"
      />
      <div v-if="offered(f).length" class="branch-offers">
        <button
          v-for="o in offered(f)" :key="o.id" type="button" class="branch-offer" :title="o.title" :aria-label="o.title"
          :disabled="operation.busy(f.path)" @click="operation.run(f, o.id)"
        >
          <AppIcon :name="isAt(f, o) ? 'spinner' : OPERATIONS[o.id].icon" :size="14" />
          <span v-if="!folded" class="branch-offer__what">{{ isAt(f, o) ? OPERATIONS[o.id].doing : OPERATIONS[o.id].label }}</span>
          <span class="branch-offer__commits">{{ o.commits }}</span>
        </button>
      </div>
      <LineQuestion v-if="!folded" class="branch-question" :folder="f.path" />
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
  flex-wrap: wrap;
  align-items: center;
  gap: 4px;
  min-width: 0;
}
/* Commits that wait to be exchanged are the one thing of color at the top of the sidebar, so
   that nobody works on without them. */
.branch-offers {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  flex-basis: 100%;
  padding: 2px 6px 6px;
}
.branch-offer {
  /* Two stand side by side. A third one, which has the longest word, gets a line of its own. */
  flex: 1 1 88px;
  display: flex;
  align-items: center;
  gap: 7px;
  height: 30px;
  min-width: 0;
  padding: 0 6px 0 9px;
  border: none;
  border-radius: var(--r-sm);
  background: var(--gold);
  color: var(--gold-fg);
  font: var(--fw-medium) var(--fs-base) / 1 var(--font-sans);
  cursor: pointer;
  transition: background var(--dur-hover);
}
.branch-offer:hover {
  background: color-mix(in srgb, var(--gold) 86%, var(--gold-fg));
}
.branch-offer:disabled {
  cursor: default;
}
.branch-offer__what {
  flex: 1;
  text-align: left;
}
.branch-offer__commits {
  min-width: 20px;
  padding: 0 6px;
  border-radius: var(--r-xs);
  background: color-mix(in srgb, var(--gold-fg) 15%, transparent);
  font-size: var(--fs-sm);
  line-height: 18px;
  font-variant-numeric: tabular-nums;
  text-align: center;
}
.branches--folded {
  padding: 4px 0 0;
}
.branches--folded .branch-offers {
  flex-direction: column;
  padding: 0 2px 4px;
}
.branches--folded .branch-offer {
  flex: none;
  flex-direction: column;
  justify-content: center;
  gap: 3px;
  height: auto;
  padding: 6px 0;
}
.branch-question {
  flex-basis: 100%;
  padding: 0 8px 6px 10px;
}
</style>
