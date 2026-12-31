<script setup lang="ts">
// The tasks that are on their way, whatever workflow they run: those that an agent works on with
// who that is, and after them those that wait for the person. The board has the rest.
import { computed } from 'vue';
import type { Task } from '../api/types';
import { fromServer, t } from '../i18n';
import { listed } from '../lib/format';
import { TASK_STATUS } from '../lib/labels';
import { BOARD, taskLink } from '../lib/links';
import { taskName } from '../task/dependencies';
import { useAgentsStore } from '../stores/agents';
import { doingNow, useWorkNow } from '../task/now';
import StateGlyph from '../ui/StateGlyph.vue';
import { nameOf, USUAL, type Definitions } from './definitions';
import PageSection from './PageSection.vue';
import { stateOf } from '../task/state';

const props = defineProps<{ of: Definitions; /** The short name of the workflow for new tasks. */ usual: string }>();
const MOST = 5;

const { needs, atWork } = useWorkNow();
const working = useAgentsStore();
const all = computed(() => [...atWork.value, ...needs.value]);
const shown = computed(() => all.value.slice(0, MOST));

const workflowOf = (task: Task) => task.flow_id || USUAL;
const several = computed(() => new Set(all.value.map(workflowOf)).size > 1);

const titleOf = (slug: string) => props.of.agents.find((a) => a.slug === slug)?.title;
/** Who has it now: the agents whose turn has not ended, what is done with it between two turns, or the person. */
function whoHas(task: Task): string {
  if (task.status === 'failed') return TASK_STATUS.failed.label;
  if (task.status === 'waiting') return t('Waits for you');
  const agents = task.status === 'committing' ? [] : (task.steps ?? []).filter((s) => !s.outcome).map((s) => fromServer(s.name ?? '') || titleOf(s.agent) || s.agent);
  return listed(agents) || doingNow(task, working.actions.get(task.id)).text;
}
/** Which workflow it runs is said only beside others, and of one that does not run the usual one. */
const factsOf = (task: Task) => [several.value && workflowOf(task) !== props.usual && nameOf(props.of, workflowOf(task)), whoHas(task)].filter(Boolean).join(' · ');
</script>

<template>
  <PageSection v-if="all.length" title="Current tasks">
    <ul class="rows current-tasks">
      <li v-for="t in shown" :key="t.id">
        <RouterLink class="row clickable current-tasks__task" :to="taskLink(t.id)">
          <span class="current-tasks__state"><StateGlyph :glyph="stateOf(t).glyph" :label="stateOf(t).label" :size="14" /></span>
          <span class="current-tasks__name">{{ taskName(t) }}</span>
          <span class="current-tasks__facts">{{ factsOf(t) }}</span>
        </RouterLink>
      </li>
      <li v-if="all.length > shown.length">
        <RouterLink class="row clickable current-tasks__task current-tasks__more" :to="BOARD">{{ all.length - shown.length }} more</RouterLink>
      </li>
    </ul>
  </PageSection>
</template>

<style scoped>
.current-tasks {
  margin: 0;
  padding: 0;
  list-style: none;
}
.current-tasks__task {
  --mark: 20px; /* as wide as the marks of the rows above */
  gap: var(--gap-inline);
  color: inherit;
  font-size: var(--fs-base);
  text-decoration: none;
}
.current-tasks__state {
  display: grid;
  flex: none;
  place-items: center;
  width: var(--mark);
}
.current-tasks__name {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.current-tasks__facts {
  flex: none;
  margin-left: auto;
  padding-left: 12px;
  color: var(--ink-3);
}
.current-tasks__more {
  padding-left: calc(14px + var(--mark) + var(--gap-inline));
  color: var(--ink-3);
}
</style>
