<script setup lang="ts">
// The workflows and the agents, or the one that the address names.
import { computed } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { AGENTS, agentLink, agentsIn, newLink, workflowLink } from '../lib/links';
import { useConnection } from '../lib/connection';
import { call } from '../stores/call';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import LoadState from '../ui/LoadState.vue';
import { useOneThing } from '../ui/bar';
import InBar from '../ui/InBar.vue';
import PageFrame from '../ui/PageFrame.vue';
import { useResource } from '../ui/resource';
import AgentsOverview from './AgentsOverview.vue';
import AgentView from './AgentView.vue';
import DefinitionProblems from './DefinitionProblems.vue';
import { USUAL, useDefinitions } from './definitions';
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
const own = computed(() => agents.value.filter((a) => !a.every_task));
const usual = computed(() => workspace.state?.workspace.workflow || USUAL);
const taken = { agent: computed(() => new Set(agents.value.map((a) => a.slug))), workflow: computed(() => new Set(flows.value.map((f) => f.slug))) };

/** What the address names, and nothing for the page itself. */
const asked = computed(() => agentsIn(route.path));
useOneThing(() => (asked.value.what ? { label: 'All agents', to: AGENTS } : undefined));
const template = computed(() => templateOf(route.query.template));
const from = computed(() => asked.value.from);
const named = computed(() => asked.value.slug ?? from.value);
const flow = computed(() => (asked.value.what === 'workflow' ? flows.value.find((f) => f.slug === named.value) : undefined));
const agent = computed(() => (asked.value.what === 'agent' ? agents.value.find((a) => a.slug === named.value) : undefined));

/** What the bar calls the one that is open. Its name in the heading can be about to change. */
const opened = computed(() => {
  const { what, slug } = asked.value;
  if (!slug) return what === 'agent' ? 'New agent' : 'New workflow';
  return what === 'agent' ? agent.value?.title || slug : flow.value?.name || slug;
});

const open = computed(() => [asked.value.what, asked.value.slug ?? 'new', from.value, template.value?.id].join(' '));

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
  <div class="agents">
    <InBar v-if="asked.what" place="beside"><span class="agents__open">{{ opened }}</span></InBar>
    <!-- A check that failed is worth a word only beside the list that it is about. -->
    <div v-if="problems.error.value && all.data.value && !connection.offline" class="agents__problems"><LoadState :of="problems" failed="The agent files could not be checked." /></div>
    <DefinitionProblems v-else-if="problems.data.value?.length" class="agents__problems" :problems="problems.data.value" :busy="all.loading.value || problems.loading.value" @again="reload" />

    <div v-if="!all.data.value" class="agents__problems"><LoadState :of="all" failed="The agents and workflows could not be loaded." :lines="8" /></div>
    <AgentsOverview v-else-if="!asked.what" :agents="agents" :flows="flows" :usual="usual" />
    <WorkflowView
      v-else-if="asked.what === 'workflow' && (flow || !named)" :key="`${open} ${from}`"
      :start="!flow ? newWorkflow() : from ? copyOf(flow) : workflowOf(flow)" :builtin="flow?.builtin && !from" :agents="own" :taken="taken.workflow.value" :usual="flow?.slug === usual"
      @saved="saved('workflow', $event)" @copy="router.push(newLink('workflow', asked.slug))" @deleted="deleted"
    />
    <AgentView
      v-else-if="agent" :key="`${open} ${from}`" :slug="agent.slug" :name="agent.title" :copy="!!from" :taken="taken.agent.value" :flows="flows"
      @saved="saved('agent', $event)" @copy="router.push(newLink('agent', agent.slug))" @deleted="deleted"
    />
    <NewAgent v-else-if="asked.what === 'agent' && !named" :key="`${open} ${from}`" :template="template" :taken="taken.agent.value" @saved="saved('agent', $event)" />
    <PageFrame v-else width="full" :title="asked.what === 'agent' ? 'Agent not found' : 'Workflow not found'" description="Its file was deleted or renamed." />
  </div>
</template>

<style scoped>
.agents {
  flex: 1;
  min-height: 0;
  margin-bottom: calc(-1 * var(--foot-room));
  padding-bottom: var(--foot-room);
  overflow-y: auto;
}
.agents__open {
  overflow: hidden;
  color: var(--ink-2);
  font-size: var(--fs-base);
  text-overflow: ellipsis;
  white-space: nowrap;
}
.agents__problems {
  margin: 16px 28px 0;
}
@media (max-width: 720px) {
  .agents__problems {
    margin-inline: 14px;
  }
}
</style>
