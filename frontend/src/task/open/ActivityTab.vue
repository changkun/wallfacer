<script setup lang="ts">
// What the agents have done: in short, and step by step.
import type { Task } from '../../api/types';
import TranscriptView from './TranscriptView.vue';
import WorkSummary from './WorkSummary.vue';

defineProps<{ task: Task }>();
</script>

<template>
  <WorkSummary :task="task" of="impl" />
  <WorkSummary v-if="task.last_test_result || task.is_test_run" :task="task" of="test" />
  <TranscriptView :task="task" />
</template>
