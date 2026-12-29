<script setup lang="ts">
// The page of a workflow. Its drawing is what a person builds it with, and shows how the
// agents did in a run. Mounted for one workflow at a time.
import { computed, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import type { Agent } from '../api/types';
import { useNow } from '../lib/useNow';
import { call } from '../stores/call';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useTaskStore } from '../stores/tasks';
import { useWorkspacesStore } from '../stores/workspaces';
import TaskRuns from '../task/TaskRuns.vue';
import { useAction } from '../ui/action';
import { barIsTight } from '../ui/bar';
import BarMenu from '../ui/BarMenu.vue';
import AppSelect from '../ui/AppSelect.vue';
import { useDialogStore } from '../ui/dialog';
import { useResource } from '../ui/resource';
import DefinitionPage from './DefinitionPage.vue';
import { useDraft } from './draft';
import NameFields from './NameFields.vue';
import { statesOf } from './run';
import { shortNameFor } from './shortName';
import StepSettings from './StepSettings.vue';
import { runsOf } from './usage';
import { added, bodyOf, problemOf, type Coordination, type Workflow } from './workflow';
import WorkflowDrawing from './WorkflowDrawing.vue';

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
const { draft, changed, unsaved, saving, amend, forget } = useDraft<Workflow>(props.start, {
  isNew: !slug, problemOf,
  async save(workflow) {
    const to = slug || shortNameFor(workflow.name, props.taken, 'workflow');
    const body = bodyOf(workflow, to);
    await (slug ? call('PUT /api/flows/{slug}', { slug, body }) : call('POST /api/flows', { body }));
    return to;
  },
  onSaved: (to) => emit('saved', to),
  failed: 'The workflow was not saved.', lost: 'Your changes to this workflow will be lost.',
});
// An agent that is renamed or deleted meanwhile is so here too.
watch(() => props.agents, (agents) => {
  const titles = new Map(agents.map((a) => [a.slug, a.title || a.slug]));
  amend((w) => ({ ...w, stages: w.stages.map((stage) => stage.map((s) => ({ ...s, name: titles.get(s.agent) ?? '' }))) }));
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

const WAYS: { value: Coordination; label: string }[] = [
  { value: 'sequence', label: 'Sequence' }, { value: 'lead', label: 'Delegated' }, { value: 'mesh', label: 'Handoffs' },
];

const deleting = useAction(() => call('DELETE /api/flows/{slug}', { slug }), { failed: 'The workflow was not deleted.' });
async function remove() {
  const sure = await dialog.confirm({
    title: 'Delete workflow?', message: `“${props.start.name}” will be permanently deleted. Tasks and routines that use it will run with a single agent.`,
    confirmLabel: 'Delete', danger: true,
  });
  if (!sure || !await deleting.run()) return;
  forget();
  emit('deleted');
}
const choosing = useAction((on: boolean) => workspaces.update(workspace.id, { workflow: on ? slug : '' }), { failed: 'The default was not changed.' });

const MENU = {
  usual: { id: 'usual', label: 'Default' },
  copy: { id: 'copy', label: 'Duplicate', icon: 'copy' },
  delete: { id: 'delete', label: 'Delete', icon: 'trash', danger: true, separated: true },
} as const;
// One that comes with Wallfacer has a button for a copy, where there is room.
const menu = computed(() => [{ ...MENU.usual, checked: !!props.usual }, ...!props.builtin ? [MENU.copy, MENU.delete] : barIsTight.value ? [MENU.copy] : []]);
function pick(id: keyof typeof MENU) {
  if (id === 'usual') void choosing.run(!props.usual);
  else if (id === 'copy') emit('copy');
  else void remove();
}

const shown = computed(() => (typeof route.query.run === 'string' ? route.query.run : ''));
const run = computed(() => (shown.value ? tasks.find(shown.value) : undefined));
const usage = useResource(
  async (signal) => (shown.value ? call('GET /tasks/{id}/turn-usage', { id: shown.value, signal }) : []),
  { reloadOn: [() => `${shown.value} ${run.value?.turns}`] },
);
const states = computed(() => (run.value ? statesOf(run.value, usage.data.value ?? [], now.value) : undefined));
const show = (task: string) => router.replace({ query: task === shown.value ? {} : { run: task } });
</script>

<template>
  <DefinitionPage
    :title="start.name" :description="start.description" :workflow="slug" :unsaved="!builtin && unsaved" :changed="changed" :saving="saving.busy()" :error="saving.error.value"
    @save="saving.run()" @started="router.replace({ query: { run: $event } })"
  >
    <template v-if="!builtin" #name>
      <NameFields v-model:name="draft.name" v-model:description="draft.description" placeholder="Workflow name" about="Description" />
    </template>
    <template v-if="slug" #actions>
      <button v-if="builtin && !barIsTight" type="button" class="btn ghost" title="Built-in workflows cannot be edited" @click="emit('copy')">Duplicate</button>
      <BarMenu :items="menu" label="More actions" :disabled="deleting.busy() || choosing.busy()" @select="pick" />
    </template>

    <div v-if="!builtin" class="workflow__how">
      <div class="workflow__of"><span>Order</span> <AppSelect v-model="draft.how" :options="WAYS" aria-label="Order" /></div>
      <label v-if="draft.how === 'mesh'" class="workflow__of" title="Handoffs before an answer"><span>Limit</span> <input v-model.number="draft.depth" type="number" class="field" min="1" step="1"></label>
    </div>
    <WorkflowDrawing
      class="workflow__drawing" :stages="draft.stages" :how="draft.how" :offered="offered" :selected="step?.agent ?? ''" :agents="bySlug" :states="states"
      @select="chosen = $event" @add="add"
    />
    <StepSettings v-if="step" v-model="draft.stages" :step="step" :agent="bySlug.get(step.agent)" :how="draft.how" :builtin="builtin" />
    <template v-if="slug" #runs><TaskRuns :runs="runsOf(tasks.tasks, slug)" :shown="shown" @show="show" /></template>
  </DefinitionPage>
</template>

<style scoped>
.workflow__how {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px 20px;
  font-size: var(--fs-base);
}
.workflow__of {
  display: flex;
  align-items: center;
  gap: 8px;
}
.workflow__of > .field {
  width: 64px;
}
.workflow__drawing {
  margin: 12px 0 24px;
}
</style>
