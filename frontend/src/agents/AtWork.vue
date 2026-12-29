<script setup lang="ts">
// What of a workflow is with whom now: for each of its agents the task that it works on, and for
// the person the one that waits longest. How many more there are is said after it.
import { computed } from 'vue';
import type { Flow, Task } from '../api/types';
import { TASK_STATUS } from '../lib/labels';
import { taskLink } from '../lib/links';
import { taskName } from '../task/dependencies';
import { useWorkNow } from '../task/now';
import StateGlyph from '../ui/StateGlyph.vue';
import { isAt, runsOf } from './usage';
import { agentOf, stagesOf } from './workflow';

const props = defineProps<{ flow: Flow }>();
const { needs, atWork } = useWorkNow();

const holders = computed(() => {
  const running = runsOf(atWork.value, props.flow.slug);
  const all: { id: string; name: string; tasks: Task[] }[] = [
    ...stagesOf(props.flow.steps).flat().map((s) => ({ id: s.agent, name: agentOf(s), tasks: running.filter((t) => isAt(t, s.agent)) })),
    { id: ':you', name: 'You', tasks: runsOf(needs.value, props.flow.slug) },
  ];
  return all.filter((h) => h.tasks.length);
});
</script>

<template>
  <ul v-if="holders.length" class="rows at-work" aria-label="Current tasks">
    <li v-for="{ id, name, tasks: [first, ...more] } in holders" :key="id">
      <RouterLink class="row clickable at-work__task" :to="taskLink(first.id)">
        <StateGlyph :glyph="TASK_STATUS[first.status].glyph" :label="TASK_STATUS[first.status].label" :size="13" />
        <span class="at-work__name">{{ taskName(first) }}</span>
        <span v-if="more.length" class="at-work__more" :title="more.map(taskName).join('\n')">+{{ more.length }}</span>
        <span class="at-work__who">{{ name }}</span>
      </RouterLink>
    </li>
  </ul>
</template>

<style scoped>
.at-work {
  margin: 0;
  padding: 0;
  list-style: none;
}
.at-work__task {
  color: var(--ink-2);
  font-size: var(--fs-base);
  text-decoration: none;
}
.at-work__name {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.at-work__more {
  margin-left: calc(var(--gap-inline) - var(--gap-row));
}
.at-work__more,
.at-work__who {
  flex: none;
  color: var(--ink-3);
}
.at-work__who {
  margin-left: auto;
}
</style>
