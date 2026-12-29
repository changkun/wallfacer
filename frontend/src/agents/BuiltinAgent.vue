<script setup lang="ts">
// The page of an agent that comes with Wallfacer. A copy of it can be changed.
import { computed } from 'vue';
import type { Agent, Flow } from '../api/types';
import { workflowLink } from '../lib/links';
import { useTaskStore } from '../stores/tasks';
import TaskRuns from '../task/TaskRuns.vue';
import { barIsTight } from '../ui/bar';
import BarMenu from '../ui/BarMenu.vue';
import { FILES, filesOf } from './agentForm';
import DefinitionPage from './DefinitionPage.vue';
import { alone } from './definitions';
import { runsOfAgent } from './usage';

const props = defineProps<{ agent: Agent; usedBy: Flow[] }>();
const emit = defineEmits<{ copy: [] }>();

const tasks = useTaskStore();
const files = computed(() => FILES.find((f) => f.value === filesOf(props.agent))!.label);
</script>

<template>
  <DefinitionPage :title="agent.title" :description="agent.description" :workflow="agent.every_task ? '' : alone(agent.slug)">
    <template v-if="!agent.every_task" #actions>
      <BarMenu v-if="barIsTight" :items="[{ id: 'copy', label: 'Duplicate', icon: 'copy' }]" label="More actions" @select="emit('copy')" />
      <button v-else type="button" class="btn ghost" title="Built-in agents cannot be edited" @click="emit('copy')">Duplicate</button>
    </template>
    <dl class="facts">
      <dt>Files</dt><dd>{{ files }}</dd>
      <template v-if="usedBy.length">
        <dt>Workflows</dt>
        <dd><template v-for="(f, i) in usedBy" :key="f.slug">{{ i ? ', ' : '' }}<RouterLink class="link" :to="workflowLink(f.slug)">{{ f.name || f.slug }}</RouterLink></template></dd>
      </template>
      <dt>Instructions</dt>
      <dd v-if="agent.prompt_tmpl"><pre tabindex="0">{{ agent.prompt_tmpl }}</pre></dd>
      <dd v-else>None</dd>
    </dl>
    <template v-if="!agent.every_task" #runs><TaskRuns :runs="runsOfAgent(tasks.tasks, agent.slug)" /></template>
  </DefinitionPage>
</template>

<style scoped>
.facts {
  display: grid;
  grid-template-columns: 120px minmax(0, 1fr);
  gap: 10px 14px;
  margin: 0;
  font-size: var(--fs-base);
  line-height: 1.5;
}
.facts > dt {
  color: var(--ink-3);
}
.facts > dd {
  margin: 0;
  overflow-wrap: anywhere;
}
.facts pre {
  max-height: 60vh;
  margin: 0;
  padding: 10px 12px;
  overflow: auto;
  overscroll-behavior: contain;
  border-radius: var(--r-sm);
  background: var(--tint-neutral);
  font: var(--fs-base) / 1.55 var(--font-sans);
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
@media (max-width: 560px) {
  .facts {
    grid-template-columns: minmax(0, 1fr);
    gap: 2px;
  }
  .facts > dd {
    margin-bottom: 10px;
  }
}
</style>
