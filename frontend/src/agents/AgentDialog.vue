<script setup lang="ts">
// Shows a built-in agent, or makes or changes one of the person's own. Mounted
// for one agent at a time.
import { computed, ref, watch } from 'vue';
import { api, ApiError } from '../api/client';
import type { Agent } from '../api/types';
import { harnessChoicesWithDefault } from '../harness/choices';
import { HARNESS, labelOf } from '../lib/labels';
import { useUnsaved } from '../settings/unsaved';
import { useConfigStore } from '../stores/config';
import { useAction } from '../ui/action';
import AppDialog from '../ui/AppDialog.vue';
import AppSelect from '../ui/AppSelect.vue';
import AppSwitch from '../ui/AppSwitch.vue';
import { useDialogStore } from '../ui/dialog';
import LoadState from '../ui/LoadState.vue';
import MarkdownField from '../ui/markdown/MarkdownField.vue';
import { useResource } from '../ui/resource';
import { bodyOf, copyOf, formOf, newAgent, problemOf, usesFolders, type AgentForm } from './agentForm';
import { shortNameFor } from './shortName';

const props = defineProps<{
  /** The agent that is shown or changed, or that a copy is made of. */
  slug?: string;
  copy?: boolean;
  taken: ReadonlySet<string>;
  /** The fleets that use it. */
  fleets: string[];
}>();
const emit = defineEmits<{ close: []; saved: []; copy: [] }>();

const config = useConfigStore();
const dialog = useDialogStore();

const listed = (names: string[]) => new Intl.ListFormat('en').format(names.map((n) => `“${n}”`));
const isNew = !props.slug || !!props.copy;
const agent = useResource(async (signal) => (props.slug ? api<Agent>('GET', `/api/agents/${props.slug}`, undefined, signal) : null));
const fixed = computed(() => !isNew && !!agent.data.value?.builtin);

const form = ref<AgentForm>(newAgent());
const before = ref('');
const named = ref(false);
watch(agent.data, (got) => {
  if (got) form.value = props.copy ? copyOf(got) : formOf(got);
  if (isNew) form.value.slug = shortNameFor(form.value.title, props.taken);
  before.value = JSON.stringify(form.value);
});
function rename(title: string) {
  form.value.title = title;
  if (isNew && !named.value) form.value.slug = shortNameFor(title, props.taken);
}
const changed = computed(() => !!before.value && JSON.stringify(form.value) !== before.value);
const problem = computed(() => problemOf(form.value, isNew ? props.taken : undefined));
const harnesses = computed(() => harnessChoicesWithDefault(config.server).map((h) => (h.value ? h : { ...h, label: 'The harness of the task' })));

const title = computed(() => {
  if (!props.slug) return 'New agent';
  if (props.copy) return 'Copy of an agent';
  return agent.data.value?.title || 'Agent';
});

const saving = useAction(() => {
  const body = bodyOf(form.value, agent.data.value ?? undefined);
  return isNew ? api('POST', '/api/agents', body) : api('PUT', `/api/agents/${props.slug}`, body);
}, { failed: 'The agent was not saved.', inline: true });
/** The page can be older than the fleets, so a refusal names those that use the agent now. */
async function deleteIt() {
  try {
    await api('DELETE', `/api/agents/${props.slug}`);
  } catch (e) {
    const users = e instanceof ApiError && e.code === 'agent_in_use' && Array.isArray(e.details.flows) ? e.details.flows.map(String) : [];
    throw users.length ? new Error(`It is used by ${listed(users)}. Remove it from there first.`) : e;
  }
}
const deleting = useAction(deleteIt, { failed: 'The agent was not deleted.', inline: true });
const busy = computed(() => saving.busy() || deleting.busy());
const error = computed(() => saving.error.value || deleting.error.value);

async function save() {
  deleting.clearError();
  if (!problem.value && await saving.run()) emit('saved');
}
async function remove() {
  saving.clearError();
  const sure = await dialog.confirm({ title: 'Delete this agent?', message: `“${agent.data.value?.title}” and its prompt are deleted for good.`, confirmLabel: 'Delete', danger: true });
  if (sure && await deleting.run()) emit('saved');
}
const lost = isNew ? 'The new agent is lost.' : 'What you changed in this agent is lost.';
useUnsaved(() => changed.value, lost);
const mayLeave = () => !changed.value || dialog.confirm({
  title: 'Leave without saving?', message: lost,
  confirmLabel: 'Leave', cancelLabel: 'Go on editing', danger: true,
});
async function cancel() {
  if (await mayLeave()) emit('close');
}
</script>

<template>
  <AppDialog open :title="title" size="wide" :before-close="mayLeave" @close="emit('close')">
    <LoadState :of="agent" failed="The agent could not be loaded.">
      <dl v-if="fixed && agent.data.value" class="agent-facts">
        <dt>What it does</dt><dd>{{ agent.data.value.description }}</dd>
        <dt>Runs with</dt><dd>{{ agent.data.value.harness ? labelOf(HARNESS, agent.data.value.harness, agent.data.value.harness) : 'The harness of the task' }}</dd>
        <dt>Files</dt><dd>{{ usesFolders(agent.data.value) ? 'Works in the folders of the task' : 'Gets an empty folder' }}</dd>
        <dt>Prompt</dt>
        <dd v-if="agent.data.value.prompt_tmpl"><pre tabindex="0">{{ agent.data.value.prompt_tmpl }}</pre></dd>
        <dd v-else>None of its own. Wallfacer writes it from the task.</dd>
      </dl>
      <div v-else class="agent-form">
        <div class="agent-form__names">
          <label><span>Name</span><input :value="form.title" type="text" class="field" autocomplete="off" @input="rename(($event.target as HTMLInputElement).value)"></label>
          <label v-if="isNew">
            <span>Short name</span>
            <input v-model.trim="form.slug" type="text" class="field" autocomplete="off" spellcheck="false" @input="named = true">
            <small>Names its file, and cannot be changed later.</small>
          </label>
        </div>
        <label><span>What it does</span><input v-model="form.description" type="text" class="field" autocomplete="off"></label>
        <div class="agent-form__field">
          <span>Runs with</span>
          <AppSelect v-model="form.harness" :options="harnesses" :placeholder="form.harness" aria-label="Runs with" block />
          <small>One that is chosen here is used in every task, whatever the task says.</small>
        </div>
        <div class="agent-form__field">
          <AppSwitch :on="form.folders" label="Works in the folders of the task" @change="form.folders = $event" />
          <small>It can read and change the files there. Without them it gets an empty folder and can only answer.</small>
        </div>
        <div class="agent-form__field">
          <span>Prompt</span>
          <MarkdownField v-model="form.prompt" :rows="9" small label="Prompt" />
          <small>Comes before the text of the task, or before the answer of another agent. It can stay empty.</small>
        </div>
      </div>
    </LoadState>
    <template #foot>
      <p v-if="error" class="agent-error" role="alert">{{ error }}</p>
      <p v-else-if="fleets.length && !isNew && !fixed" class="agent-uses">Used by {{ listed(fleets) }}. To delete it, remove it from there first.</p>
      <template v-if="fixed">
        <button type="button" class="btn ghost" @click="emit('close')">Close</button>
        <button type="button" class="btn" @click="emit('copy')">Make a copy</button>
      </template>
      <template v-else>
        <button v-if="!isNew && agent.data.value" type="button" class="btn ghost danger" :disabled="busy || !!fleets.length" @click="remove">Delete</button>
        <button v-if="!isNew && agent.data.value" type="button" class="btn ghost" :disabled="busy || changed" :title="changed ? 'Save or leave out the changes first' : undefined" @click="emit('copy')">Make a copy</button>
        <button type="button" class="btn ghost" @click="cancel">Cancel</button>
        <button type="button" class="btn" :disabled="!!problem || busy || agent.data.value === undefined || (!isNew && !changed)" :title="problem" @click="save">{{ saving.busy() ? 'Saving…' : isNew ? 'Add the agent' : 'Save' }}</button>
      </template>
    </template>
  </AppDialog>
</template>

<style scoped>
.agent-form {
  display: flex;
  flex-direction: column;
  gap: 14px;
}
.agent-form__names {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(220px, 1fr));
  gap: 12px;
}
.agent-form label,
.agent-form__field {
  display: flex;
  flex-direction: column;
  align-items: stretch;
  gap: 5px;
  min-width: 0;
}
.agent-form label > span,
.agent-form__field > span {
  font-size: var(--fs-sm);
  font-weight: var(--fw-medium);
  color: var(--ink-2);
}
.agent-form small,
.agent-uses {
  font-size: var(--fs-sm);
  line-height: 1.5;
  color: var(--ink-3);
}
.agent-uses {
  flex: 1 1 200px;
  margin: 0;
}
.agent-facts {
  display: grid;
  grid-template-columns: 110px minmax(0, 1fr);
  gap: 10px 14px;
  margin: 0;
  font-size: var(--fs-base);
  line-height: 1.5;
}
.agent-facts > dt {
  color: var(--ink-3);
}
.agent-facts > dd {
  margin: 0;
  overflow-wrap: anywhere;
}
.agent-facts pre {
  max-height: 46vh;
  margin: 0;
  padding: 10px 12px;
  overflow: auto;
  border-radius: var(--r-sm);
  background: var(--bg-sunk);
  font: var(--fs-base) / 1.55 var(--font-sans);
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
.agent-error {
  flex: 1 1 200px;
  margin: 0;
  color: var(--err-ink);
}
@media (max-width: 560px) {
  .agent-facts {
    grid-template-columns: minmax(0, 1fr);
    gap: 2px;
  }
  .agent-facts > dd {
    margin-bottom: 10px;
  }
}
</style>
