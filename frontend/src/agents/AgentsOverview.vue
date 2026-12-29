<script setup lang="ts">
// Who does the work, and in which steps: the workflows, the person's own agents, and what a
// new one can begin with.
import { computed } from 'vue';
import type { Agent, Flow } from '../api/types';
import { newLink } from '../lib/links';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useTaskStore } from '../stores/tasks';
import { useWorkspacesStore } from '../stores/workspaces';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import EmptyPage from '../ui/EmptyPage.vue';
import AgentRow from './AgentRow.vue';
import TemplateList from './TemplateList.vue';
import { usageOf } from './usage';
import WorkflowCard from './WorkflowCard.vue';

const props = defineProps<{ agents: Agent[]; flows: Flow[]; usual: string }>();

const workspace = useOpenWorkspaceStore();
const workspaces = useWorkspacesStore();
const tasks = useTaskStore();

const own = computed(() => props.agents.filter((a) => !a.builtin));
const known = computed(() => new Map(props.agents.map((a) => [a.slug, a])));
const taken = computed(() => new Set(own.value.map((a) => a.title)));
const usage = computed(() => usageOf(tasks.tasks));
const choosing = useAction((slug: string) => workspaces.update(workspace.id, { workflow: slug }), { failed: 'The default was not changed.' });
</script>

<template>
  <main class="overview" aria-label="Agents and workflows">
    <section class="picks" aria-label="Workflows">
      <header class="picks__head">
        <h2>Workflows</h2>
        <RouterLink class="btn ghost" :to="newLink('workflow')" aria-label="New workflow"><AppIcon name="add" :size="14" /> New</RouterLink>
      </header>
      <ul class="picks__cards">
        <WorkflowCard
          v-for="f in flows" :key="f.slug" :flow="f" :agents="known" :runs="usage.workflows.get(f.slug) ?? []" :usual="f.slug === usual" :busy="choosing.busy()"
          @use="choosing.run(f.slug)"
        />
      </ul>
    </section>
    <section class="picks" aria-label="Agents">
      <header class="picks__head">
        <h2>Agents</h2>
        <RouterLink v-if="own.length" class="btn ghost" :to="newLink('agent')" aria-label="New agent"><AppIcon name="add" :size="14" /> New</RouterLink>
      </header>
      <ul v-if="own.length" class="card rows overview__agents">
        <AgentRow v-for="a in own" :key="a.slug" :agent="a" :runs="usage.agents.get(a.slug) ?? []" />
      </ul>
      <EmptyPage v-else line="No agents yet"><RouterLink class="btn" :to="newLink('agent')" aria-label="New agent">New</RouterLink></EmptyPage>
    </section>
    <TemplateList :taken="taken" />
  </main>
</template>

<style scoped>
.overview {
  box-sizing: border-box;
  width: 100%;
  max-width: 1180px;
  margin: 0 auto;
  padding: 24px 28px 48px;
}
.overview__agents {
  margin: 0;
  padding: 0;
  list-style: none;
}
@media (max-width: 720px) {
  .overview {
    padding: 16px 14px 32px;
  }
}
</style>
