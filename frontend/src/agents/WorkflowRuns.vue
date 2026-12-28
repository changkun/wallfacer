<script setup lang="ts">
// The tasks that a workflow or an agent has worked on, the newest first. One of a workflow is
// put on its drawing; one of an agent opens.
import { computed, ref } from 'vue';
import { RouterLink } from 'vue-router';
import type { Task } from '../api/types';
import { ago, cost, dateTime, instant, plural } from '../lib/format';
import { TASK_STATUS } from '../lib/labels';
import { taskLink } from '../lib/links';
import { useNow } from '../lib/useNow';
import { useTaskStore } from '../stores/tasks';
import { taskName } from '../task/dependencies';
import { isWorking } from '../task/open/live';
import AppIcon from '../ui/AppIcon.vue';
import { USUAL } from './definitions';

const props = defineProps<{
  workflow: string;
  /** The one that is on the drawing. Without it, a press opens the task. */
  shown?: string;
}>();
const emit = defineEmits<{ show: [task: string] }>();

const FIRST = 8;
const tasks = useTaskStore();
const now = useNow();
const all = computed(() => tasks.tasks
  .filter((t) => t.kind !== 'routine' && t.steps?.length && (t.flow_id || USUAL) === props.workflow)
  .sort((a, b) => instant(b.created_at) - instant(a.created_at)));
const every = ref(false);
const listed = computed(() => (every.value ? all.value : all.value.slice(0, FIRST)));
const facts = (t: Task) => [ago(t.updated_at, now.value), t.usage.cost_usd && cost(t.usage.cost_usd)].filter(Boolean).join(' · ');
</script>

<template>
  <section class="runs" aria-label="Runs">
    <h2>Runs</h2>
    <p v-if="!all.length" class="runs__none">{{ tasks.loaded ? 'No task has used it yet.' : '' }}</p>
    <ul v-else class="card">
      <li v-for="t in listed" :key="t.id" :class="{ on: t.id === shown }">
        <component
          :is="shown === undefined ? RouterLink : 'button'" v-bind="shown === undefined ? { to: taskLink(t.id) } : { type: 'button', 'aria-pressed': t.id === shown }"
          class="runs__run" @click="shown !== undefined && emit('show', t.id)"
        >
          <span class="runs__name">{{ taskName(t) }}</span>
          <span class="runs__facts" :title="dateTime(t.updated_at, now)">{{ facts(t) }}</span>
          <span class="state" :class="[`state-${TASK_STATUS[t.status].tone}`, { pulse: isWorking(t) }]">{{ TASK_STATUS[t.status].label }}</span>
        </component>
        <RouterLink v-if="shown !== undefined" class="icon-btn sm" :to="taskLink(t.id)" :aria-label="`Open “${taskName(t)}”`" title="Open the task"><AppIcon name="forward" :size="13" /></RouterLink>
      </li>
    </ul>
    <button v-if="listed.length < all.length" type="button" class="btn quiet at-edge" @click="every = true">Show all {{ plural(all.length, 'run') }}</button>
  </section>
</template>

<style scoped>
.runs {
  margin-top: 28px;
}
.runs > h2 {
  margin: 0 0 8px;
  font-size: var(--fs-md);
  font-weight: var(--fw-medium);
}
.runs__none {
  margin: 0;
  font-size: var(--fs-base);
  color: var(--ink-3);
}
.runs > ul {
  margin: 0;
  padding: 0;
  list-style: none;
}
.runs > ul > li {
  display: flex;
  align-items: center;
  padding-right: 8px;
}
.runs > ul > li + li {
  border-top: 1px solid var(--rule);
}
.runs > ul > li:hover {
  background: var(--bg-hover);
}
.runs > ul > li.on {
  background: var(--bg-active);
}
.runs__run {
  flex: 1;
  display: flex;
  align-items: center;
  gap: 12px;
  min-width: 0;
  padding: 9px 6px 9px 14px;
  border: none;
  background: none;
  color: var(--ink);
  font: inherit;
  font-size: var(--fs-base);
  text-align: left;
  text-decoration: none;
  cursor: pointer;
}
.runs__name {
  flex: 1;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.runs__facts {
  flex: none;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.runs__run > .state {
  min-width: 84px;
}
.runs > .btn {
  margin-top: 6px;
}
</style>
