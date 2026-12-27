<script setup lang="ts">
// Lets a task that has stopped at one of its limits go on: raises the limit and
// resumes the work in one step.
import { computed, ref } from 'vue';
import { api } from '../api/client';
import type { Task } from '../api/types';
import { cost, minutes, tokens } from '../lib/format';
import { orAnyway } from '../rules/anyway';
import { inWorkspace } from '../stores/openWorkspace';
import { useTaskStore } from '../stores/tasks';
import { useAction } from '../ui/action';
import AppDialog from '../ui/AppDialog.vue';
import MinutesField from '../ui/MinutesField.vue';
import { inputTokens, outOfBudget } from './notes';

const props = defineProps<{ task: Task }>();
const emit = defineEmits<{ close: [] }>();
const tasks = useTaskStore();

const spent = { cost: props.task.usage.cost_usd, tokens: inputTokens(props.task.usage) };
const late = !outOfBudget(props.task);
// What is offered is as much again as the task was given at first.
const maxCost = ref<number | ''>(props.task.max_cost_usd ? Math.ceil(Number(((spent.cost + props.task.max_cost_usd) * 100).toFixed(4))) / 100 : '');
const maxTokens = ref<number | ''>(props.task.max_input_tokens ? spent.tokens + props.task.max_input_tokens : '');
const timeout = ref<number | null>(Math.min(1440, (props.task.timeout || 60) * 2));
const TIMES = [30, 60, 120, 300, 720].map((value) => ({ value, label: minutes(value) }));

// An empty field is no limit.
const enough = computed(() => (late
  ? !!timeout.value && timeout.value > (props.task.timeout || 60)
  : (maxCost.value === '' || maxCost.value > spent.cost) && (maxTokens.value === '' || (maxTokens.value > spent.tokens && Number.isInteger(maxTokens.value)))));
const going = useAction(async () => {
  const limits = late ? { timeout: timeout.value } : { max_cost_usd: Number(maxCost.value), max_input_tokens: Number(maxTokens.value) };
  await tasks.send(props.task.id, api<Task>('PATCH', inWorkspace(`/tasks/${props.task.id}`), limits));
  await orAnyway((body) => api('POST', inWorkspace(`/tasks/${props.task.id}/resume`), body), {});
}, { failed: 'The task does not go on.', inline: true });
async function go() {
  if (enough.value && await going.run()) emit('close');
}
</script>

<template>
  <AppDialog
    open :title="late ? 'Give the task more time' : 'Raise the limit'" @close="emit('close')"
    :description="late ? `The agent was stopped after ${minutes(task.timeout || 60)}. It goes on where it was.` : 'The agent stopped at the limit of the task. It goes on where it was.'"
  >
    <form id="limits" class="limits" @submit.prevent="go">
      <div v-if="late" class="limits__cell">
        <span>Time limit of a run</span>
        <MinutesField v-model="timeout" :presets="TIMES" label="Time limit of a run" :max="1440" block />
      </div>
      <template v-else>
        <label v-if="task.max_cost_usd" class="limits__cell">
          <span>Cost limit, in US dollars</span>
          <input v-model.number="maxCost" type="number" class="field" min="0" step="any" inputmode="decimal" placeholder="None">
          <small>{{ cost(spent.cost) }} are spent. Allow more than that, or leave it empty for no limit.</small>
        </label>
        <label v-if="task.max_input_tokens" class="limits__cell">
          <span>Limit of input tokens</span>
          <input v-model.number="maxTokens" type="number" class="field" min="0" step="1" inputmode="numeric" placeholder="None">
          <small>{{ tokens(spent.tokens) }} are used. Allow more than that, or leave it empty for no limit.</small>
        </label>
      </template>
      <p v-if="going.error.value" class="limits__error" role="alert">{{ going.error.value }}</p>
    </form>
    <template #foot>
      <button type="button" class="btn ghost" @click="emit('close')">Cancel</button>
      <button type="submit" form="limits" class="btn" :disabled="!enough || going.busy()">{{ going.busy() ? 'Resuming…' : 'Raise and resume' }}</button>
    </template>
  </AppDialog>
</template>

<style scoped>
.limits {
  display: flex;
  flex-direction: column;
  gap: 14px;
  padding-top: 3px;
}
.limits__cell {
  display: flex;
  flex-direction: column;
  gap: 5px;
}
.limits__cell > span {
  font-size: var(--fs-sm);
  font-weight: var(--fw-medium);
  color: var(--ink-2);
}
.limits small,
.limits__error {
  margin: 0;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.limits__error {
  color: var(--err-ink);
}
</style>
