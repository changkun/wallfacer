<script setup lang="ts">
// Makes a fleet or changes one. Mounted for one fleet at a time.
import { computed, ref, watch } from 'vue';
import { api } from '../api/client';
import type { Agent, Flow } from '../api/types';
import { useUnsaved } from '../settings/unsaved';
import { useAction } from '../ui/action';
import AppSelect from '../ui/AppSelect.vue';
import { useDialogStore } from '../ui/dialog';
import FleetDrawing from './FleetDrawing.vue';
import FleetSteps from './FleetSteps.vue';
import { INSIDE, WAYS } from './fleetText';
import { bodyOf, problemOf, type Coordination, type FleetDraft } from './flowDraft';
import { shortNameFor } from './shortName';

const props = defineProps<{ start: FleetDraft; agents: Agent[]; taken: ReadonlySet<string> }>();
const emit = defineEmits<{ saved: [slug: string]; close: []; 'open-agent': [slug: string] }>();

const draft = ref<FleetDraft>(JSON.parse(JSON.stringify(props.start)));
/** Whether the person wrote the short name, which else follows the name. */
const named = ref(false);
watch(() => draft.value.name, (name) => {
  if (draft.value.isNew && !named.value) draft.value.slug = shortNameFor(name, props.taken);
}, { immediate: true });
const before = JSON.stringify(draft.value);
const changed = computed(() => JSON.stringify(draft.value) !== before);

// An agent that is renamed, made or deleted meanwhile is so here too.
watch(() => props.agents, (agents) => {
  const titles = new Map(agents.map((a) => [a.slug, a.title || a.slug]));
  draft.value.stages = draft.value.stages.map((stage) => stage.map((s) => ({ ...s, name: titles.get(s.agent) ?? '' })));
});

const ways = (Object.keys(WAYS) as Coordination[]).map((value) => ({ value, ...WAYS[value] }));
const problem = computed(() => problemOf(draft.value, props.taken));
const saving = useAction(async () => {
  const body = bodyOf(draft.value);
  await (draft.value.isNew ? api<Flow>('POST', '/api/flows', body) : api<Flow>('PUT', `/api/flows/${body.slug}`, body));
}, { failed: 'The fleet was not saved.', inline: true });
/** Nothing is lost by leaving once it is saved. */
let saved = false;
async function save() {
  if (problem.value || !await saving.run()) return;
  saved = true;
  emit('saved', draft.value.slug);
}

const dialog = useDialogStore();
const lost = 'What you changed in this fleet is lost.';
useUnsaved(() => changed.value && !saved, lost);
const mayLeave = () => !changed.value || dialog.confirm({
  title: 'Leave without saving?', message: lost, confirmLabel: 'Leave', cancelLabel: 'Go on editing', danger: true,
});
async function cancel() {
  if (await mayLeave()) emit('close');
}
defineExpose({ mayLeave });
</script>

<template>
  <section class="card fleet-editor" aria-label="Edit the fleet">
    <h2>{{ start.isNew ? 'New fleet' : `Edit “${start.name}”` }}</h2>
    <div class="fleet-editor__names">
      <label><span>Name</span><input v-model="draft.name" type="text" class="field" autocomplete="off"></label>
      <label v-if="draft.isNew">
        <span>Short name</span>
        <input v-model.trim="draft.slug" type="text" class="field" autocomplete="off" spellcheck="false" @input="named = true">
        <small>Names its file, and cannot be changed later.</small>
      </label>
    </div>
    <label><span>Description</span><input v-model="draft.description" type="text" class="field" autocomplete="off"></label>
    <div class="fleet-editor__way">
      <span id="fleet-way">How the agents share the work</span>
      <AppSelect v-model="draft.how" :options="ways" aria-label="How the agents share the work" block />
    </div>
    <label v-if="draft.how === 'mesh'" class="fleet-editor__depth">
      <span>Handoffs in a row</span>
      <input v-model.number="draft.depth" type="number" min="0" step="1" class="field">
      <small>How often work can be handed on. 0 is the usual number, 3.</small>
    </label>
    <p v-if="draft.how !== 'sequence'" class="fleet-editor__note">{{ INSIDE }}</p>

    <h3>Agents</h3>
    <FleetSteps v-model="draft.stages" :how="draft.how" :agents="agents" @open="emit('open-agent', $event)" />
    <FleetDrawing v-if="draft.stages.length" class="fleet-editor__drawing" :stages="draft.stages" :how="draft.how" :fleet="draft.isNew ? undefined : draft.slug" @open="emit('open-agent', $event)" />

    <footer>
      <p :class="{ 'fleet-editor__error': saving.error.value }" :role="saving.error.value ? 'alert' : undefined">{{ saving.error.value || (changed ? problem : '') }}</p>
      <button type="button" class="btn ghost" @click="cancel">Cancel</button>
      <button type="button" class="btn" :disabled="!!problem || saving.busy() || !(draft.isNew || draft.inside || changed)" :title="problem" @click="save">{{ saving.busy() ? 'Saving…' : draft.isNew ? 'Add the fleet' : 'Save' }}</button>
    </footer>
  </section>
</template>

<style scoped>
.fleet-editor {
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding: 16px 18px;
}
.fleet-editor > h2,
.fleet-editor > h3 {
  margin: 0;
  font-size: var(--fs-xl);
  font-weight: var(--fw-strong);
  overflow-wrap: anywhere;
}
.fleet-editor > h3 {
  margin: 4px 0 -4px;
  font-size: var(--fs-sm);
  font-weight: var(--fw-medium);
  color: var(--ink-2);
}
.fleet-editor__names {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(220px, 1fr));
  gap: 12px;
}
.fleet-editor label:not(.step__from),
.fleet-editor__way {
  display: flex;
  flex-direction: column;
  gap: 5px;
  min-width: 0;
}
.fleet-editor label > span,
.fleet-editor__way > span {
  font-size: var(--fs-sm);
  font-weight: var(--fw-medium);
  color: var(--ink-2);
}
.fleet-editor small,
.fleet-editor__note {
  margin: 0;
  font-size: var(--fs-sm);
  line-height: 1.5;
  color: var(--ink-3);
}
.fleet-editor__depth > .field {
  width: 90px;
}
.fleet-editor__drawing {
  margin-top: 8px;
}
.fleet-editor > footer {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: flex-end;
  gap: 8px;
  margin-top: 4px;
}
.fleet-editor > footer > p {
  flex: 1 1 200px;
  margin: 0;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.fleet-editor > footer > .fleet-editor__error {
  font-size: var(--fs-base);
  color: var(--err-ink);
}
@media (max-width: 560px) {
  /* Both buttons stay in one row, below the words. */
  .fleet-editor > footer > p:not(:empty) {
    flex-basis: 100%;
  }
}
</style>
