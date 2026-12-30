<script setup lang="ts">
// Chooses who works on a task: a workflow, or one of the person's agents alone.
import { computed } from 'vue';
import { alone, nameOf, ownAgents, USUAL, useDefinitions } from '../agents/definitions';
import { inWords } from '../agents/workflow';
import { t } from '../i18n';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import AppSelect from '../ui/AppSelect.vue';

/** Its short name, or '' for the one that the workspace has for new tasks. */
const workflow = defineModel<string>({ required: true });
/** Its list. */
const open = defineModel<boolean>('open', { default: false });
defineProps<{ /** A row of a sheet. */ row?: boolean; disabled?: boolean; title?: string }>();

const workspace = useOpenWorkspaceStore();
const all = useDefinitions();
const usual = computed(() => workspace.state?.workspace.workflow || USUAL);
const chosen = computed({
  get: () => workflow.value || usual.value,
  set: (to) => { workflow.value = to === usual.value ? '' : to; },
});
const options = computed(() => {
  const listed = [
    ...(all.data.value?.flows ?? []).map((f) => ({ value: f.slug, label: f.name || f.slug, hint: inWords(f), group: t('Workflows') })),
    ...ownAgents(all.data.value?.agents ?? []).map((a) => ({ value: alone(a.slug), label: a.title || a.slug, group: t('Single agent') })),
  ];
  return listed.some((o) => o.value === chosen.value) ? listed : [{ value: chosen.value, label: all.data.value ? nameOf(all.data.value, chosen.value) : '' }, ...listed];
});
</script>

<template>
  <AppSelect
    v-model="chosen" v-model:open="open" :options="options" aria-label="Workflow" :placeholder="row ? '' : undefined" :block="!row" :row="row"
    :disabled="disabled" :title="title"
  />
  <p v-if="all.error.value" :class="row ? 'sheet-error' : 'workflow-field__error'" role="alert">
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
