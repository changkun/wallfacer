<script setup lang="ts">
// The page of an agent that comes with Wallfacer. A copy of it can be changed.
import { computed, ref } from 'vue';
import type { Agent, Flow } from '../api/types';
import { workflowLink } from '../lib/links';
import PageFrame from '../ui/PageFrame.vue';
import { FILES, filesOf } from './agentForm';
import { alone } from './definitions';
import TryDialog from './TryDialog.vue';
import WorkflowRuns from './WorkflowRuns.vue';

const props = defineProps<{ agent: Agent; usedBy: Flow[] }>();
const emit = defineEmits<{ copy: [] }>();

const files = computed(() => FILES.find((f) => f.value === filesOf(props.agent))!.label);
const trying = ref(false);
</script>

<template>
  <PageFrame :title="agent.title" :description="agent.description">
    <template v-if="!agent.every_task" #actions>
      <button type="button" class="btn ghost" title="A copy can be changed" @click="emit('copy')">Make a copy</button>
      <button type="button" class="btn ghost" @click="trying = true">Try it</button>
    </template>
    <dl class="facts">
      <dt>Files of the task</dt><dd>{{ files }}</dd>
      <template v-if="usedBy.length">
        <dt>Used in</dt>
        <dd><template v-for="(f, i) in usedBy" :key="f.slug">{{ i ? ', ' : '' }}<RouterLink class="link" :to="workflowLink(f.slug)">{{ f.name || f.slug }}</RouterLink></template></dd>
      </template>
      <dt>Instructions</dt>
      <dd v-if="agent.prompt_tmpl"><pre tabindex="0">{{ agent.prompt_tmpl }}</pre></dd>
      <dd v-else>None of its own. It gets the task.</dd>
    </dl>
    <template v-if="!agent.every_task">
      <WorkflowRuns :workflow="alone(agent.slug)" />
      <TryDialog v-if="trying" :workflow="alone(agent.slug)" :name="agent.title" @close="trying = false" @started="trying = false" />
    </template>
  </PageFrame>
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
  background: var(--bg-sunk);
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
