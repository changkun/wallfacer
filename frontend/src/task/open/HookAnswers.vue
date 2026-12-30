<script setup lang="ts">
// What the agents of a run have answered, each in its own words.
import { computed } from 'vue';
import type { HookRun } from '../../api/types.gen';
import { HOOK_OUTCOME } from '../../lib/labels';
import { modelName } from '../../models/models';
import { useConfigStore } from '../../stores/config';
import HookAnswer from './HookAnswer.vue';

const props = defineProps<{ run: HookRun; /** Where the output of the run is. */ output: string }>();
const config = useConfigStore();

const answers = computed(() => (props.run.answers ?? []).map((a, i) => ({
  path: `${props.output}?answer=${i}`, failed: a.outcome === 'impossible', title: [modelName(config.server, a.model ?? ''), a.outcome && HOOK_OUTCOME[a.outcome]].filter(Boolean).join(' · '),
})));
</script>

<template>
  <template v-for="a in answers" :key="a.path">
    <h4 v-if="answers.length > 1">{{ a.title }}</h4>
    <HookAnswer :path="a.path" :failed="a.failed" />
  </template>
</template>

<style scoped>
h4 {
  margin: 12px 0 4px;
  font-size: var(--fs-sm);
  font-weight: var(--fw-medium);
  color: var(--ink-3);
}
</style>
