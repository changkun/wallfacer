<script setup lang="ts">
// The tasks that came of a workflow, an agent or a routine, the newest first. One of a workflow
// is put on its drawing; any other opens.
import { computed, ref } from 'vue';
import { RouterLink } from 'vue-router';
import type { Task } from '../api/types';
import { t } from '../i18n';
import { ago, cost, dateTime, instant } from '../lib/format';
import { TASK_STATUS } from '../lib/labels';
import { taskLink } from '../lib/links';
import { useNow } from '../lib/useNow';
import { useTaskStore } from '../stores/tasks';
import AppIcon from '../ui/AppIcon.vue';
import StateGlyph from '../ui/StateGlyph.vue';
import { taskName } from './dependencies';

const props = withDefaults(defineProps<{
  runs: Task[];
  title?: string;
  /** So many are there at first. */
  first?: number;
  /** The one that is on the drawing. Without it, a press opens the task. */
  shown?: string;
}>(), { title: t('Runs'), first: 8, shown: undefined });
const emit = defineEmits<{ show: [task: string] }>();

const tasks = useTaskStore();
const now = useNow();
const all = computed(() => [...props.runs].sort((a, b) => instant(b.created_at) - instant(a.created_at)));
const every = ref(false);
const listed = computed(() => (every.value ? all.value : all.value.slice(0, props.first)));
const facts = (t: Task) => [ago(t.updated_at, now.value), t.usage.cost_usd && cost(t.usage.cost_usd)].filter(Boolean).join(' · ');
</script>

<template>
  <section class="group runs" :aria-label="title">
    <header class="group-head"><h2>{{ title }}</h2></header>
    <p v-if="!all.length" class="runs__none">{{ tasks.loaded ? t('No runs yet') : '' }}</p>
    <ul v-else class="rows">
      <li v-for="run in listed" :key="run.id" :class="{ on: run.id === shown }">
        <component
          :is="shown === undefined ? RouterLink : 'button'" v-bind="shown === undefined ? { to: taskLink(run.id) } : { type: 'button', 'aria-pressed': run.id === shown }"
          class="runs__run" @click="shown !== undefined && emit('show', run.id)"
        >
          <StateGlyph :glyph="TASK_STATUS[run.status].glyph" :label="TASK_STATUS[run.status].label" :size="14" />
          <span class="runs__name">{{ taskName(run) }}</span>
          <span class="runs__facts" :title="dateTime(run.updated_at, now)">{{ facts(run) }}</span>
        </component>
        <RouterLink v-if="shown !== undefined" class="icon-btn sm" :to="taskLink(run.id)" :aria-label="t('Open “{0}”', taskName(run))" title="Open task"><AppIcon name="forward" :size="13" /></RouterLink>
      </li>
    </ul>
    <button v-if="listed.length < all.length" type="button" class="btn quiet" :aria-label="tn(all.length, 'All {0} run', 'All {0} runs')" @click="every = true">All</button>
  </section>
</template>

<style scoped>
.runs {
  margin-top: 32px;
}
.runs__none {
  margin: 0;
  padding: 0 14px;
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
  border-radius: var(--r-sm);
}
.runs > ul > li:hover {
  background: var(--bg-hover);
}
.runs > ul > li.on {
  background: var(--bg-active);
}
.runs > ul > li > .icon-btn {
  margin-right: 8px;
}
.runs__run {
  flex: 1;
  display: flex;
  align-items: center;
  gap: var(--gap-inline);
  min-width: 0;
  min-height: var(--h-control);
  padding: 0 14px;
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
  color: var(--ink-3);
}
.runs > .btn {
  margin: 4px 0 0 calc(14px - var(--beside));
}
</style>
