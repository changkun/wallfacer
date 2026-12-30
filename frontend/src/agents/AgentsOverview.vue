<script setup lang="ts">
// Who does the work: the workflows, first the one that takes new tasks with what its agents are
// at now, then the person's own agents.
import { computed } from 'vue';
import type { Agent, Flow } from '../api/types';
import { agentLink, newLink, workflowLink } from '../lib/links';
import { useTaskStore } from '../stores/tasks';
import MarkTile from '../ui/MarkTile.vue';
import PageFrame from '../ui/PageFrame.vue';
import AtWork from './AtWork.vue';
import { aloneIn, flowOf, ownAgents, USUAL } from './definitions';
import { markOf } from './marks';
import OverviewRow from './OverviewRow.vue';
import PageSection from './PageSection.vue';
import RelayLine from './RelayLine.vue';
import { lastRunOf, lastRunOfAgent } from './usage';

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
    <PageSection title="Workflows" :add="{ label: 'New workflow', to: newLink('workflow') }">
      <ul class="rows overview__rows">
        <template v-for="f in workflows" :key="f.slug">
          <OverviewRow :to="linkOf(f)" :name="f.name || f.slug" :note="f === takes ? 'Default' : undefined" :title="f.description" :run="lastRunOf(tasks.tasks, f.slug)">
            <RelayLine :flow="f" />
          </OverviewRow>
          <li v-if="f === takes" class="overview__now"><AtWork :flow="f" /></li>
        </template>
      </ul>
    </PageSection>
    <PageSection title="All agents" :add="{ label: 'New agent', to: newLink('agent') }">
      <p v-if="!own.length" class="overview__none">No agents yet</p>
      <ul v-else class="rows overview__rows">
        <OverviewRow v-for="a in own" :key="a.slug" :to="agentLink(a.slug)" :name="a.title || a.slug" :run="lastRunOfAgent(tasks.tasks, a.slug)">
          <template #mark><MarkTile v-bind="markOf(a, a.title || a.slug)" :size="20" /></template>
          {{ a.description }}
        </OverviewRow>
      </ul>
    </PageSection>
  </PageFrame>
</template>

<style scoped>
.overview__rows {
  margin: 0;
  padding: 0;
  list-style: none;
}
/* Below the line of the workflow, where it says how a task runs. */
.overview__now {
  padding-left: calc(var(--overview-name) + 12px);
}
.overview__now:empty {
  display: none;
}
.overview__none {
  margin: 0;
  padding: 0 14px;
  color: var(--ink-3);
}
@media (max-width: 720px) {
  .overview__now {
    padding-left: 0;
  }
}
</style>
