<script setup lang="ts">
// Everything that can be set for a task, for a new one and for one in the
// backlog. The prompt comes first; what most tasks need is below it, and the
// rest opens on demand.
import { computed, ref } from 'vue';
import type { AttachedFile } from '../api/types';
import FilesField from '../attachments/FilesField.vue';
import { fileOf, unsent } from '../attachments/files';
import { fileSource } from '../chat/mentions';
import { plural } from '../lib/format';
import ModelField from '../models/ModelField.vue';
import { chosenModel } from '../models/models';
import RunTimes from '../routines/RunTimes.vue';
import ProjectSelect from '../projects/ProjectSelect.vue';
import { useProjectsStore } from '../projects/projects';
import { useRulesStore } from '../rules/rules';
import { useConfigStore } from '../stores/config';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import AppIcon from '../ui/AppIcon.vue';
import AppSelect from '../ui/AppSelect.vue';
import MarkdownField from '../ui/markdown/MarkdownField.vue';
import DependencyPicker from './DependencyPicker.vue';
import IssueLine from './IssueLine.vue';
import IssuePicker from './IssuePicker.vue';
import TagField from './TagField.vue';
import { taskTexts } from './readyTexts';
import { paragraphs, type Beginning, type TaskForm } from './taskForm';
import WorkflowField from './WorkflowField.vue';

const form = defineModel<TaskForm>({ required: true });
const props = defineProps<{
  /** The task that is changed; without one, the form makes a new task. */
  taskId?: string;
  /** It is a routine, which always repeats. One that exists keeps its workflow and its tags. */
  routine?: boolean;
}>();
const emit = defineEmits<{ submit: [] }>();

const config = useConfigStore();
const rules = useRulesStore();
const projects = useProjectsStore();

const beginnings = computed(() => {
  const all: { value: Beginning; label: string; hint?: string }[] = [
    { value: 'manual', label: 'When you start it' },
    { value: 'at', label: 'At a set time', hint: 'When there is room' },
  ];
  if (!props.taskId && !form.value.about) all.push({ value: 'repeat', label: 'Again and again', hint: 'A routine' });
  return all;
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

// One that the task has already is with the task, and any other waits to be sent.
const had = new Set(form.value.files.map((f) => f.id));
const fileAt = (file: AttachedFile) => (props.taskId && had.has(file.id) ? fileOf(`/tasks/${props.taskId}`, file) : unsent(file));

const { harness, model, minutes, cost, criteria } = form.value;
const more = ref(!!(harness || model || minutes || cost || criteria));

const prompt = ref<InstanceType<typeof FilesField> | null>(null);
defineExpose({
  focus: () => prompt.value?.focus(),
  prompt: () => prompt.value?.element(),
  /** Why the form cannot be sent yet, beside what problemOf says of its values, or ''. */
  problem: computed(() => prompt.value?.problem ?? ''),
});

function onKeydown(e: KeyboardEvent) {
  if (e.key === 'Enter' && (e.metaKey || e.ctrlKey) && !e.defaultPrevented) {
    e.preventDefault();
    emit('submit');
  }
}
</script>

<template>
  <div class="task-form" @keydown="onKeydown">
    <FilesField ref="prompt" v-model="form.prompt" v-model:files="form.files" :at="fileAt" :rows="6" label="What the agent should do" placeholder="Describe the task" :sources="[fileSource, taskTexts]">
      <IssuePicker v-if="fromIssue" v-model:about="form.about" v-model:prompt="form.prompt" />
      <label v-if="splits" class="task-form__check"><input v-model="form.split" type="checkbox"> Make {{ plural(splits, 'task') }}, one for each paragraph</label>
    </FilesField>
    <IssueLine v-if="form.about?.kind === 'issue'" v-model="form.about" />

    <div class="task-form__grid">
      <div v-if="projects.several && (routine || !taskId)" class="task-form__cell">
        <span class="task-form__label">Project</span>
        <ProjectSelect v-model="form.project" block />
      </div>
      <div v-if="!routine || !taskId" class="task-form__cell">
        <span class="task-form__label">Workflow</span>
        <WorkflowField v-model="form.workflow" />
      </div>
      <div v-if="!routine || !taskId" class="task-form__cell">
        <span class="task-form__label">Tags</span>
        <TagField v-model="form.tags" />
      </div>
      <div class="task-form__cell">
        <span class="task-form__label">{{ routine ? 'Runs' : 'Starts' }}</span>
        <AppSelect v-if="!routine" v-model="form.begin" :options="beginnings" aria-label="When it starts" block />
        <input v-if="form.begin === 'at'" v-model="form.at" type="datetime-local" class="field" aria-label="Date and time">
        <RunTimes v-else-if="repeats" v-model:daily="form.daily" v-model:every="form.every" />
      </div>
      <div v-if="!repeats" class="task-form__cell">
        <span class="task-form__label">Waits for</span>
        <DependencyPicker v-model="form.dependsOn" :not="taskId" />
      </div>
    </div>

    <button type="button" class="btn quiet at-edge task-form__more" :aria-expanded="more" @click="more = !more">
      <AppIcon :name="more ? 'chevron-down' : 'chevron-right'" :size="12" /> More options
    </button>
    <template v-if="more">
      <div class="task-form__cell">
        <span class="task-form__label">What a test should check</span>
        <MarkdownField v-model="form.criteria" :rows="2" small label="What a test should check" placeholder="All unit tests pass" :sources="[fileSource]" />
      </div>
      <div class="task-form__grid">
        <div class="task-form__cell">
          <span class="task-form__label">Model</span>
          <ModelField framed v-model="chosen" label="Model" :rules="rules.here" />
        </div>
        <div class="task-form__cell" role="group" aria-label="Budget">
          <span class="task-form__label" title="The agent plans with it. Nothing stops when it is used up.">Budget</span>
          <span class="task-form__budget">
            <label><input v-model.number="form.minutes" type="number" class="field" min="0" step="1" inputmode="numeric" aria-label="Time, in minutes"> minutes</label>
            <label><input v-model.number="form.cost" type="number" class="field" min="0" step="any" inputmode="decimal" aria-label="Cost, in US dollars"> US dollars</label>
          </span>
        </div>
      </div>
    </template>
  </div>
</template>

<style scoped>
.task-form {
  /* Room for the ring around the first field. */
  padding-top: 3px;
  display: flex;
  flex-direction: column;
  gap: 14px;
  font-size: var(--fs-base);
}
/* Two columns that keep their edges, one where there is no room for two. */
.task-form__grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(240px, 100%), 1fr));
  gap: 14px 16px;
}
.task-form__cell {
  display: flex;
  flex-direction: column;
  gap: 5px;
  min-width: 0;
}
.task-form__label {
  font-size: var(--fs-sm);
  font-weight: var(--fw-medium);
  color: var(--ink-2);
}
.task-form__budget {
  display: flex;
  flex-wrap: wrap;
  gap: 6px 14px;
}
.task-form__budget > label {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}
.task-form__budget > label > .field {
  width: 80px;
}
.task-form__check {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  margin-left: auto;
  font-size: var(--fs-sm);
  color: var(--ink-2);
  cursor: pointer;
}
.task-form__check > input {
  margin: 0;
}
.task-form__more {
  align-self: flex-start;
}
</style>
