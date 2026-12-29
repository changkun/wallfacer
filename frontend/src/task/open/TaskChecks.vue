<script setup lang="ts">
// Whether the work holds: a line for each thing that was checked, from all who check something.
import { computed } from 'vue';
import type { TaskEvent, TaskRecord } from '../../api/types';
import LoadState from '../../ui/LoadState.vue';
import CheckList from './CheckList.vue';
import { useHookChecks } from './hookChecks';
import OpenSection from './OpenSection.vue';
import { useRequirementChecks } from './requirementChecks';
import { useReviewCheck } from './reviewCheck';
import { useTestCheck } from './testCheck';

const props = defineProps<{ task: TaskRecord; events: TaskEvent[] }>();

const task = () => props.task;
const sources = [useRequirementChecks(task), useHookChecks(task), useTestCheck(task, () => props.events), useReviewCheck(task)];

/** Nothing can be checked yet, so there are the requirements alone. */
const ahead = computed(() => props.task.status === 'backlog');
const title = computed(() => (ahead.value ? 'Requirements' : 'Checks'));
const checks = computed(() => sources.flatMap((s) => s.checks.value));
/** What is loaded and has a place until then, or could not be loaded. */
const missing = computed(() => sources.flatMap(({ of, failed = '', room = () => 0 }) => {
  const lines = of && of.data.value === undefined ? room() : 0;
  return of && (lines || of.error.value) ? [{ of, failed, lines }] : [];
}));
</script>

<template>
  <OpenSection v-if="checks.length || missing.length" :title="title">
    <div v-for="m in missing" :key="m.failed" :style="{ minHeight: `${m.lines * 37}px` }"><LoadState :of="m.of" :failed="m.failed" :lines="m.lines" /></div>
    <CheckList v-if="checks.length" :checks="checks" :label="title" :plain="ahead" />
  </OpenSection>
</template>
