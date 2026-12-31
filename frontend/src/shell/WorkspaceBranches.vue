<script setup lang="ts">
// The branch of each folder of the workspace that is a git repository, how far
// it is from its remote, and what brings them together again.
import { computed, ref } from 'vue';
import LineQuestion from '../landing/LineQuestion.vue';
import { useSync } from '../landing/sync';
import AppIcon from '../ui/AppIcon.vue';
import BranchMenu from './BranchMenu.vue';
import SyncButton from './SyncButton.vue';
import { call } from '../stores/call';
import { branchFact } from '../shipping/facts';
import { useShippingStore } from '../shipping/state';
import { MANY, useBranchesStore, type Repository } from './branches';
import { t, tn } from '../i18n';

/** Folded, the sidebar has room only for what there is to do. */
const props = defineProps<{ folded?: boolean }>();

const branches = useBranchesStore();
branches.follow();
const repositories = computed(() => branches.repositories);

// The checks of the branch that work lands on. A branch that passes needs no sign.
const { page: shipping } = useShippingStore();
function stateOf(f: Repository) {
  const repository = shipping.data.value?.repositories.find((r) => r.folder === f.path);
  const fact = repository && branchFact(repository);
  return fact?.dot === 'err' || fact?.dot === 'run' ? fact : undefined;
}

type Operation = 'sync' | 'rebase';
const ROUTES = { sync: 'POST /git/sync', rebase: 'POST /git/rebase-on-main' } as const;

/** The operation that a person has started here with a folder. */
const started = ref<Record<string, Operation>>({});
const operation = useSync(async (f: Repository, what: Operation) => {
  started.value[f.path] = what;
  try {
    return await call(ROUTES[what], { body: { workspace: f.path } });
  } finally {
    await branches.folders.reload();
    delete started.value[f.path];
  }
}, { failed: (_, what) => (what === 'sync' ? t('Sync failed.') : t('Rebase failed.')), key: (f) => f.path });

/** What git does with a folder now, by this page or another one. */
const under = (f: Repository): Operation | undefined => started.value[f.path] ?? (f.syncing ? 'sync' : undefined);

const isApart = (f: Repository) => !!branches.syncTask(f) || (f.has_remote && (f.behind_count > 0 || f.ahead_count > 0 || under(f) === 'sync'));
const isBehindMain = (f: Repository) => !branches.syncTask(f) && f.has_remote && !!f.main_branch && f.branch !== f.main_branch && f.behind_main_count > 0;

const shown = computed(() => (props.folded ? repositories.value.filter((f) => isApart(f) || isBehindMain(f)) : repositories.value));

const nameOf = (f: Repository) => (repositories.value.length > 1 ? t('{0} of {1}', { as: 'branch' }, f.branch, f.name) : f.branch);
const rebaseTitle = (f: Repository) => (
  tn(f.behind_main_count, 'Rebase {1} on {2}, which has {0} new commit', 'Rebase {1} on {2}, which has {0} new commits', nameOf(f), f.main_branch));
</script>

<template>
  <ul v-if="shown.length" class="branches" :class="{ 'branches--folded': folded }" aria-label="Branches">
    <li v-for="f in shown" :key="f.path">
      <BranchMenu
        v-if="!folded"
        :folder="f.path" :branch="f.branch" :label="repositories.length > 1 ? `${f.name}: ${f.branch}` : f.branch"
        :state="stateOf(f)" @changed="branches.folders.reload()"
      />
      <SyncButton
        v-if="isApart(f)" :repository="f" :name="nameOf(f)" :task="branches.syncTask(f)" :folded="folded"
        :syncing="under(f) === 'sync'" :disabled="!!under(f)" @sync="operation.run(f, 'sync')"
      />
      <button
        v-if="isBehindMain(f)" type="button" class="btn quiet lead branch-step branch-rebase" :title="rebaseTitle(f)" :aria-label="rebaseTitle(f)"
        :disabled="!!under(f)" @click="operation.run(f, 'rebase')"
      >
        <AppIcon v-if="!folded || under(f) === 'rebase' || f.behind_main_count < MANY" :name="under(f) === 'rebase' ? 'spinner' : 'branch'" :size="12" />
        <span v-if="!folded">{{ under(f) === 'rebase' ? t('Rebasing') : t('Rebase') }}</span>
        <span class="branch-commits">{{ f.behind_main_count }}</span>
      </button>
      <LineQuestion v-if="!folded" class="branch-question" :folder="f.path" :synced="isApart(f) ? f.branch : undefined" />
    </li>
  </ul>
</template>

<style scoped>
.branches {
  display: flex;
  flex-direction: column;
  gap: 2px;
  margin: 0;
  padding: 0;
  list-style: none;
}
.branches li {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px;
  min-width: 0;
}
/* Commits that wait stand on the line of their branch. */
.btn.branch-step {
  gap: 5px;
  min-width: 0;
  font-size: var(--fs-xs);
}
.btn.branch-rebase {
  margin: 2px var(--row-reach) 6px;
}
.branch-commits {
  display: inline-flex;
  align-items: center;
  font-variant-numeric: tabular-nums;
}
.branches--folded {
  width: calc(var(--rail-w-fold) - 16px);
  padding: 4px 0 0;
}
.branches--folded li {
  flex-direction: column;
  align-items: stretch;
  gap: 6px;
  padding: 0 0 4px;
}
/* As wide as the marks of the pages below it, with the number beside its own mark. One of three
   digits stands alone. */
.branches--folded .btn.branch-step {
  gap: 4px;
  margin: 0;
  padding: 0;
}
.branch-question {
  flex-basis: 100%;
  padding: 0 var(--row-reach) 6px;
}
/* Lower than the branch, so that the line stays when the button comes. */
@media (max-width: 860px) {
  .branches {
    --h-control-sm: 28px;
    --beside: 10px;
  }
}
@media (min-width: 861px) {
  .branches {
    --h-control-sm: 20px;
    --beside: 7px;
  }
}
</style>
