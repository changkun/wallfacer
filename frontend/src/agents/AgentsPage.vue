<script setup lang="ts">
// The page of the settings with the workflows and the agents, or with the one that the address
// names. Each has a frame of its own.
import { computed, watchEffect } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { t } from '../i18n';
import { AGENTS, agentLink, agentsIn, newLink, workflowLink } from '../lib/links';
import { useConnection } from '../lib/connection';
import { call } from '../stores/call';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import LoadState from '../ui/LoadState.vue';
import { useOneThing } from '../ui/bar';
import PageFrame from '../ui/PageFrame.vue';
import { useResource } from '../ui/resource';
import { sideEnd } from '../ui/sideList';
import AgentsOverview from './AgentsOverview.vue';
import AgentView from './AgentView.vue';
import DefinitionProblems from './DefinitionProblems.vue';
import { agentsForSteps, USUAL, useDefinitions } from './definitions';
import NewAgent from './NewAgent.vue';
import { templateOf } from './templates';
import { copyOf, newWorkflow, workflowOf } from './workflow';
import WorkflowView from './WorkflowView.vue';

const route = useRoute();
const router = useRouter();
const workspace = useOpenWorkspaceStore();

const connection = useConnection();
const all = useDefinitions();
const problems = useResource((signal) => call('GET /api/definitions/problems', { signal }));
const reload = () => Promise.all([all.reload(), problems.reload()]);

const agents = computed(() => all.data.value?.agents ?? []);
const flows = computed(() => all.data.value?.flows ?? []);
const usual = computed(() => workspace.state?.workspace.workflow || USUAL);
const taken = { agent: computed(() => new Set(agents.value.map((a) => a.slug))), workflow: computed(() => new Set(flows.value.map((f) => f.slug))) };

/** What the address names, and nothing for the page itself. */
const asked = computed(() => agentsIn(route.query));
useOneThing(() => (asked.value.what ? { label: t('Agents'), to: AGENTS, over: true, afterName: sideEnd.value > 0 } : undefined));
const template = computed(() => templateOf(route.query.template));
const from = computed(() => asked.value.from);
const named = computed(() => asked.value.slug ?? from.value);
const flow = computed(() => (asked.value.what === 'workflow' ? flows.value.find((f) => f.slug === named.value) : undefined));
const agent = computed(() => (asked.value.what === 'agent' ? agents.value.find((a) => a.slug === named.value) : undefined));

/** An agent that comes with Wallfacer has no page of its own: one does the tasks, in the usual workflow, and the others have a prompt in the settings. */
watchEffect(() => {
  if (agent.value?.builtin) void router.replace(agent.value.every_task ? { path: '/settings', query: { tab: 'execution' } } : workflowLink(USUAL));
});

const open = computed(() => [asked.value.what, asked.value.slug ?? 'new', from.value, template.value?.id].join(' '));

async function saved(what: 'workflow' | 'agent', slug: string) {
  await reload();
  const to = what === 'workflow' ? workflowLink(slug) : agentLink(slug);
  if (asked.value.what !== what || asked.value.slug !== slug) await router.replace(to);
}
async function deleted() {
  await router.replace(AGENTS);
  await reload();
}
</script>

<template>
  <div>
    <!-- A check that failed is worth a word only beside the list that it is about. -->
    <div v-if="problems.error.value && all.data.value && !connection.offline" class="agents__problems"><LoadState :of="problems" failed="The agent files could not be checked." /></div>
    <DefinitionProblems v-else-if="problems.data.value?.length" class="agents__problems" :problems="problems.data.value" :busy="all.loading.value || problems.loading.value" @again="reload" />

    <div v-if="!all.data.value" class="agents__problems"><LoadState :of="all" failed="The agents and workflows could not be loaded." :lines="8" /></div>
    <AgentsOverview v-else-if="!asked.what" :agents="agents" :flows="flows" :usual="usual" />
    <WorkflowView
      v-else-if="asked.what === 'workflow' && (flow || !named)" :key="`${open} ${from}`"
      :start="!flow ? newWorkflow() : from ? copyOf(flow) : workflowOf(flow)" :builtin="flow?.builtin && !from" :agents="agentsForSteps(agents)" :taken="taken.workflow.value" :usual="flow?.slug === usual"
      @saved="saved('workflow', $event)" @copy="router.push(newLink('workflow', { from: asked.slug }))" @deleted="deleted"
    />
    <AgentView
      v-else-if="agent && !agent.builtin" :key="`${open} ${from}`" :slug="agent.slug" :name="agent.title" :copy="!!from" :taken="taken.agent.value" :flows="flows"
      @saved="saved('agent', $event)" @copy="router.push(newLink('agent', { from: agent.slug }))" @deleted="deleted"
    />
    <NewAgent v-else-if="asked.what === 'agent' && !named" :key="`${open} ${from}`" :template="template" :taken="taken.agent.value" @saved="saved('agent', $event)" />
    <PageFrame v-else-if="!agent" :title="asked.what === 'agent' ? t('Agent not found') : t('Workflow not found')" description="Its file was deleted or renamed." />
  </div>
</template>

<style scoped>
/* In the column of the page below it. */
.agents__problems {
  box-sizing: border-box;
  max-width: 860px;
  margin: 16px auto 0;
  padding-inline: 28px;
}
@media (max-width: 720px) {
  .agents__problems {
    padding-inline: 14px;
  }
}
</style>
