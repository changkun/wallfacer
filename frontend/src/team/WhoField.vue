<script setup lang="ts">
// Who does a task that is being written.
import AppSelect from '../ui/AppSelect.vue';
import type { TeamBoard } from './board';
import { whoChoices } from './form';

defineProps<{ board: TeamBoard }>();
const who = defineModel<string>({ required: true });
</script>

<template>
  <div class="who">
    <span class="who__label">Who does it</span>
    <AppSelect v-model="who" :options="whoChoices(board.view, board.here)" aria-label="Who does it" small />
  </div>
</template>

<style scoped>
.who {
  display: flex;
  align-items: center;
  gap: 4px;
  font-size: var(--fs-sm);
}
.who__label {
  font-weight: var(--fw-medium);
  color: var(--ink-2);
}
</style>
