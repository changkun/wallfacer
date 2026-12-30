<script setup lang="ts">
// Everything that can be set for a task, for a new one and for one in the backlog: a sheet with the
// text, under it a row for each thing that is set, and one line at the foot (styles/sheet.css).
import { computed, ref } from 'vue';
import { USUAL } from '../agents/definitions';
import type { AttachedFile } from '../api/types';
import FilesField from '../attachments/FilesField.vue';
import { fileOf, unsent } from '../attachments/files';
import { fileSource } from '../chat/mentions';
import { useMedia } from '../lib/useSize';
import ModelField from '../models/ModelField.vue';
import { chosenModel } from '../models/models';
import ProjectSelect from '../projects/ProjectSelect.vue';
import { useProjectsStore } from '../projects/projects';
import { useRulesStore } from '../rules/rules';
import { useConfigStore } from '../stores/config';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useTaskStore } from '../stores/tasks';
import type { MenuItem } from '../ui/AppMenu.vue';
import UnderField from '../ui/markdown/UnderField.vue';
import { isSubmit } from '../ui/shortcuts';
import BudgetField from './BudgetField.vue';
import DependencyPicker from './DependencyPicker.vue';
import IssueLine from './IssueLine.vue';
import IssuePicker from './IssuePicker.vue';
import OptionRows from './OptionRows.vue';
import { useOptions } from './options';
import { taskTexts } from './readyTexts';
import RequirementsField from './RequirementsField.vue';
import ScheduleField from './ScheduleField.vue';
import SplitChoice from './SplitChoice.vue';
import TagField from './TagField.vue';
import { isBlocked, keepStart, paragraphs, type Beginning, type TaskForm } from './taskForm';
import WorkflowField from './WorkflowField.vue';

const form = defineModel<TaskForm>({ required: true });
const props = defineProps<{
  /** The task that is changed; without one, the form makes a new task. */
  taskId?: string;
  /** It is a routine, which always repeats. One that exists keeps its workflow and its tags. */
  routine?: boolean;
  /** It is put on the schedule, so it has a time. */
  timed?: boolean;
}>();
const emit = defineEmits<{ submit: [] }>();

const onPhone = useMedia('(max-width: 720px)');
const config = useConfigStore();
const rules = useRulesStore();
const projects = useProjectsStore();

const ways = computed((): Beginning[] => {
  if (props.routine) return ['repeat'];
  if (props.taskId) return ['later', 'at'];
  return [...(props.timed ? [] : ['later', 'now'] as const), 'at', ...(form.value.about ? [] : ['repeat'] as const)];
});
const tasks = useTaskStore();
const blocked = computed(() => isBlocked(form.value, tasks.find));
/** Now becomes Later while another task blocks it, and is Now again without that one. */
const begin = computed({
  get: () => (form.value.begin === 'now' && blocked.value ? 'later' : form.value.begin),
  set: (way) => {
    if (!props.taskId) keepStart(way);
    form.value.begin = way;
  },
});
const repeats = computed(() => form.value.begin === 'repeat');
/** How many tasks the prompt can become, or 0 for one. */
const splits = computed(() => {
  const parts = props.taskId || repeats.value || form.value.about ? 0 : paragraphs(form.value.prompt).length;
  return parts > 1 ? parts : 0;
});

const workspace = useOpenWorkspaceStore();
const fromIssue = computed(() => (
  !props.taskId && !repeats.value && !form.value.about && !(form.value.split && splits.value)
  && (!!workspace.state?.github?.length || !!workspace.state?.linear)));

const chosen = computed({
  get: () => chosenModel(config.server, form.value),
  set: (model) => Object.assign(form.value, { model, harness: '' }),
});
const kept = computed(() => (props.routine && props.taskId ? 'This cannot be changed for a routine that exists' : undefined));
const usual = computed(() => workspace.state?.workspace.workflow || USUAL);
/** The one that the workspace has for new tasks is not named. */
const workflow = computed({
  get: () => (form.value.workflow === usual.value ? '' : form.value.workflow),
  set: (to) => { form.value.workflow = props.taskId ? to || usual.value : to; },
});
const options = useOptions(() => {
  const { tags, dependsOn, criteria, minutes, cost } = form.value;
  return {
    ...(!kept.value || tags.length ? { tags: tags.length > 0 } : {}),
    ...(repeats.value ? {} : { blockers: dependsOn.length > 0 }),
    criteria: !!criteria,
    budget: !!(minutes || cost),
    ...(!kept.value || workflow.value ? { workflow: !!workflow.value } : {}),
  };
});

// One that the task has already is with the task, and any other waits to be sent.
const had = new Set(form.value.files.map((f) => f.id));
const fileAt = (file: AttachedFile) => (props.taskId && had.has(file.id) ? fileOf(`/tasks/${props.taskId}`, file) : unsent(file));

const ISSUE = 'issue';
const issues = ref<InstanceType<typeof IssuePicker> | null>(null);
const adds = computed((): MenuItem[] => [
  ...(fromIssue.value ? [{ id: ISSUE, label: 'Issue…', icon: 'issue' } as const] : []),
  ...options.more.map((option, i) => ({ ...option, separated: !i })),
]);
function add(what: string) {
  if (what === ISSUE) issues.value?.show();
  else options.open[what as keyof typeof options.open] = true;
}
const prompt = ref<InstanceType<typeof FilesField> | null>(null);
defineExpose({
  focus: () => prompt.value?.focus(),
  prompt: () => prompt.value?.element(),
  /** Why the form cannot be sent yet, beside what problemOf says of its values, or ''. */
  problem: computed(() => prompt.value?.problem ?? ''),
});

function onKeydown(e: KeyboardEvent) {
  if (!isSubmit(e)) return;
  e.preventDefault();
  emit('submit');
}
</script>

<template>
  <div class="sheet" @keydown="onKeydown">
    <div class="sheet-write">
      <slot name="title" />
      <FilesField
        ref="prompt" v-model="form.prompt" v-model:files="form.files" used :at="fileAt" :rows="onPhone ? 1 : 5" label="Prompt" placeholder="Describe the task"
        :sources="[fileSource, taskTexts]" :more="adds" @attach="add"
      >
        <template #beside><ModelField v-model="chosen" label="Model" :rules="rules.here" /></template>
        <slot name="send" />
      </FilesField>
    </div>
    <UnderField>
      <ScheduleField v-model:begin="begin" v-model:at="form.at" v-model:daily="form.daily" v-model:every="form.every" :ways="ways" :blocked="blocked" />
    </UnderField>
    <slot name="error" />
    <OptionRows>
      <slot name="who" />
      <ProjectSelect v-if="projects.several && (routine || !taskId)" v-model="form.project" row />
      <IssueLine v-if="form.about?.kind === 'issue'" v-model="form.about" />
      <IssuePicker v-if="fromIssue" ref="issues" v-model:about="form.about" v-model:prompt="form.prompt" />
      <SplitChoice v-if="splits" v-model="form.split" :into="splits" />
      <RequirementsField v-if="options.shows('criteria')" v-model="form.criteria" v-model:open="options.open.criteria" :sources="[fileSource]" />
      <WorkflowField v-if="options.shows('workflow')" v-model="workflow" v-model:open="options.open.workflow" row :disabled="!!kept" :title="kept" />
      <TagField v-if="options.shows('tags')" v-model="form.tags" v-model:open="options.open.tags" :disabled="!!kept" :title="kept" />
      <DependencyPicker v-if="options.shows('blockers')" v-model="form.dependsOn" v-model:open="options.open.blockers" :not="taskId" />
      <BudgetField v-if="options.shows('budget')" v-model:minutes="form.minutes" v-model:cost="form.cost" v-model:open="options.open.budget" />
    </OptionRows>
    <slot />
  </div>
</template>
