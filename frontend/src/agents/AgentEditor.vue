<script setup lang="ts">
// The page of an agent of the person's own, or of a new one: what it is told, what it does
// with files, and its model. Mounted for one agent at a time.
import { computed } from 'vue';
import { ApiError } from '../api/client';
import type { Agent, Flow } from '../api/types';
import { t } from '../i18n';
import { listed, quoted } from '../lib/format';
import { workflowLink } from '../lib/links';
import ModelField from '../models/ModelField.vue';
import { chosenModel, readsAnyway } from '../models/models';
import { call } from '../stores/call';
import { useConfigStore } from '../stores/config';
import { useTaskStore } from '../stores/tasks';
import TaskRuns from '../task/TaskRuns.vue';
import { useAction } from '../ui/action';
import BarMenu from '../ui/BarMenu.vue';
import AppSegments from '../ui/AppSegments.vue';
import { useDialogStore } from '../ui/dialog';
import MarkdownField from '../ui/markdown/MarkdownField.vue';
import { NO_MODEL, bodyOf, FILES, type AgentForm } from './agentForm';
import DefinitionPage from './DefinitionPage.vue';
import { alone } from './definitions';
import { useDraft } from './draft';
import MarkField from './MarkField.vue';
import NameFields from './NameFields.vue';
import { shortNameFor } from './shortName';
import { runsOfAgent } from './usage';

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
const { draft: form, changed, unsaved, saving, forget } = useDraft<AgentForm>(props.start, {
  isNew: !slug, written: props.written,
  problemOf: (agent) => (agent.title.trim() ? '' : t('Enter a name.')),
  async save(agent) {
    const to = slug || shortNameFor(agent.title, props.taken, 'agent');
    const body = bodyOf(agent, to, props.agent);
    await (slug ? call('PUT /api/agents/{slug}', { slug, body }) : call('POST /api/agents', { body }));
    return to;
  },
  onSaved: (to) => emit('saved', to),
  failed: t('The agent was not saved.'), lost: slug ? t('Your changes to this agent will be lost.') : t('This new agent will be lost.'),
});
const model = computed({
  get: () => chosenModel(config.server, form.value),
  set: (to) => Object.assign(form.value, { model: to, harness: '' }),
});
const readers = computed(() => (form.value.files === 'none' ? readsAnyway(config.server, model.value) : []));

/** The page can be older than the workflows, so a refusal names those that use the agent now. */
async function deleteIt() {
  try {
    await call('DELETE /api/agents/{slug}', { slug });
  } catch (e) {
    const users = e instanceof ApiError && e.code === 'agent_in_use' && Array.isArray(e.details.flows) ? e.details.flows.map(String) : [];
    throw users.length ? new Error(t('It is used by {0}. Remove it there first.', quoted(users))) : e;
  }
}
const deleting = useAction(deleteIt, { failed: t('The agent was not deleted.') });
async function remove() {
  const sure = await dialog.confirm({ title: t('Delete agent?'), message: t('“{0}” will be permanently deleted.', props.agent!.title), confirmLabel: t('Delete'), danger: true });
  if (!sure || !await deleting.run()) return;
  forget();
  emit('deleted');
}
const menu = computed(() => [
  { id: 'copy', label: t('Duplicate'), icon: 'copy' } as const,
  { id: 'delete', label: t('Delete'), icon: 'trash', danger: true, separated: true, disabled: !!props.usedBy?.length, hint: props.usedBy?.length ? t('Used by a workflow') : undefined } as const,
]);
</script>

<template>
  <DefinitionPage
    :title="agent && !copy ? agent.title : ''" :workflow="slug && alone(slug)" :unsaved="unsaved" :changed="changed" :saving="saving.busy()" :error="saving.error.value"
    @save="saving.run()"
  >
    <template #name><NameFields v-model:name="form.title" v-model:description="form.description" placeholder="Agent name" about="Description">
      <template #mark><MarkField v-model="form.icon" :name="form.title" /></template>
    </NameFields></template>
    <template v-if="slug" #actions><BarMenu :items="menu" label="More actions" :disabled="deleting.busy()" @select="$event === 'copy' ? emit('copy') : remove()" /></template>

    <section aria-label="Instructions">
      <h2 class="agent__told">Instructions</h2>
      <MarkdownField v-model="form.prompt" :rows="5" kind="agent" label="Instructions" placeholder="You are a security reviewer. Look for unchecked input…" />
    </section>
    <div class="group agent__settings"><div class="rows">
      <div class="row">
        <span class="row-main">
          <span class="row-title">Files</span>
          <span v-if="readers.length" class="row-help">{{ listed(readers) }} can still read files</span>
        </span>
        <AppSegments v-model="form.files" class="row-end" :options="FILES" label="Files" />
      </div>
      <div class="row">
        <span class="row-main"><span class="row-title">Model</span></span>
        <span class="row-end"><ModelField small v-model="model" label="Model" :none="NO_MODEL" /></span>
      </div>
      <div v-if="usedBy?.length" class="row">
        <span class="row-main"><span class="row-title">Workflows</span></span>
        <span class="agent__used"><template v-for="(f, i) in usedBy" :key="f.slug">{{ i ? t(', ') : '' }}<RouterLink class="reach link" :to="workflowLink(f.slug)" :aria-current="undefined">{{ f.name || f.slug }}</RouterLink></template></span>
      </div>
    </div></div>
    <template v-if="slug" #runs><TaskRuns :runs="runsOfAgent(tasks.tasks, slug)" /></template>
  </DefinitionPage>
</template>

<style scoped>
.agent__told {
  margin: 0 0 8px;
  font-size: var(--fs-base);
  font-weight: var(--fw-medium);
}
.agent__settings {
  margin-top: 16px;
}
.agent__used {
  text-align: right;
}
</style>
