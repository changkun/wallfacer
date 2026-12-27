<script setup lang="ts">
// Leaves a task of the person to somebody else on the team, with the work that has begun.
import { computed, ref } from 'vue';
import type { Task } from '../api/types';
import { hasWork } from '../task/actions';
import { taskName } from '../task/dependencies';
import { useAction } from '../ui/action';
import AppDialog from '../ui/AppDialog.vue';
import AppSelect from '../ui/AppSelect.vue';
import { ANYBODY, othersOf } from './form';
import { useTeamStore } from './team';

const props = defineProps<{ task: Task }>();
const emit = defineEmits<{ close: [] }>();
const team = useTeamStore();

const to = ref(ANYBODY);
const choices = computed(() => [{ value: ANYBODY, label: 'Whoever takes it' }, ...team.board ? othersOf(team.board.view) : []]);
const giving = useAction(
  () => team.board!.ask('POST', `/tasks/${props.task.shared!.id}/owner`, { do: 'give_back', ...(to.value && { to: to.value }) }),
  { failed: 'The task was not handed over.', inline: true },
);
async function give() {
  if (await giving.run()) emit('close');
}
</script>

<template>
  <AppDialog open title="Hand over this task" :description="taskName(task)" @close="emit('close')">
    <div class="hand-over">
      <label class="hand-over__who">
        <span>Who goes on with it</span>
        <AppSelect v-model="to" :options="choices" aria-label="Who goes on with it" />
      </label>
      <p v-if="hasWork(task)">Its agent stops, and its work so far goes along on a branch. What you and the agent said stays here.</p>
      <p v-if="!team.board" class="hand-over__error" role="alert">The board of the team is not there at the moment.</p>
      <p v-else-if="giving.error.value" class="hand-over__error" role="alert">{{ giving.error.value }}</p>
    </div>
    <template #foot>
      <button type="button" class="btn" :disabled="!team.board || giving.busy()" @click="give">{{ giving.busy() ? 'Handing over…' : 'Hand over' }}</button>
    </template>
  </AppDialog>
</template>

<style scoped>
.hand-over {
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding-top: 3px;
}
.hand-over__who {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 5px;
}
.hand-over__who > span {
  font-size: var(--fs-sm);
  font-weight: var(--fw-medium);
  color: var(--ink-2);
}
.hand-over p {
  margin: 0;
  line-height: 1.5;
}
.hand-over__error {
  color: var(--err-ink);
}
</style>
