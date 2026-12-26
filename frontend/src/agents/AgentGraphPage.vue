<script setup lang="ts">
// Agents, and the fleets they work in. The address names the fleet that is
// shown; the editor of a fleet takes its place while it is open.
import { computed, ref, shallowRef } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { api } from '../api/client';
import type { Agent, DefinitionProblem, Flow } from '../api/types';
import AppIcon from '../ui/AppIcon.vue';
import LoadState from '../ui/LoadState.vue';
import PageFrame from '../ui/PageFrame.vue';
import { useResource } from '../ui/resource';
import AgentDialog from './AgentDialog.vue';
import AgentList from './AgentList.vue';
import DefinitionProblems from './DefinitionProblems.vue';
import FleetEditor from './FleetEditor.vue';
import FleetList from './FleetList.vue';
import FleetView from './FleetView.vue';
import { copyOf, draftOf, newFleet, type FleetDraft } from './flowDraft';

const route = useRoute();
const router = useRouter();

const all = useResource(async (signal) => {
  const [agents, fleets] = await Promise.all([
    api<Agent[] | null>('GET', '/api/agents', undefined, signal), api<Flow[] | null>('GET', '/api/flows', undefined, signal),
  ]);
  return { agents: agents ?? [], fleets: fleets ?? [] };
});
const problems = useResource(async (signal) => await api<DefinitionProblem[] | null>('GET', '/api/definitions/problems', undefined, signal) ?? []);
const reload = () => Promise.all([all.reload(), problems.reload()]);

const agents = computed(() => all.data.value?.agents ?? []);
const fleets = computed(() => all.data.value?.fleets ?? []);
const agentNames = computed(() => new Set(agents.value.map((a) => a.slug)));
const fleetNames = computed(() => new Set(fleets.value.map((f) => f.slug)));
const asked = computed(() => (typeof route.query.fleet === 'string' ? route.query.fleet : ''));
const shown = computed(() => (asked.value ? fleets.value.find((f) => f.slug === asked.value) : fleets.value[0]));

const draft = shallowRef<FleetDraft | null>(null);
const editor = ref<InstanceType<typeof FleetEditor> | null>(null);
async function leaveEditor(): Promise<boolean> {
  if (editor.value && !await editor.value.mayLeave()) return false;
  draft.value = null;
  return true;
}
async function choose(fleet: string) {
  if (await leaveEditor()) await router.push({ query: { ...route.query, fleet } });
}
async function saved(fleet: string) {
  await reload();
  draft.value = null;
  await router.push({ query: { ...route.query, fleet } });
}
async function deleted() {
  await router.replace({ query: { ...route.query, fleet: undefined } });
  await reload();
}

/** The agent in the dialog; without a short name, a new one. */
const open = shallowRef<{ slug?: string; copy?: boolean } | null>(null);
const usedBy = (agent?: string) => fleets.value.filter((f) => f.steps?.some((s) => s.agent_slug === agent)).map((f) => f.name || f.slug);
async function agentSaved() {
  open.value = null;
  await reload();
}
</script>

<template>
  <PageFrame title="Agents" description="An agent is a prompt, and the model that follows it. A fleet is the agents that work on a task, and how they share the work." width="full">
    <template #actions>
      <button v-if="!draft" type="button" class="btn" :disabled="!all.data.value" @click="draft = newFleet()"><AppIcon name="add" :size="13" /> New fleet</button>
    </template>
    <LoadState v-if="problems.error.value" :of="problems" failed="Whether every file of an agent or a fleet could be used is not known." />
    <DefinitionProblems v-else-if="problems.data.value?.length" :problems="problems.data.value" :busy="all.loading.value || problems.loading.value" @again="reload" />
    <LoadState :of="all" failed="The agents and fleets could not be loaded.">
      <div class="agents-page">
        <FleetList class="agents-page__fleets" :fleets="fleets" :shown="draft ? undefined : shown?.slug" @choose="choose" />
        <div class="agents-page__main">
          <FleetEditor
            v-if="draft" ref="editor" :start="draft" :agents="agents" :taken="fleetNames"
            @saved="saved" @close="draft = null" @open-agent="open = { slug: $event }"
          />
          <FleetView v-else-if="shown" :key="shown.slug" :fleet="shown" @edit="draft = draftOf(shown)" @copy="draft = copyOf(shown)" @deleted="deleted" @open-agent="open = { slug: $event }" />
          <p v-else class="agents-page__none">{{ asked ? 'There is no such fleet any more. Choose another one.' : 'There are no fleets.' }}</p>
        </div>
        <AgentList class="agents-page__agents" :agents="agents" :draggable="!!draft" @open="open = { slug: $event }" @add="open = {}" />
      </div>
    </LoadState>
    <AgentDialog
      v-if="open" :key="`${open.slug} ${open.copy}`" :slug="open.slug" :copy="open.copy" :taken="agentNames" :fleets="usedBy(open.slug)"
      @close="open = null" @saved="agentSaved" @copy="open = { slug: open.slug, copy: true }"
    />
  </PageFrame>
</template>

<style scoped>
.agents-page {
  display: grid;
  grid-template: 'fleets main' auto 'agents main' 1fr / 280px minmax(0, 1fr);
  gap: 14px;
  align-items: start;
}
.agents-page__fleets {
  grid-area: fleets;
}
.agents-page__agents {
  grid-area: agents;
}
.agents-page__main {
  grid-area: main;
  min-width: 0;
}
.agents-page__none {
  margin: 0;
  padding: 14px 0;
  font-size: var(--fs-base);
  color: var(--ink-3);
}
@media (max-width: 860px) {
  .agents-page {
    grid-template: 'fleets' auto 'main' auto 'agents' auto / minmax(0, 1fr);
  }
}
</style>
