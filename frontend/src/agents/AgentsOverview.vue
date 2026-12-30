<script setup lang="ts">
// Who does the work: the workflows with what happens to a task in each, first the one that takes
// new tasks, then the person's own agents, and last the tasks that are on their way. Those come
// and go, and move nothing at the end of the page.
import { computed } from 'vue';
import type { Agent, Flow } from '../api/types';
import { agentLink, newLink, workflowLink } from '../lib/links';
import { useTaskStore } from '../stores/tasks';
import MarkTile from '../ui/MarkTile.vue';
import PageFrame from '../ui/PageFrame.vue';
import { aloneIn, flowOf, ownAgents, USUAL } from './definitions';
import { markOf } from './marks';
import CurrentTasks from './CurrentTasks.vue';
import OverviewRow from './OverviewRow.vue';
import PageSection from './PageSection.vue';
import { lastRunOf, lastRunOfAgent } from './usage';
import { inWords } from './workflow';

const props = defineProps<{
  agents: Agent[];
  flows: Flow[];
  /** The short name of the workflow for new tasks. */
  usual: string;
}>();

const tasks = useTaskStore();
/** The tasks of a workflow that is gone run the usual one of Wallfacer. */
const takes = computed(() => flowOf(props, props.usual) ?? flowOf(props, USUAL));
const workflows = computed(() => [...(takes.value ? [takes.value] : []), ...props.flows.filter((f) => f !== takes.value)]);
const own = computed(() => ownAgents(props.agents));

const linkOf = ({ slug }: Flow) => (aloneIn(slug) ? agentLink(aloneIn(slug)) : workflowLink(slug));
</script>

<template>
  <PageFrame title="Agents">
    <PageSection title="Workflows" :add="{ label: t('New workflow'), to: newLink('workflow') }">
      <ul class="rows overview__rows">
        <OverviewRow v-for="f in workflows" :key="f.slug" :to="linkOf(f)" :name="f.name || f.slug" :note="f === takes ? t('Default') : undefined" :run="lastRunOf(tasks.tasks, f.slug)" :title="inWords(f)">
          <template #mark><MarkTile name="" icon="graph" quiet :size="20" /></template>
          {{ inWords(f) }}
        </OverviewRow>
      </ul>
    </PageSection>
    <PageSection title="All agents" :add="{ label: t('New agent'), to: newLink('agent') }">
      <p v-if="!own.length" class="overview__none">No agents yet</p>
      <ul v-else class="rows overview__rows">
        <OverviewRow v-for="a in own" :key="a.slug" :to="agentLink(a.slug)" :name="a.title || a.slug" :run="lastRunOfAgent(tasks.tasks, a.slug)" :title="a.description">
          <template #mark><MarkTile v-bind="markOf(a, a.title || a.slug)" :size="20" /></template>
          {{ a.description }}
        </OverviewRow>
      </ul>
    </PageSection>
    <CurrentTasks :of="{ agents, flows }" :usual="takes?.slug ?? usual" />
  </PageFrame>
</template>

<style scoped>
.overview__rows {
  margin: 0;
  padding: 0;
  list-style: none;
}
.overview__none {
  margin: 0;
  padding: 0 14px;
  color: var(--ink-3);
}
</style>
