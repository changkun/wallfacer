<script setup lang="ts">
// The hooks that have run on this computer after a release, each with what it has printed.
import { computed } from 'vue';
import type { HookRun } from '../api/types.gen';
import { call } from '../stores/call';
import CheckList from '../task/open/CheckList.vue';
import type { Check } from '../task/open/checks';
import { outputOf, standingOf } from '../task/open/hookChecks';

const props = defineProps<{ runs: HookRun[] }>();
const emit = defineEmits<{ again: [] }>();

const again = async (run: HookRun) => {
  await call('POST /shipping/hooks/{run}/again', { run: run.id });
  emit('again');
};
const checks = computed(() => props.runs.map((run): Check => ({
  key: run.of, name: run.name, ...standingOf(run), opens: outputOf('/shipping/hooks', run, run.outcome ? () => again(run) : undefined),
})));
</script>

<template>
  <CheckList :checks="checks" label="Hooks" />
</template>
