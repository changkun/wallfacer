<script setup lang="ts">
// The page of an agent of the person's own, or of a new one: what it is told, what it does
// with files, and its model. Mounted for one agent at a time.
import { computed, ref } from 'vue';
import { ApiError } from '../api/client';
import type { Agent, Flow } from '../api/types';
import { workflowLink } from '../lib/links';
import ModelField from '../models/ModelField.vue';
import { chosenModel, readsAnyway } from '../models/models';
import { useUnsaved } from '../settings/unsaved';
import { call } from '../stores/call';
import { useConfigStore } from '../stores/config';
import { useTaskStore } from '../stores/tasks';
import TaskRuns from '../task/TaskRuns.vue';
import { useAction } from '../ui/action';
import BarMenu from '../ui/BarMenu.vue';
import AppSegments from '../ui/AppSegments.vue';
import { useDialogStore } from '../ui/dialog';
import MarkdownField from '../ui/markdown/MarkdownField.vue';
import PageFrame from '../ui/PageFrame.vue';
import { bodyOf, FILES, type AgentForm } from './agentForm';
import { alone } from './definitions';
import MarkField from './MarkField.vue';
import NameFields from './NameFields.vue';
import { shortNameFor } from './shortName';
import TryDialog from './TryDialog.vue';
import { runsOf } from './usage';

const props = defineProps<{
  start: AgentForm;
  /** The agent as it is saved. Without it, or for a copy of it, this makes a new one. */
  agent?: Agent;
  copy?: boolean;
  /** An agent or the person wrote the start and nothing has it yet, unlike a template or a copy. */
  written?: boolean;
  taken: ReadonlySet<string>;
  /** The workflows that use it. */
  usedBy?: Flow[];
}>();
const emit = defineEmits<{ saved: [slug: string]; copy: []; deleted: [] }>();

const config = useConfigStore();
const tasks = useTaskStore();
const dialog = useDialogStore();

const slug = props.agent && !props.copy ? props.agent.slug : '';
const form = ref<AgentForm>({ ...props.start });
const before = ref(props.written ? '' : JSON.stringify(form.value));
/** It can be saved as it is. */
const isNew = ref(!slug);
const changed = computed(() => JSON.stringify(form.value) !== before.value);
const problem = computed(() => (form.value.title.trim() ? '' : 'Enter a name.'));
const model = computed({
  get: () => chosenModel(config.server, form.value),
  set: (to) => Object.assign(form.value, { model: to, harness: '' }),
});
const readers = computed(() => (form.value.files === 'none' ? readsAnyway(config.server, model.value) : []));

const saving = useAction(async () => {
  const to = slug || shortNameFor(form.value.title, props.taken, 'agent');
  const body = bodyOf(form.value, to, props.agent);
  await (slug ? call('PUT /api/agents/{slug}', { slug, body }) : call('POST /api/agents', { body }));
  before.value = JSON.stringify(form.value);
  isNew.value = false;
  emit('saved', to);
}, { failed: 'The agent was not saved.', inline: true });
useUnsaved(() => changed.value, slug ? 'Your changes to this agent will be lost.' : 'This new agent will be lost.');

const listed = (names: string[]) => new Intl.ListFormat('en').format(names.map((n) => `“${n}”`));
/** The page can be older than the workflows, so a refusal names those that use the agent now. */
async function deleteIt() {
  try {
    await call('DELETE /api/agents/{slug}', { slug });
  } catch (e) {
    const users = e instanceof ApiError && e.code === 'agent_in_use' && Array.isArray(e.details.flows) ? e.details.flows.map(String) : [];
    throw users.length ? new Error(`It is used by ${listed(users)}. Remove it there first.`) : e;
  }
}
const deleting = useAction(deleteIt, { failed: 'The agent was not deleted.' });
async function remove() {
  const sure = await dialog.confirm({ title: 'Delete this agent?', message: `“${props.agent!.title}” will be permanently deleted.`, confirmLabel: 'Delete', danger: true });
  if (!sure || !await deleting.run()) return;
  before.value = JSON.stringify(form.value);
  emit('deleted');
}
const menu = computed(() => [
  { id: 'copy', label: 'Duplicate', icon: 'copy' } as const,
  { id: 'delete', label: 'Delete', icon: 'trash', danger: true, separated: true, disabled: !!props.usedBy?.length, hint: props.usedBy?.length ? 'Used by a workflow' : undefined } as const,
]);
const trying = ref(false);
</script>

<template>
  <PageFrame :title="form.title">
    <template #name><NameFields v-model:name="form.title" v-model:description="form.description" placeholder="Agent name" about="Description">
      <template #mark><MarkField v-model="form.icon" :name="form.title" /></template>
    </NameFields></template>
    <template #actions>
      <button v-if="slug" type="button" class="btn ghost" :disabled="changed" :title="changed ? 'Save your changes first' : undefined" @click="trying = true">Try</button>
      <button type="button" class="btn" :disabled="!!problem || !(changed || isNew) || saving.busy()" :title="problem" @click="saving.run()">{{ saving.busy() ? 'Saving…' : 'Save' }}</button>
      <BarMenu v-if="slug" :items="menu" label="More actions" :disabled="deleting.busy()" @select="$event === 'copy' ? emit('copy') : remove()" />
    </template>

    <p v-if="saving.error.value" class="agent__error" role="alert">{{ saving.error.value }}</p>
    <div class="agent">
      <section>
        <h2>Instructions</h2>
        <MarkdownField v-model="form.prompt" :rows="10" label="Instructions" placeholder="You are a security reviewer. Look for unchecked input…" />
      </section>
      <div class="agent__choices">
        <section>
          <h2>File access</h2>
          <AppSegments v-model="form.files" :options="FILES" label="File access" />
          <p v-if="readers.length" class="agent__reads">{{ new Intl.ListFormat('en').format(readers) }} can still read files</p>
        </section>
        <section>
          <h2>Model</h2>
          <ModelField framed v-model="model" label="Model" none="Same as the task" />
        </section>
      </div>
      <section v-if="usedBy?.length">
        <h2>Used in</h2>
        <p><template v-for="(f, i) in usedBy" :key="f.slug">{{ i ? ', ' : '' }}<RouterLink class="reach link" :to="workflowLink(f.slug)">{{ f.name || f.slug }}</RouterLink></template></p>
      </section>
    </div>
    <TaskRuns v-if="slug" :runs="runsOf(tasks.tasks, alone(slug))" />
    <TryDialog v-if="trying" :workflow="alone(slug)" :name="agent!.title" @close="trying = false" @started="trying = false" />
  </PageFrame>
</template>

<style scoped>
.agent {
  display: flex;
  flex-direction: column;
  gap: 20px;
  margin-top: 8px;
}
.agent h2 {
  margin: 0 0 6px;
  font-size: var(--fs-sm);
  font-weight: var(--fw-medium);
  color: var(--ink-2);
}
.agent p {
  margin: 0;
  font-size: var(--fs-base);
}
.agent .agent__reads {
  margin-top: 6px;
  color: var(--ink-3);
  font-size: var(--fs-sm);
}
.agent__choices {
  display: flex;
  flex-wrap: wrap;
  gap: 20px 32px;
}
.agent__choices > section:last-child {
  flex: 1 1 220px;
  max-width: 320px;
}
.agent__error {
  margin: 0 0 14px;
  padding: 8px 14px;
  border-radius: var(--r-lg);
  background: var(--tint-red);
  font-size: var(--fs-base);
}
</style>
