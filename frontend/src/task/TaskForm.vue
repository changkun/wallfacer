<script setup lang="ts">
// Everything that can be set for a task, for a new one and for one in the
// backlog. The prompt comes first; what most tasks need is below it, and the
// rest opens on demand.
import { computed, ref } from 'vue';
import type { AttachedFile } from '../api/types';
import FilesField from '../attachments/FilesField.vue';
import { fileOf, unsent } from '../attachments/files';
import { fileSource } from '../chat/mentions';
import { harnessChoicesWithDefault } from '../harness/choices';
import { CLAUDE_MODELS, CODEX_MODELS } from '../harness/knownModels';
import { minutes, plural } from '../lib/format';
import RunTimes from '../routines/RunTimes.vue';
import { useConfigStore } from '../stores/config';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import AppIcon from '../ui/AppIcon.vue';
import AppSelect from '../ui/AppSelect.vue';
import MinutesField from '../ui/MinutesField.vue';
import MarkdownField from '../ui/markdown/MarkdownField.vue';
import DependencyPicker from './DependencyPicker.vue';
import FleetField from './FleetField.vue';
import IssueLine from './IssueLine.vue';
import IssuePicker from './IssuePicker.vue';
import TagField from './TagField.vue';
import { paragraphs, type Beginning, type TaskForm } from './taskForm';

const form = defineModel<TaskForm>({ required: true });
const props = defineProps<{
  /** The task that is changed; without one, the form makes a new task. */
  taskId?: string;
  /** It is a routine, which always repeats. One that exists keeps its fleet and its tags. */
  routine?: boolean;
}>();
const emit = defineEmits<{ submit: [] }>();

const config = useConfigStore();

const beginnings = computed(() => {
  const all: { value: Beginning; label: string; hint?: string }[] = [
    { value: 'manual', label: 'When it is started' },
    { value: 'at', label: 'At a set time', hint: 'By itself, when there is room and what it waits for is done' },
  ];
  if (!props.taskId && !form.value.about) all.push({ value: 'repeat', label: 'Again and again', hint: 'A routine, which makes a new task each time' });
  return all;
});
const repeats = computed(() => form.value.begin === 'repeat');
const workspace = useOpenWorkspaceStore();
const fromIssue = computed(() => !props.taskId && !repeats.value && !form.value.about && !form.value.split && !!workspace.state?.github?.length);

const TIMEOUTS = [15, 30, 60, 120, 300].map((value) => ({ value, label: minutes(value) }));
const harnesses = computed(() => harnessChoicesWithDefault(config.server));
const models = computed(() => ({ claude: CLAUDE_MODELS, codex: CODEX_MODELS }[form.value.harness || config.server?.default_sandbox || 'claude'] ?? []));

// One that the task has already is with the task, and any other waits to be sent.
const had = new Set(form.value.files.map((f) => f.id));
const fileAt = (file: AttachedFile) => (props.taskId && had.has(file.id) ? fileOf(`/tasks/${props.taskId}`, file) : unsent(file));

const { harness, model, timeout, maxCost, maxTokens, criteria } = form.value;
const more = ref(!!(harness || model || (timeout && timeout !== 60) || maxCost || maxTokens || criteria));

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
    <FilesField ref="prompt" v-model="form.prompt" v-model:files="form.files" :at="fileAt" :rows="6" label="What the agent should do" placeholder="Describe the task" :sources="[fileSource]">
      <IssuePicker v-if="fromIssue" v-model:about="form.about" v-model:prompt="form.prompt" />
      <label v-if="!taskId && !repeats && !form.about" class="task-form__check">
        <input v-model="form.split" type="checkbox"> One task for each paragraph
        <span v-if="form.split" class="task-form__quiet">({{ plural(paragraphs(form.prompt).length, 'task') }})</span>
      </label>
    </FilesField>
    <IssueLine v-if="form.about?.kind === 'issue'" v-model="form.about" />

    <div class="task-form__grid">
      <div v-if="!taskId" class="task-form__cell">
        <span class="task-form__label">Fleet</span>
        <FleetField v-model="form.fleet" />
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
          <span class="task-form__label">Harness</span>
          <AppSelect v-model="form.harness" :options="harnesses" aria-label="Harness" block />
        </div>
        <label class="task-form__cell">
          <span class="task-form__label">Model</span>
          <input v-model="form.model" type="text" class="field" :list="`task-form-models-${taskId ?? 'new'}`" placeholder="Default" autocomplete="off" spellcheck="false">
          <datalist :id="`task-form-models-${taskId ?? 'new'}`"><option v-for="m in models" :key="m" :value="m" /></datalist>
        </label>
        <div class="task-form__cell">
          <span class="task-form__label">Time limit of a run</span>
          <MinutesField v-model="form.timeout" :presets="TIMEOUTS" none="Default (1h)" label="Time limit of a run" :max="1440" block />
        </div>
        <label class="task-form__cell">
          <span class="task-form__label">Cost limit, in US dollars</span>
          <input v-model.number="form.maxCost" type="number" class="field" min="0" step="any" inputmode="decimal" placeholder="None">
        </label>
        <label class="task-form__cell">
          <span class="task-form__label">Limit of input tokens</span>
          <input v-model.number="form.maxTokens" type="number" class="field" min="0" step="1" inputmode="numeric" placeholder="None">
        </label>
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
.task-form__quiet {
  margin: 0;
  font-size: var(--fs-sm);
  color: var(--ink-3);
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
