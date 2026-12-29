<script setup lang="ts">
// Who does a task that is being written: a row under its text. The
// form is another one for somebody else, and the focus stays on this control in both.
import AppSelect from '../ui/AppSelect.vue';
import type { TeamBoard } from './board';
import { whoChoices } from './form';

defineProps<{ board: TeamBoard }>();
const who = defineModel<string>({ required: true });
</script>

<template>
  <div data-keeps-focus="assignee"><AppSelect v-model="who" :options="whoChoices(board.view, board.here)" aria-label="Assignee" row /></div>
</template>
