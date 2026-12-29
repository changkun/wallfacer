<script setup lang="ts">
// The last line of the steps after the work: how it ended.
import { computed } from 'vue';
import type { Task } from '../../api/types';
import { duration } from '../../lib/format';
import { FAILURE, labelOf } from '../../lib/labels';
import AppIcon from '../../ui/AppIcon.vue';
import type { IconName } from '../../ui/icons';

const props = defineProps<{ task: Task; /** How long the last turn took. */ took?: number }>();

const end = computed((): { icon: IconName; tone: string; text: string } | null => {
  const { status, failure_category: why } = props.task;
  switch (status) {
    case 'waiting':
      if (why) return { icon: why === 'stopped' ? 'stop' : 'alert', tone: 'neutral', text: labelOf(FAILURE, why, FAILURE.unknown) };
      return { icon: 'check', tone: 'ok', text: 'Finished' };
    case 'done': return { icon: 'check', tone: 'ok', text: 'Finished' };
    case 'failed': return { icon: 'close', tone: 'err', text: why ? `Failed: ${labelOf(FAILURE, why, FAILURE.unknown)}` : 'Failed' };
    case 'cancelled': return { icon: 'minus', tone: 'neutral', text: 'Cancelled' };
    default: return null;
  }
});
const time = computed(() => (props.took && props.took >= 1000 ? duration(Math.floor(props.took / 1000) * 1000) : ''));
</script>

<template>
  <p v-if="end" class="work-end" :class="`is-${end.tone}`">
    <span class="work-end__mark"><AppIcon :name="end.icon" :size="11" /></span>
    <span>{{ end.text }}</span>
    <span v-if="time" class="work-end__time">{{ time }}</span>
  </p>
</template>

<style scoped>
.work-end {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 28px;
  margin: 0;
  padding: 0 6px;
  font-size: var(--fs-base);
  font-weight: var(--fw-medium);
}
.work-end__mark {
  display: grid;
  place-items: center;
  width: 16px;
  height: 16px;
  margin-left: -1px;
  border-radius: 50%;
  background: var(--ink-4);
  color: var(--bg-card);
}
.is-ok > .work-end__mark {
  background: var(--ok);
}
.is-err > .work-end__mark {
  background: var(--err);
}
.work-end__time {
  margin-left: auto;
  color: var(--ink-3);
  font-size: var(--fs-sm);
  font-weight: 400;
  font-variant-numeric: tabular-nums;
}
</style>
