<script setup lang="ts">
// What Wallfacer tells its agents. Each text comes with Wallfacer until it is
// changed here; the changed one is kept in a file of the settings folder.
import { computed, nextTick, ref } from 'vue';
import { api } from '../api/client';
import type { SystemPromptTemplate } from '../api/types';
import { renderMarkdown } from '../lib/markdown';
import { useConfigStore } from '../stores/config';
import { useAction } from '../ui/action';
import AppDialog from '../ui/AppDialog.vue';
import AppSelect from '../ui/AppSelect.vue';
import { useDialogStore } from '../ui/dialog';
import LoadState from '../ui/LoadState.vue';
import { useResource } from '../ui/resource';
import { useUnsaved } from './unsaved';

const emit = defineEmits<{ close: [] }>();

const PROMPTS: Record<string, { label: string; when: string }> = {
  task_prompt_refine: { label: 'Refine a prompt', when: 'Turns a short prompt into a full description of the task.' },
  title: { label: 'Write a title', when: 'Names a task that was created without a title.' },
  test_verification: { label: 'Test a change', when: 'Checks the result of a task against its prompt and criteria.' },
  conflict_resolution: { label: 'Resolve conflicts', when: 'Runs when a task cannot be rebased on the base branch without conflicts.' },
  commit_message: { label: 'Write a commit message', when: 'Runs when the changes of a task are committed.' },
  oversight: { label: 'Summarize a task', when: 'Writes the summary of what the agent did.' },
  spec: { label: 'Plan', when: 'Tells the agent of the plan how to work with specs.' },
  spec_system_empty: { label: 'Plan, without specs', when: 'Added to the plan while the workspace has no specs.' },
  spec_system_nonempty: { label: 'Plan, with specs', when: 'Added to the plan once the workspace has specs.' },
};
const labelOf = (name: string) => PROMPTS[name]?.label ?? name.replaceAll('_', ' ').replace(/^./, (c) => c.toUpperCase());

const config = useConfigStore();
const dialog = useDialogStore();
const folder = computed(() => config.server?.prompts_dir);

const prompts = useResource((signal) => api<SystemPromptTemplate[]>('GET', '/api/system-prompts', undefined, signal));
const order = Object.keys(PROMPTS);
const place = (name: string) => (order.indexOf(name) + order.length + 1) % (order.length + 1);
const sorted = computed(() => [...(prompts.data.value ?? [])].sort((a, b) => place(a.name) - place(b.name)));
const options = computed(() => sorted.value.map((p) => ({ value: p.name, label: labelOf(p.name), hint: p.has_override ? 'Changed' : undefined })));

const chosen = ref('');
const current = computed(() => sorted.value.find((p) => p.name === chosen.value) ?? sorted.value[0]);
/** The text while it differs from the stored one. */
const draft = ref<string | null>(null);
const text = computed({
  get: () => draft.value ?? current.value?.content ?? '',
  set: (typed) => { draft.value = typed === current.value?.content ? null : typed; },
});
const preview = ref(false);
/** The prompts mark their parts with tags, which are to be read and not to act as HTML. */
const asText = (markdown: string) => markdown.replace(/<(?=[a-z/!?])/gi, '<\u2060');
const field = ref<HTMLTextAreaElement | null>(null);

const saving = useAction(async (name: string) => {
  const sent = text.value;
  await api('PUT', `/api/system-prompts/${encodeURIComponent(name)}`, { content: sent });
  await prompts.reload();
  // What was typed meanwhile is a change of its own.
  if (draft.value === sent) draft.value = null;
}, { failed: 'The prompt was not saved.', done: 'The prompt is saved. Agents that start from now on get it.', inline: true });

const restoring = useAction(async (name: string) => {
  await api('DELETE', `/api/system-prompts/${encodeURIComponent(name)}`);
  await prompts.reload();
  draft.value = null;
}, { failed: 'The prompt was not restored.', done: 'The prompt is the original one again.', inline: true });

const lost = 'The changes to this prompt are lost.';
useUnsaved(() => draft.value !== null, lost);
const mayLeave = () => draft.value === null || dialog.confirm({
  title: 'Leave without saving?', message: lost, confirmLabel: 'Leave', cancelLabel: 'Go on writing', danger: true,
});
async function choose(name: string) {
  if (!(await mayLeave())) return;
  draft.value = null;
  chosen.value = name;
  saving.clearError();
  restoring.clearError();
}
async function restore() {
  const sure = await dialog.confirm({
    title: 'Restore the original?', message: `Your text for “${labelOf(current.value.name)}” is deleted.`, confirmLabel: 'Restore', danger: true,
  });
  if (sure) await restoring.run(current.value.name);
}
async function show(as: 'text' | 'preview') {
  preview.value = as === 'preview';
  await nextTick();
  field.value?.focus();
}
const busy = computed(() => saving.busy() || restoring.busy());
const error = computed(() => saving.error.value || restoring.error.value);
const frame = ref<InstanceType<typeof AppDialog> | null>(null);
</script>

<template>
  <AppDialog ref="frame" open size="wide" title="System prompts" description="What Wallfacer tells its agents beside your own prompt." :before-close="mayLeave" @close="emit('close')">
    <LoadState :of="prompts" failed="The system prompts could not be loaded.">
      <template v-if="current" #default>
        <div class="prompts-bar">
          <AppSelect :model-value="current.name" :options="options" aria-label="System prompt" @update:model-value="choose" />
          <span v-if="current.has_override" class="pill pill-neutral">Changed</span>
          <span class="seg compact prompts-view" role="group" aria-label="View">
            <button type="button" class="seg-btn" :class="{ on: !preview }" :aria-pressed="!preview" @click="show('text')">Text</button>
            <button type="button" class="seg-btn" :class="{ on: preview }" :aria-pressed="preview" @click="show('preview')">Preview</button>
          </span>
        </div>
        <p class="prompts-when">{{ PROMPTS[current.name]?.when }} Wallfacer fills in what is between <code v-pre>{{ and }}</code>.</p>
        <!-- eslint-disable-next-line vue/no-v-html -- see asText: no tag gets through -->
        <div v-if="preview" class="prompts-text prompts-preview prose-content" tabindex="0" aria-label="Preview" v-html="renderMarkdown(asText(text))" />
        <textarea
          v-else ref="field" v-model="text" class="field mono prompts-text" spellcheck="false" :aria-label="labelOf(current.name)"
          @keydown.enter.meta.prevent="draft !== null && saving.run(current.name)" @keydown.enter.ctrl.prevent="draft !== null && saving.run(current.name)"
        />
        <p v-if="error" class="prompts-error" role="alert">{{ error }}</p>
        <p v-if="folder" class="prompts-when">Changed prompts are files in {{ folder }}.</p>
      </template>
    </LoadState>
    <template #foot>
      <button v-if="current?.has_override" type="button" class="btn ghost danger prompts-restore" :disabled="busy" @click="restore">Restore the original…</button>
      <button type="button" class="btn ghost" @click="frame?.close()">Close</button>
      <button type="button" class="btn" :disabled="draft === null || busy" @click="saving.run(current!.name)">{{ saving.busy() ? 'Saving…' : 'Save' }}</button>
    </template>
  </AppDialog>
</template>

<style scoped>
.prompts-bar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px;
}
.prompts-view {
  margin-left: auto;
}
.prompts-when {
  margin: 10px 0;
  font-size: var(--fs-sm);
  line-height: 1.45;
  color: var(--ink-3);
  overflow-wrap: anywhere;
}
.prompts-when:last-child {
  margin-bottom: 0;
}
.prompts-text {
  height: 52vh;
  min-height: 200px;
  overflow-y: auto;
}
.prompts-preview {
  box-sizing: border-box;
  padding: 10px 14px;
  border: 1px solid var(--rule);
  border-radius: var(--r-sm);
  font-size: var(--fs-base);
}
.prompts-error {
  margin: 10px 0 0;
  color: var(--err-ink);
}
.prompts-restore {
  margin-right: auto;
}
</style>
