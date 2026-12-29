<script setup lang="ts">
// Who does the work: the workflow that takes new tasks, with what each of its agents is at now,
// then the other workflows and the person's own agents.
import { computed } from 'vue';
import type { Agent, Flow } from '../api/types';
import { agentLink, newLink, workflowLink } from '../lib/links';
import { useTaskStore } from '../stores/tasks';
import MarkTile from '../ui/MarkTile.vue';
import PageFrame from '../ui/PageFrame.vue';
import { aloneIn, flowOf, ownAgents, USUAL } from './definitions';
import LastRun from './LastRun.vue';
import { markOf } from './marks';
import OverviewRow from './OverviewRow.vue';
import PageSection from './PageSection.vue';
import Relay from './Relay.vue';
import RelayLine from './RelayLine.vue';
import { lastRunOf, lastRunOfAgent } from './usage';

const props = defineProps<{
  agents: Agent[];
  flows: Flow[];
  /** The short name of the workflow for new tasks. */
  usual: string;
}>();

const tasks = useTaskStore();
const known = computed(() => new Map(props.agents.map((a) => [a.slug, a])));
/** The tasks of a workflow that is gone run the usual one of Wallfacer. */
const takes = computed(() => flowOf(props, props.usual) ?? flowOf(props, USUAL));
const lastRun = computed(() => takes.value && lastRunOf(tasks.tasks, takes.value.slug));
const others = computed(() => props.flows.filter((f) => f !== takes.value));
const own = computed(() => ownAgents(props.agents));

const linkOf = ({ slug }: Flow) => (aloneIn(slug) ? agentLink(aloneIn(slug)) : workflowLink(slug));
</script>

<template>
  <PageFrame width="full">
    <PageSection title="Workflows" :add="{ label: 'New workflow', to: newLink('workflow') }">
      <div v-if="takes" class="card takes">
        <header class="takes__head">
          <h3><RouterLink class="takes__name" :to="linkOf(takes)">{{ takes.name || takes.slug }}</RouterLink></h3>
          <span class="takes__usual" title="Used for new tasks">Default</span>
          <LastRun v-if="lastRun" :run="lastRun" />
        </header>
        <Relay :flow="takes" :agents="known" />
      </div>
      <ul v-if="others.length" class="card rows overview__rows">
        <OverviewRow v-for="f in others" :key="f.slug" :to="workflowLink(f.slug)" :name="f.name || f.slug" :title="f.description" :run="lastRunOf(tasks.tasks, f.slug)">
          <RelayLine :flow="f" :agents="known" />
        </OverviewRow>
      </ul>
    </PageSection>
    <PageSection title="All agents" :add="{ label: 'New agent', to: newLink('agent') }">
      <p v-if="!own.length" class="overview__none">No agents yet</p>
      <ul v-else class="card rows overview__rows">
        <OverviewRow v-for="a in own" :key="a.slug" :to="agentLink(a.slug)" :name="a.title || a.slug" :run="lastRunOfAgent(tasks.tasks, a.slug)">
          <template #mark><MarkTile v-bind="markOf(a, a.title || a.slug)" :size="24" /></template>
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
.overview__none {
  margin: 0;
  font-size: var(--fs-base);
  color: var(--ink-3);
}
.takes {
  position: relative;
  padding: 12px 14px 14px;
  transition: border-color var(--dur-hover);
}
.takes:hover {
  border-color: var(--rule-2);
}
.takes + .overview__rows {
  margin-top: 10px;
}
.takes__head {
  display: flex;
  align-items: center;
  gap: 10px;
  margin-bottom: 14px;
}
.takes__head > h3 {
  min-width: 0;
  overflow: hidden;
  font-size: var(--fs-base);
  font-weight: var(--fw-medium);
  text-overflow: ellipsis;
  white-space: nowrap;
}
.takes__head > .last-run {
  margin-left: auto;
}
.takes__name {
  color: inherit;
  text-decoration: none;
}
/* The link covers the card, so it is pressed anywhere. */
.takes__name::after {
  content: '';
  position: absolute;
  inset: 0;
  border-radius: var(--r-lg);
}
.takes__name:focus-visible {
  outline: none;
}
.takes:has(.takes__name:focus-visible) {
  outline: 2px solid var(--focus-ring);
  outline-offset: -2px;
}
.takes__usual {
  color: var(--ink-3);
  font-size: var(--fs-sm);
}
</style>
