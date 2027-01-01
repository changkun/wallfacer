<script setup lang="ts">
// The attempts that were given up, each folded: how it ended, what its agent said last, and what
// had happened.
import { computed } from 'vue';
import type { Task, TaskEvent } from '../../api/types';
import AgentText from '../../files/AgentText.vue';
import { t, tn } from '../../i18n';
import { cost, dateTime, instant } from '../../lib/format';
import { FAILURE, labelOf, TASK_STATUS } from '../../lib/labels';
import { useNow } from '../../lib/useNow';
import AppIcon from '../../ui/AppIcon.vue';
import { entriesOf } from './events';
import StoryLine from './StoryLine.vue';

const props = defineProps<{ task: Task; /** Of all attempts. */ events: TaskEvent[] }>();
const now = useNow();

const attempts = computed(() => (props.task.retry_history ?? []).map((a, i, all) => {
  const [from, to] = [instant(all[i - 1]?.retired_at) || 0, instant(a.retired_at)];
  return {
    n: i + 1, result: a.result,
    ended: a.status === 'failed' ? t('Failed: {0}', labelOf(FAILURE, a.failure_category, FAILURE.unknown) || FAILURE.unknown) : TASK_STATUS[a.status]?.label,
    facts: [tn(a.turns, '{0} turn', '{0} turns'), cost(a.cost_usd)].filter(Boolean),
    at: a.retired_at,
    entries: entriesOf(props.events.filter((e) => instant(e.created_at) >= from && instant(e.created_at) < to), a),
  };
}));
</script>

<template>
  <details v-for="a in attempts" :key="a.n" class="attempt">
    <summary>
      <span class="attempt__name">Attempt {{ a.n }} <span class="attempt__ended">{{ a.ended }}</span></span>
      <AppIcon class="attempt__opens" name="chevron-right" :size="12" />
      <span class="attempt__facts"><span v-for="f in a.facts" :key="f">{{ f }}</span><time>{{ dateTime(a.at, now) }}</time></span>
    </summary>
    <div class="attempt__body">
      <StoryLine v-for="e in a.entries" :key="e.id" :of="task.id" :entry="e" :time="dateTime(e.at, now)" />
      <AgentText v-if="a.result" class="attempt__result" :text="a.result" />
    </div>
  </details>
</template>

<style scoped>
.attempt > summary {
  display: flex;
  align-items: center;
  gap: 6px;
  min-height: max(var(--h-control), var(--touch));
  margin-inline: -8px;
  padding: 4px 8px;
  border-radius: var(--r-sm);
  color: var(--ink-3);
  list-style: none;
  cursor: pointer;
}
.attempt > summary::-webkit-details-marker {
  display: none;
}
.attempt > summary:hover {
  background: var(--bg-hover);
}
.attempt__opens {
  flex: none;
  color: var(--ink-4);
}
.attempt[open] > summary > .attempt__opens {
  rotate: 90deg;
}
.attempt__name {
  min-width: 0;
  color: var(--ink-2);
}
.attempt__ended {
  margin-left: 6px;
  color: var(--ink-3);
}
.attempt__facts {
  display: flex;
  flex: none;
  gap: 12px;
  margin-left: auto;
  font-size: var(--fs-sm);
  font-variant-numeric: tabular-nums;
}
.attempt__body {
  padding: 0 0 12px;
}
.attempt__result {
  padding: 6px 0;
}
@media (max-width: 480px) {
  .attempt__facts > span {
    display: none;
  }
}
</style>
