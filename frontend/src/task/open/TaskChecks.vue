<script setup lang="ts">
// Whether the work holds: a line for each thing that was checked, from all who check something.
// What needs the person comes first, and what has passed is one line that opens.
import { computed, markRaw } from 'vue';
import type { TaskRecord } from '../../api/types';
import LoadState from '../../ui/LoadState.vue';
import CheckList from './CheckList.vue';
import type { Check, Standing } from './checks';
import { useHookChecks } from './hookChecks';
import OpenSection from './OpenSection.vue';
import { useRequirementChecks } from './requirementChecks';

const props = defineProps<{ task: TaskRecord }>();

const task = () => props.task;
const sources = [useRequirementChecks(task), useHookChecks(task)];

/** Nothing can be checked yet, so there are the requirements alone. */
const ahead = computed(() => props.task.status === 'backlog');
const title = computed(() => (ahead.value ? 'Requirements' : 'Checks'));

const ORDER: Standing[] = ['failed', 'unclear', 'running', 'open', 'shown', 'passed'];
const placeOf = ({ standing = 'shown' }: Check) => ORDER.indexOf(standing);
const list = markRaw(CheckList);
const checks = computed((): Check[] => {
  const all = sources.flatMap((s) => s.checks.value).sort((a, b) => placeOf(a) - placeOf(b));
  const passed = all.filter((c) => c.standing === 'passed');
  // One alone says more by its name, in the same room.
  if (passed.length < 2) return all;
  return [
    ...all.slice(0, -passed.length),
    { key: 'passed', name: `${passed.length} passed`, standing: 'passed', word: '', opens: { is: list, props: { checks: passed, label: 'Passed' } } },
  ];
});

/** What is loaded and has a place until then, or could not be loaded. The lines that are there wait for the others, which would move them. */
const missing = computed(() => sources.flatMap(({ of, failed = '', room = () => 0 }) => {
  const lines = of && of.data.value === undefined ? room() : 0;
  const waits = lines > 0 && !of?.error.value;
  return of && (lines || of.error.value) ? [{ of, failed, waits, lines: waits ? lines + checks.value.length : lines }] : [];
}));
const waits = computed(() => missing.value.some((m) => m.waits));
</script>

<template>
  <OpenSection v-if="checks.length || missing.length" :title="title">
    <div v-for="m in missing" :key="m.failed" :style="{ minHeight: `${m.lines * 37}px` }"><LoadState :of="m.of" :failed="m.failed" :lines="m.lines" /></div>
    <CheckList v-if="checks.length && !waits" :checks="checks" :label="title" :plain="ahead" />
  </OpenSection>
</template>
