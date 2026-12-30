<script setup lang="ts">
// The page of a workflow. It is read and changed as a list, and where there is room a drawing
// above is its picture, which also shows how the agents did in a run. Mounted for one workflow
// at a time.
import { computed, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import type { Agent } from '../api/types';
import { t } from '../i18n';
import { useNow } from '../lib/useNow';
import { PHONE, useMedia } from '../lib/useSize';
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
import { runsOf } from './usage';
import { bodyOf, problemOf, type Coordination, type Workflow } from './workflow';
import WorkflowDrawing from './WorkflowDrawing.vue';
import WorkflowSteps from './WorkflowSteps.vue';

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
  failed: t('The workflow was not saved.'), lost: t('Your changes to this workflow will be lost.'),
});
// An agent that is renamed or deleted meanwhile is so here too.
watch(() => props.agents, (agents) => {
  const titles = new Map(agents.map((a) => [a.slug, a.title || a.slug]));
  amend((w) => ({ ...w, stages: w.stages.map((stage) => stage.map((s) => ({ ...s, name: titles.get(s.agent) ?? '' }))) }));
});

const phone = useMedia(PHONE);
const bySlug = computed(() => new Map(props.agents.map((a) => [a.slug, a])));

const WAYS: { value: Coordination; label: string; hint: string }[] = [
  { value: 'sequence', label: t('Sequence'), hint: t('One after the other') },
  { value: 'lead', label: t('Delegated'), hint: t('The first agent gives parts to the others') },
  { value: 'mesh', label: t('Handoffs'), hint: t('Every agent can pass work on') },
];

const deleting = useAction(() => call('DELETE /api/flows/{slug}', { slug }), { failed: t('The workflow was not deleted.') });
async function remove() {
  const sure = await dialog.confirm({
    title: t('Delete workflow?'), message: t('“{0}” will be permanently deleted. Tasks and routines that use it will run with a single agent.', props.start.name),
    confirmLabel: t('Delete'), danger: true,
  });
  if (!sure || !await deleting.run()) return;
  forget();
  emit('deleted');
}
const choosing = useAction((on: boolean) => workspaces.update(workspace.id, { workflow: on ? slug : '' }), { failed: t('The default was not changed.') });

const MENU = {
  usual: { id: 'usual', label: t('Default') },
  copy: { id: 'copy', label: t('Duplicate'), icon: 'copy' },
  delete: { id: 'delete', label: t('Delete'), icon: 'trash', danger: true, separated: true },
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
const show = (task: string) => router.replace({ query: { ...route.query, run: task === shown.value ? undefined : task } });
</script>

<template>
  <DefinitionPage
    :title="start.name" :description="start.description" :workflow="slug" :unsaved="!builtin && unsaved" :changed="changed" :saving="saving.busy()" :error="saving.error.value"
    @save="saving.run()" @started="show"
  >
    <template v-if="!builtin" #name>
      <NameFields v-model:name="draft.name" v-model:description="draft.description" placeholder="Workflow name" about="Description" />
    </template>
    <template v-if="slug" #actions>
      <button v-if="builtin && !barIsTight" type="button" class="btn quiet" title="Built-in workflows cannot be edited" @click="emit('copy')">Duplicate</button>
      <BarMenu :items="menu" label="More actions" :disabled="deleting.busy() || choosing.busy()" @select="pick" />
    </template>

    <template v-if="!phone && draft.stages.length" #picture>
      <div class="workflow__picture" :class="{ 'workflow__picture--changes': !builtin }"><WorkflowDrawing :stages="draft.stages" :how="draft.how" :agents="bySlug" :states="states" /></div>
    </template>
    <section class="group" aria-label="Steps">
      <header class="group-head">
        <h2>Steps</h2>
        <template v-if="!builtin">
          <label v-if="draft.how === 'mesh'" class="workflow__limit" title="Handoffs before an answer"><span>Limit</span> <input v-model.number="draft.depth" type="number" class="field" min="1" step="1"></label>
          <AppSelect v-model="draft.how" :options="WAYS" aria-label="Order" title="Order" small />
        </template>
      </header>
      <WorkflowSteps v-model="draft.stages" :how="draft.how" :agents="bySlug" :builtin="builtin" :states="phone ? states : undefined" />
    </section>
    <template v-if="slug" #runs><TaskRuns :runs="runsOf(tasks.tasks, slug)" :shown="phone ? undefined : shown" @show="show" /></template>
  </DefinitionPage>
</template>

<style scoped>
.workflow__limit {
  display: flex;
  align-items: center;
  gap: 8px;
  color: var(--ink-2);
}
.workflow__limit > .field {
  width: 64px;
}
/* The list below stays where it is while an agent is put beside another or can send work back. */
.workflow__picture {
  display: grid;
  align-items: center;
  margin-bottom: 24px;
}
.workflow__picture--changes {
  min-height: 152px;
}
</style>
