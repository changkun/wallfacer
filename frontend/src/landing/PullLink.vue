<script setup lang="ts">
// The number of a pull request, which opens it on GitHub. It can stand on a card or in a row that
// opens something else with a press anywhere, so it lies above that.
import type { PullState } from '../api/types.gen';
import AppIcon from '../ui/AppIcon.vue';
import type { TaskPullRef } from './pulls';

defineProps<{ pull: Pick<TaskPullRef, 'number' | 'url' | 'state'>; /** Its state is said beside it. */ plain?: boolean }>();
const STATE: Record<PullState, string> = { open: 'pull-link__mark--open', merged: 'pull-link__mark--merged', closed: 'pull-link__mark--closed' };
</script>

<template>
  <a class="pull-link reach" :href="pull.url || undefined" target="_blank" rel="noopener" draggable="false" :aria-label="t('Pull request #{0} on GitHub', pull.number)">
    <AppIcon v-if="!plain" :class="STATE[pull.state]" :name="pull.state === 'merged' ? 'merge' : 'pull'" :size="12" />#{{ pull.number }}
  </a>
</template>

<style scoped>
.pull-link {
  position: relative;
  z-index: 1;
  display: inline-flex;
  flex: none;
  align-items: center;
  gap: 4px;
  color: inherit;
  font-variant-numeric: tabular-nums;
  text-decoration: none;
}
.pull-link:hover {
  color: var(--ink);
  text-decoration: underline;
  text-underline-offset: 3px;
}
.pull-link__mark--open {
  color: var(--ok);
}
.pull-link__mark--merged {
  color: var(--purple);
}
.pull-link__mark--closed {
  color: var(--err);
}
</style>
