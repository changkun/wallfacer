<script setup lang="ts">
// The workflows and the agents, and the one that the address names.
import { computed } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { api } from '../api/client';
import type { DefinitionProblem } from '../api/types';
import { AGENTS, agentLink, agentsIn, newLink, workflowLink } from '../lib/links';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import LoadState from '../ui/LoadState.vue';
import PageFrame from '../ui/PageFrame.vue';
import PageList from '../ui/PageList.vue';
import { useResource } from '../ui/resource';
import AgentView from './AgentView.vue';
import DefinitionProblems from './DefinitionProblems.vue';
import { USUAL, useDefinitions } from './definitions';
import NewAgent from './NewAgent.vue';
import { copyOf, newWorkflow, workflowOf } from './workflow';
import WorkflowView from './WorkflowView.vue';

const route = useRoute();
const router = useRouter();
const workspace = useOpenWorkspaceStore();

const all = useDefinitions();
const problems = useResource(async (signal) => await api<DefinitionProblem[] | null>('GET', '/api/definitions/problems', undefined, signal) ?? []);
const reload = () => Promise.all([all.reload(), problems.reload()]);

const agents = computed(() => all.data.value?.agents ?? []);
const flows = computed(() => all.data.value?.flows ?? []);
const own = computed(() => agents.value.filter((a) => !a.every_task));
const usual = computed(() => workspace.state?.workspace.workflow || USUAL);
const taken = { agent: computed(() => new Set(agents.value.map((a) => a.slug))), workflow: computed(() => new Set(flows.value.map((f) => f.slug))) };

/** What the address names; the page itself shows the workflow of new tasks. */
const asked = computed(() => {
  const { what, slug, from } = agentsIn(route.path);
  if (what) return { what, slug, from };
  return { what: 'workflow' as const, slug: (flows.value.find((f) => f.slug === usual.value) ?? flows.value[0])?.slug };
});
const from = computed(() => asked.value.from);
const named = computed(() => asked.value.slug ?? from.value);
const flow = computed(() => (asked.value.what === 'workflow' ? flows.value.find((f) => f.slug === named.value) : undefined));
const agent = computed(() => (asked.value.what === 'agent' ? agents.value.find((a) => a.slug === named.value) : undefined));

const groups = computed(() => [
  {
    name: 'Workflows', add: { id: 'new workflow', label: 'New workflow', to: newLink('workflow') },
    entries: flows.value.map((f) => ({ id: `workflow ${f.slug}`, label: f.name || f.slug, to: workflowLink(f.slug), note: f.slug === usual.value ? 'Default' : undefined })),
  },
  {
    name: 'Agents', add: { id: 'new agent', label: 'New agent', to: newLink('agent') },
    entries: own.value.map((a) => ({ id: `agent ${a.slug}`, label: a.title || a.slug, to: agentLink(a.slug) })),
  },
  { name: 'For every task', entries: agents.value.filter((a) => a.every_task).map((a) => ({ id: `agent ${a.slug}`, label: a.title || a.slug, to: agentLink(a.slug) })) },
]);
const open = computed(() => (asked.value.slug ? `${asked.value.what} ${asked.value.slug}` : `new ${asked.value.what}`));

async function saved(what: 'workflow' | 'agent', slug: string) {
  await reload();
  const to = what === 'workflow' ? workflowLink(slug) : agentLink(slug);
  if (to.path !== route.path) await router.replace(to);
}
async function deleted() {
  await router.replace(AGENTS);
  await reload();
}
</script>

<template>
  <PageList label="Agents and workflows" choice="Agent or workflow" :groups="groups" :open="open">
    <template v-if="!all.data.value" #instead><LoadState :of="all" failed="The agents and workflows could not be loaded." /></template>
    <LoadState v-if="problems.error.value" class="definitions" :of="problems" failed="Whether every file of an agent or a workflow could be used is not known." />
    <DefinitionProblems v-else-if="problems.data.value?.length" class="definitions" :problems="problems.data.value" :busy="all.loading.value || problems.loading.value" @again="reload" />

    <template v-if="all.data.value">
      <WorkflowView
        v-if="asked.what === 'workflow' && (flow || !named)" :key="`${open} ${from}`"
        :start="!flow ? newWorkflow() : from ? copyOf(flow) : workflowOf(flow)" :builtin="flow?.builtin && !from" :agents="own" :taken="taken.workflow.value" :usual="flow?.slug === usual"
        @saved="saved('workflow', $event)" @copy="router.push(newLink('workflow', asked.slug))" @deleted="deleted"
      />
      <AgentView
        v-else-if="agent" :key="`${open} ${from}`" :slug="agent.slug" :name="agent.title" :copy="!!from" :taken="taken.agent.value" :flows="flows"
        @saved="saved('agent', $event)" @copy="router.push(newLink('agent', agent.slug))" @deleted="deleted"
      />
      <NewAgent v-else-if="asked.what === 'agent' && !named" :taken="taken.agent.value" @saved="saved('agent', $event)" />
      <PageFrame v-else :title="asked.what === 'agent' ? 'This agent is gone' : 'This workflow is gone'" description="Its file has been deleted or renamed." />
    </template>
  </PageList>
</template>

<style scoped>
.definitions {
  margin: 16px 28px 0;
}
</style>
