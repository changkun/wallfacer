<script setup lang="ts">
// Chooses who works on a task: a workflow, or one of the person's agents alone.
import { computed } from 'vue';
import { alone, nameOf, ownAgents, USUAL, useDefinitions } from '../agents/definitions';
import { inWords } from '../agents/workflow';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import AppSelect from '../ui/AppSelect.vue';

/** Its short name, or '' for the one that the workspace has for new tasks. */
const workflow = defineModel<string>({ required: true });
defineProps<{ /** One of several controls in a line. */ inline?: boolean; disabled?: boolean; title?: string }>();

const workspace = useOpenWorkspaceStore();
const all = useDefinitions();
const usual = computed(() => workspace.state?.workspace.workflow || USUAL);
const chosen = computed({
  get: () => workflow.value || usual.value,
  set: (to) => { workflow.value = to; },
});
const options = computed(() => {
  const listed = [
    ...(all.data.value?.flows ?? []).map((f) => ({ value: f.slug, label: f.name || f.slug, hint: inWords(f), group: 'Workflows' })),
    ...ownAgents(all.data.value?.agents ?? []).map((a) => ({ value: alone(a.slug), label: a.title || a.slug, group: 'Single agent' })),
  ];
  return listed.some((o) => o.value === chosen.value) ? listed : [{ value: chosen.value, label: all.data.value ? nameOf(all.data.value, chosen.value) : '' }, ...listed];
});
</script>

<template>
  <AppSelect
    v-model="chosen" :options="options" aria-label="Workflow" :placeholder="inline ? '' : undefined" :block="!inline" :disabled="disabled"
    :inline="inline" icon="graph" :title="title ?? (inline ? 'Workflow' : undefined)" :usual="chosen === usual"
  />
  <p v-if="all.error.value" class="workflow-field__error" role="alert">
    The workflows could not be loaded. {{ all.error.value }}
    <button type="button" class="btn quiet" :disabled="all.loading.value" @click="all.reload()">Retry</button>
  </p>
</template>

<style scoped>
.workflow-field__error {
  flex: 1 0 100%;
  margin: 0;
  font-size: var(--fs-sm);
  color: var(--err-ink);
}
</style>
