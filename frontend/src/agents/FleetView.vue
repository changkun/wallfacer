<script setup lang="ts">
// A fleet as it is saved: what it does, its drawing, and how its agents did in
// one of its runs.
import { computed, ref } from 'vue';
import { api } from '../api/client';
import type { Flow, TaskTrace } from '../api/types';
import { instant } from '../lib/format';
import { TASK_STATUS } from '../lib/labels';
import { inWorkspace } from '../stores/openWorkspace';
import { useTaskStore } from '../stores/tasks';
import { taskName } from '../task/dependencies';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import AppSelect from '../ui/AppSelect.vue';
import { useDialogStore } from '../ui/dialog';
import { useResource } from '../ui/resource';
import FleetDrawing from './FleetDrawing.vue';
import { INSIDE, noteOf, whatItDoes } from './fleetText';
import { coordinationOf, stagesOf } from './flowDraft';

const props = defineProps<{ fleet: Flow }>();
const emit = defineEmits<{ edit: []; copy: []; deleted: []; 'open-agent': [slug: string] }>();

const tasks = useTaskStore();
const dialog = useDialogStore();

const how = computed(() => coordinationOf(props.fleet));
const stages = computed(() => stagesOf(props.fleet.steps));
const missing = computed(() => stages.value.flat().filter((s) => !s.name).map((s) => `“${s.agent}”`));
const inside = computed(() => how.value !== 'sequence' || !!props.fleet.agentic);

const runs = computed(() => tasks.tasks.filter((t) => t.flow_id === props.fleet.slug && t.trace).sort((a, b) => instant(b.created_at) - instant(a.created_at)));
const run = ref('');
const choices = computed(() => [
  { value: '', label: 'No run' },
  ...runs.value.map((t) => ({ value: t.id, label: taskName(t), hint: TASK_STATUS[t.status].label })),
]);
const trace = useResource(
  async (signal) => (run.value ? api<TaskTrace>('GET', inWorkspace(`/tasks/${run.value}/trace`), undefined, signal) : null),
  { reloadOn: [() => runs.value.find((t) => t.id === run.value)?.updated_at], forgetOn: [run] },
);
// The runtime names each agent of a run by its short name.
const states = computed(() => Object.fromEntries((trace.data.value?.nodes ?? []).map((n) => [n.name, n.status])));

const deleting = useAction(() => api('DELETE', `/api/flows/${props.fleet.slug}`), { failed: 'The fleet was not deleted.' });
async function remove() {
  const sure = await dialog.confirm({
    title: 'Delete this fleet?', message: `“${props.fleet.name}” is deleted for good. Tasks and routines that use it run with the built-in fleet from then on.`,
    confirmLabel: 'Delete', danger: true,
  });
  if (sure && await deleting.run()) emit('deleted');
}
</script>

<template>
  <section class="card fleet" :aria-label="fleet.name">
    <header class="fleet__head">
      <div class="fleet__name">
        <h2>{{ fleet.name || fleet.slug }}</h2>
        <p v-if="fleet.description">{{ fleet.description }}</p>
      </div>
      <div class="fleet__actions">
        <button v-if="!fleet.builtin" type="button" class="btn quiet" @click="emit('edit')"><AppIcon name="edit" :size="12" /> Edit</button>
        <button type="button" class="btn quiet" @click="emit('copy')"><AppIcon name="copy" :size="12" /> Make a copy</button>
        <button v-if="!fleet.builtin" type="button" class="icon-btn danger" aria-label="Delete the fleet" title="Delete the fleet" :disabled="deleting.busy()" @click="remove"><AppIcon name="trash" /></button>
      </div>
    </header>
    <p v-if="missing.length" class="fleet__warning" role="alert">
      <AppIcon name="alert" :size="14" /> This fleet names {{ missing.length > 1 ? 'agents that do' : 'an agent that does' }} not exist: {{ missing.join(', ') }}. Tasks that use it fail until you edit it.
    </p>
    <p class="fleet__about">{{ whatItDoes(fleet) }}</p>
    <p v-if="inside" class="fleet__about">{{ INSIDE }}<template v-if="how === 'sequence'"> Edit and save it, and its agents run like those of other fleets in a fixed order, each on its own model.</template></p>
    <div v-if="runs.length" class="fleet__run">
      <span>Show a run</span>
      <AppSelect v-model="run" :options="choices" aria-label="Show a run" small />
      <span v-if="trace.error.value" class="fleet__failed" role="alert">The run could not be loaded. {{ trace.error.value }}</span>
    </div>
    <div class="fleet__drawing">
      <FleetDrawing :key="fleet.slug" :stages="stages" :how="how" :fleet="fleet.slug" :states="states" @open="emit('open-agent', $event)" />
    </div>
    <p v-if="fleet.builtin && stages.flat().some((s) => noteOf(s, how))" class="fleet__hint">It stays as it is. To change something, make a copy and choose the copy for a task.</p>
  </section>
</template>

<style scoped>
.fleet {
  padding: 16px 18px 18px;
}
.fleet__head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}
.fleet__name {
  flex: 1 1 220px;
  min-width: 0;
}
.fleet__name > h2 {
  margin: 0;
  font-size: var(--fs-xl);
  font-weight: var(--fw-strong);
  line-height: 1.3;
  overflow-wrap: anywhere;
}
.fleet__name > p {
  margin: 2px 0 0;
  font-size: var(--fs-base);
  color: var(--ink-2);
  overflow-wrap: anywhere;
}
.fleet__actions {
  display: flex;
  align-items: center;
  gap: 6px;
}
.fleet__about,
.fleet__hint {
  max-width: 78ch;
  margin: 10px 0 0;
  font-size: var(--fs-base);
  line-height: 1.5;
  color: var(--ink-3);
}
.fleet__warning {
  display: flex;
  gap: 8px;
  margin: 12px 0 0;
  padding: 8px 12px;
  border-radius: var(--r-sm);
  background: var(--tint-red);
  font-size: var(--fs-base);
  line-height: 1.45;
}
.fleet__warning > svg {
  flex: none;
  margin-top: 2px;
  color: var(--err-ink);
}
.fleet__run {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  margin-top: 12px;
  font-size: var(--fs-base);
  color: var(--ink-2);
}
.fleet__failed {
  color: var(--err-ink);
}
.fleet__drawing {
  margin-top: 20px;
}
</style>
