<script setup lang="ts">
// What brings a branch and that of its remote together, with the number of commits on each side.
// A conflict is the work of a task. Until that is over the button leads to it, so that what the
// agent does, and what it asks, is one press away.
import { computed } from 'vue';
import { RouterLink } from 'vue-router';
import { t, tn } from '../i18n';
import { taskLink } from '../lib/links';
import { isWorking } from '../lib/taskStatus';
import AppIcon from '../ui/AppIcon.vue';
import { MANY, type Repository, type SyncTask } from './branches';

const props = defineProps<{
  repository: Repository;
  /** What the branch is called here. */
  name: string;
  /** The task that resolves a conflict. */
  task?: SyncTask;
  /** Whether git is at it now. */
  syncing: boolean;
  disabled: boolean;
  folded?: boolean;
}>();
defineEmits<{ sync: [] }>();

const ahead = computed(() => props.repository.ahead_count);
const behind = computed(() => props.repository.behind_count);
const works = computed(() => !!props.task && isWorking(props.task));
const title = computed(() => {
  if (props.task) return works.value ? t('An agent is resolving conflicts in {0}', props.name) : t('Review the conflicts in {0}', props.name);
  const steps = [behind.value && tn(behind.value, 'pull {0} commit', 'pull {0} commits'), ahead.value && tn(ahead.value, 'push {0} commit', 'push {0} commits')].filter(Boolean);
  return steps.length ? t('Sync {0}: {1}', props.name, steps.join(t(', '))) : t('Sync {0}', props.name);
});
</script>

<template>
  <RouterLink v-if="task" :to="taskLink(task.id)" class="btn sm branch-step branch-sync" :title="title" :aria-label="title">
    <AppIcon v-if="works || folded" :name="works ? 'spinner' : 'eye'" :size="folded ? 14 : 12" />
    <span v-if="!folded">{{ works ? t('Resolving') : t('Review') }}</span>
  </RouterLink>
  <button v-else type="button" class="btn sm branch-step branch-sync" :title="title" :aria-label="title" :disabled="disabled" @click="$emit('sync')">
    <template v-if="folded">
      <AppIcon v-if="syncing || behind + ahead < MANY" :name="syncing ? 'spinner' : 'refresh'" :size="13" />
      <span v-if="!syncing" class="branch-commits">{{ behind + ahead }}</span>
    </template>
    <template v-else-if="syncing">
      <AppIcon name="spinner" :size="12" />
      <span>Syncing</span>
    </template>
    <template v-else>
      <span>Sync</span>
      <span v-if="behind" class="branch-commits"><AppIcon name="down" :size="11" />{{ behind }}</span>
      <span v-if="ahead" class="branch-commits"><AppIcon name="up" :size="11" />{{ ahead }}</span>
    </template>
  </button>
</template>

<style scoped>
/* A color that nothing else has, so that nobody works on without the commits that wait. */
.btn.branch-sync {
  background: var(--exchange);
  color: var(--exchange-fg);
}
.btn.branch-sync:hover:not(:disabled) {
  background: color-mix(in srgb, var(--exchange) 86%, var(--exchange-fg));
}
.branch-commits {
  display: inline-flex;
  align-items: center;
  font-variant-numeric: tabular-nums;
}
</style>
