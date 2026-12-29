<script setup lang="ts">
// The page of a workflow. Its drawing is what a person builds it with, and shows how the
// agents did in a run. Mounted for one workflow at a time.
import { computed, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import type { Agent } from '../api/types';
import { useNow } from '../lib/useNow';
import { useUnsaved } from '../settings/unsaved';
import { call } from '../stores/call';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useTaskStore } from '../stores/tasks';
import { useWorkspacesStore } from '../stores/workspaces';
import { useAction } from '../ui/action';
import BarMenu from '../ui/BarMenu.vue';
import AppSelect from '../ui/AppSelect.vue';
import { useDialogStore } from '../ui/dialog';
import PageFrame from '../ui/PageFrame.vue';
import { useResource } from '../ui/resource';
import NameFields from './NameFields.vue';
import { statesOf } from './run';
import { shortNameFor } from './shortName';
import StepSettings from './StepSettings.vue';
import TryDialog from './TryDialog.vue';
import { added, bodyOf, problemOf, type Coordination, type Workflow } from './workflow';
import WorkflowDrawing from './WorkflowDrawing.vue';
import WorkflowRuns from './WorkflowRuns.vue';

const props = defineProps<{
  /** As it is saved, or how a new one begins, which has no short name. */
  start: Workflow;
  builtin?: boolean;
  /** Those that can be in a workflow. */
  agents: Agent[];
  taken: ReadonlySet<string>;
  /** Whether new tasks get it. */
  usual?: boolean;
}>();
const emit = defineEmits<{ saved: [slug: string]; copy: []; deleted: [] }>();

const route = useRoute();
const router = useRouter();
const dialog = useDialogStore();
const workspace = useOpenWorkspaceStore();
const workspaces = useWorkspacesStore();
const tasks = useTaskStore();
const now = useNow();

const { slug } = props.start;
const text = (w: Workflow) => JSON.stringify(w);
const draft = ref<Workflow>(JSON.parse(text(props.start)) as Workflow);
const before = ref(text(draft.value));
const changed = computed(() => text(draft.value) !== before.value);
// An agent that is renamed or deleted meanwhile is so here too.
watch(() => props.agents, (agents) => {
  const titles = new Map(agents.map((a) => [a.slug, a.title || a.slug]));
  const named = (w: Workflow): Workflow => ({ ...w, stages: w.stages.map((stage) => stage.map((s) => ({ ...s, name: titles.get(s.agent) ?? '' }))) });
  [draft.value, before.value] = [named(draft.value), text(named(JSON.parse(before.value) as Workflow))];
});

const steps = computed(() => draft.value.stages.flat());
const bySlug = computed(() => new Map(props.agents.map((a) => [a.slug, a])));
const offered = computed(() => (props.builtin ? undefined : props.agents.filter((a) => !steps.value.some((s) => s.agent === a.slug))));
const chosen = ref('');
/** The first one, until another is chosen and after that is taken out. */
const step = computed(() => steps.value.find((s) => s.agent === chosen.value) ?? steps.value[0]);
function add(agent: string, at: number) {
  draft.value.stages = added(draft.value.stages, props.agents.find((a) => a.slug === agent)!, at);
  chosen.value = agent;
}

/** They end the sentence "The agents work …". */
const WAYS: { value: Coordination; label: string; hint: string }[] = [
  { value: 'sequence', label: 'in the order of the drawing', hint: 'One after the other, or some at the same time' },
  { value: 'lead', label: 'as the first one hands it out', hint: 'It gets the answers, and says what the work has come to' },
  { value: 'mesh', label: 'and hand it on to each other', hint: 'Each one can ask another, and gets its answer' },
];

const problem = computed(() => problemOf(draft.value));
const saving = useAction(async () => {
  const to = slug || shortNameFor(draft.value.name, props.taken, 'workflow');
  const body = bodyOf(draft.value, to);
  await (slug ? call('PUT /api/flows/{slug}', { slug, body }) : call('POST /api/flows', { body }));
  before.value = text(draft.value);
  emit('saved', to);
}, { failed: 'The workflow was not saved.', inline: true });
useUnsaved(() => changed.value, 'What you changed in this workflow is lost.');

const deleting = useAction(() => call('DELETE /api/flows/{slug}', { slug }), { failed: 'The workflow was not deleted.' });
async function remove() {
  const sure = await dialog.confirm({
    title: 'Delete this workflow?', message: `“${props.start.name}” is deleted for good. In tasks and routines that use it, one agent does the work from then on.`,
    confirmLabel: 'Delete', danger: true,
  });
  if (!sure || !await deleting.run()) return;
  before.value = text(draft.value);
  emit('deleted');
}
const choosing = useAction((on: boolean) => workspaces.update(workspace.id, { workflow: on ? slug : '' }), { failed: 'Nothing was changed.' });

const MENU = {
  usual: { id: 'usual', label: 'Use as the default', hint: 'For new tasks for which nothing else is chosen' },
  copy: { id: 'copy', label: 'Make a copy', icon: 'copy' },
  delete: { id: 'delete', label: 'Delete', icon: 'trash', danger: true, separated: true },
} as const;
const menu = computed(() => [{ ...MENU.usual, checked: !!props.usual }, ...props.builtin ? [] : [MENU.copy, MENU.delete]]);
function pick(id: keyof typeof MENU) {
  if (id === 'usual') void choosing.run(!props.usual);
  else if (id === 'copy') emit('copy');
  else void remove();
}

const trying = ref(false);
const shown = computed(() => (typeof route.query.run === 'string' ? route.query.run : ''));
const run = computed(() => (shown.value ? tasks.find(shown.value) : undefined));
const usage = useResource(
  async (signal) => (shown.value ? call('GET /tasks/{id}/turn-usage', { id: shown.value, signal }) : []),
  { reloadOn: [() => `${shown.value} ${run.value?.turns}`] },
);
const states = computed(() => (run.value ? statesOf(run.value, usage.data.value ?? [], now.value) : undefined));
const show = (task: string) => router.replace({ query: task === shown.value ? {} : { run: task } });
function started(task: string) {
  trying.value = false;
  void router.replace({ query: { run: task } });
}
</script>

<template>
  <PageFrame :title="start.name" :description="start.description" width="full">
    <template v-if="!builtin" #name>
      <NameFields v-model:name="draft.name" v-model:description="draft.description" placeholder="Name of the workflow" about="What it is for" />
    </template>
    <template #actions>
      <button v-if="builtin" type="button" class="btn ghost" title="A copy can be changed" @click="emit('copy')">Make a copy</button>
      <button v-if="slug" type="button" class="btn ghost" :disabled="changed" :title="changed ? 'Save the changes first' : undefined" @click="trying = true">Try it</button>
      <button v-if="!builtin" type="button" class="btn" :disabled="!!problem || !changed || saving.busy()" :title="problem" @click="saving.run()">{{ saving.busy() ? 'Saving…' : 'Save' }}</button>
      <BarMenu v-if="slug" :items="menu" label="More for the workflow" :disabled="deleting.busy() || choosing.busy()" @select="pick" />
    </template>

    <p v-if="saving.error.value" class="workflow__error" role="alert">{{ saving.error.value }}</p>
    <div v-if="!builtin" class="workflow__how">
      <span>The agents work</span>
      <AppSelect v-model="draft.how" :options="WAYS" aria-label="How the agents share the work" small />
      <label v-if="draft.how === 'mesh'">up to <input v-model.number="draft.depth" type="number" class="field" min="1" step="1" aria-label="How often in a row"> times in a row</label>
    </div>
    <WorkflowDrawing
      class="workflow__drawing" :stages="draft.stages" :how="draft.how" :offered="offered" :selected="step?.agent ?? ''" :agents="bySlug" :states="states"
      @select="chosen = $event" @add="add"
    />
    <StepSettings v-if="step" v-model="draft.stages" :step="step" :agent="bySlug.get(step.agent)" :how="draft.how" :builtin="builtin" />
    <p v-else class="workflow__empty">Press + to put in the first agent.</p>
    <WorkflowRuns v-if="slug" :workflow="slug" :shown="shown" @show="show" />
    <TryDialog v-if="trying" :workflow="slug" :name="start.name" @close="trying = false" @started="started" />
  </PageFrame>
</template>

<style scoped>
.workflow__error {
  margin: 0 0 14px;
  padding: 8px 14px;
  border-radius: var(--r-lg);
  background: var(--tint-red);
  font-size: var(--fs-base);
}
.workflow__how {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0 4px;
  min-height: 28px;
  font-size: var(--fs-base);
  color: var(--ink-2);
}
.workflow__how .field {
  display: inline-block;
  width: 56px;
  min-height: max(24px, var(--touch));
}
.workflow__drawing {
  margin: 12px 0 24px;
}
.workflow__empty {
  margin: 0;
  font-size: var(--fs-base);
  color: var(--ink-3);
  text-align: center;
}
</style>
