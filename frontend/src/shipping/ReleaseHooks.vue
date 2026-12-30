<script setup lang="ts">
// The hooks that have run on this computer after a release, each with what it has printed.
import { computed } from 'vue';
import type { HookRun } from '../api/types.gen';
import { call } from '../stores/call';
import type { Standing } from '../task/open/checks';
import { outputOf, standingOf } from '../task/open/hookChecks';
import type { Dot } from './facts';
import ShippingRow from './ShippingRow.vue';

const props = defineProps<{ runs: HookRun[] }>();
const emit = defineEmits<{ again: [] }>();

const DOT: Record<Standing, Dot> = { open: 'none', running: 'run', passed: 'ok', failed: 'err', unclear: 'warn', shown: 'none' };
const again = async (run: HookRun) => {
  await call('POST /shipping/hooks/{run}/again', { run: run.id });
  emit('again');
};
const lines = computed(() => props.runs.map((run) => {
  const { standing, word } = standingOf(run);
  return { key: run.of, name: run.name, dot: standing && DOT[standing], word, output: outputOf('/shipping/hooks', run, run.outcome ? () => again(run) : undefined) };
}));
</script>

<template>
  <ul aria-label="Hooks">
    <ShippingRow v-for="line in lines" :key="line.key" :dot="line.dot" :name="line.name" :fact="line.word" :opens="line.output && 'output'">
      <template v-if="line.output" #below><component :is="line.output.is" v-bind="line.output.props" /></template>
    </ShippingRow>
  </ul>
</template>
