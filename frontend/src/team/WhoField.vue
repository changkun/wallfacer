<script setup lang="ts">
// Who does a task that is being written: one of the controls in the line under its text. The
// form is another one for somebody else, and the focus stays on this control in both.
import AppSelect from '../ui/AppSelect.vue';
import type { TeamBoard } from './board';
import { ME, whoChoices } from './form';

defineProps<{ board: TeamBoard }>();
const who = defineModel<string>({ required: true });
</script>

<template>
  <span class="who-field" data-keeps-focus="assignee"><AppSelect v-model="who" :options="whoChoices(board.view, board.here)" aria-label="Assignee" title="Assignee" inline icon="user" :usual="who === ME" /></span>
</template>

<style scoped>
.who-field {
  display: inline-flex;
  max-width: 100%;
}
</style>
