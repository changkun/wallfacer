<script setup lang="ts">
// Everything that can be set for a task, for a new one and for one in the
// backlog. The prompt comes first; what most tasks need is below it, and the
// rest opens on demand.
import { computed, ref } from 'vue';
import { api } from '../api/client';
import type { Flow } from '../api/types';
import { coordinationOf } from '../agents/flowDraft';
import { fileSource } from '../chat/mentions';
import { harnessChoicesWithDefault } from '../harness/choices';
import { CLAUDE_MODELS, CODEX_MODELS } from '../harness/knownModels';
import { minutes, plural } from '../lib/format';
import { INTERVALS, interval } from '../routines/schedule';
import { useConfigStore } from '../stores/config';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import AppIcon from '../ui/AppIcon.vue';
import AppSelect from '../ui/AppSelect.vue';
import MinutesField from '../ui/MinutesField.vue';
import MarkdownField from '../ui/markdown/MarkdownField.vue';
import { useResource } from '../ui/resource';
import DependencyPicker from './DependencyPicker.vue';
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
const workspace = useOpenWorkspaceStore();

const flows = useResource((signal) => api<Flow[] | null>('GET', '/api/flows', undefined, signal));
const HOW = {
  sequence: 'Its agents work one after the other.',
  lead: 'Its lead agent hands the work out. This is experimental.',
  mesh: 'Its agents hand work to each other. This is experimental.',
};
const fleets = computed(() => {
  const all = (flows.data.value ?? []).map((f) => ({ value: f.slug, label: f.name || f.slug, hint: HOW[coordinationOf(f)] }));
  return all.some((f) => f.value === form.value.fleet) ? all : [{ value: form.value.fleet, label: form.value.fleet }, ...all];
});
const beginnings = computed(() => {
  const all: { value: Beginning; label: string; hint?: string }[] = [
    { value: 'manual', label: 'When it is started' },
    { value: 'at', label: 'Not before a set time' },
  ];
  if (!props.taskId) all.push({ value: 'repeat', label: 'Again and again', hint: 'A routine, which makes a new task each time' });
  return all;
});
const repeats = computed(() => form.value.begin === 'repeat');

const TIMEOUTS = [15, 30, 60, 120, 300].map((value) => ({ value, label: minutes(value) }));
const harnesses = computed(() => harnessChoicesWithDefault(config.server));
const models = computed(() => ({ claude: CLAUDE_MODELS, codex: CODEX_MODELS }[form.value.harness || config.server?.default_sandbox || 'claude'] ?? []));

const { harness, model, timeout, maxCost, maxTokens, criteria } = form.value;
const more = ref(!!(harness || model || (timeout && timeout !== 60) || maxCost || maxTokens || criteria));

const prompt = ref<InstanceType<typeof MarkdownField> | null>(null);
defineExpose({ focus: () => prompt.value?.focus(), prompt: () => prompt.value?.element() });

function onKeydown(e: KeyboardEvent) {
  if (e.key === 'Enter' && (e.metaKey || e.ctrlKey) && !e.defaultPrevented) {
    e.preventDefault();
    emit('submit');
  }
}
</script>

<template>
  <div class="task-form" @keydown="onKeydown">
    <MarkdownField ref="prompt" v-model="form.prompt" :rows="6" label="What the agent should do" placeholder="Describe the task" :sources="[fileSource]">
      <label v-if="!taskId && !repeats" class="task-form__check">
        <input v-model="form.split" type="checkbox"> One task for each paragraph
        <span v-if="form.split" class="task-form__quiet">({{ plural(paragraphs(form.prompt).length, 'task') }})</span>
      </label>
    </MarkdownField>

    <div class="task-form__grid">
      <div v-if="!taskId" class="task-form__cell">
        <span class="task-form__label">Fleet</span>
        <AppSelect v-model="form.fleet" :options="fleets" aria-label="The fleet of agents that works on it" block />
        <p v-if="flows.error.value" class="task-form__error" role="alert">
          The fleets could not be loaded. {{ flows.error.value }}
          <button type="button" class="btn quiet" :disabled="flows.loading.value" @click="flows.reload()">Try again</button>
        </p>
      </div>
      <div v-if="!routine || !taskId" class="task-form__cell">
        <span class="task-form__label">Tags</span>
        <TagField v-model="form.tags" />
      </div>
      <div class="task-form__cell">
        <span class="task-form__label">{{ routine ? 'Runs' : 'Starts' }}</span>
        <AppSelect v-if="!routine" v-model="form.begin" :options="beginnings" aria-label="When it starts" block />
        <input v-if="form.begin === 'at'" v-model="form.at" type="datetime-local" class="field" aria-label="Not before">
        <MinutesField v-else-if="repeats" v-model="form.every" :presets="INTERVALS" :describe="interval" label="How often" block />
        <p v-if="form.begin === 'at' && !workspace.state?.automation.autoimplement" class="task-form__quiet">
          It starts by itself only while “Implement” is on under Automation. It is off now.
        </p>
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
.task-form__error {
  margin: 0;
  font-size: var(--fs-sm);
  color: var(--err-ink);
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
