<script setup lang="ts">
// What the agents have done: in short, among each other, and step by step.
import type { Task, TaskEvent } from '../../api/types';
import FleetRun from './FleetRun.vue';
import TranscriptView from './TranscriptView.vue';
import WorkSummary from './WorkSummary.vue';

defineProps<{ task: Task; events: TaskEvent[] }>();
</script>

<template>
  <WorkSummary :task="task" of="impl" />
  <WorkSummary v-if="task.last_test_result || task.is_test_run" :task="task" of="test" />
  <FleetRun :task="task" :events="events" />
  <TranscriptView :task="task" />
</template>
