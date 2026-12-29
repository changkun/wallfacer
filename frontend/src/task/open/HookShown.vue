<script setup lang="ts">
// What a hook has printed, or what its agents have answered.
import { computed } from 'vue';
import type { HookRun } from '../../api/types.gen';
import { HOOK_OUTCOME } from '../../lib/labels';
import { modelName } from '../../models/models';
import { call } from '../../stores/call';
import { useConfigStore } from '../../stores/config';
import { inWorkspace } from '../../stores/openWorkspace';
import { useAction } from '../../ui/action';
import FollowedOutput from '../../ui/FollowedOutput.vue';
import HookAnswer from './HookAnswer.vue';

const props = defineProps<{ task: string; run: HookRun; /** The hook can run again now. */ repeats: boolean }>();
const config = useConfigStore();

const output = computed(() => inWorkspace(`/tasks/${props.task}/hooks/${props.run.id}/output`));
const answers = computed(() => (props.run.answers ?? []).map((a, i) => ({
  path: `${output.value}?answer=${i}`, title: [modelName(config.server, a.model ?? ''), a.outcome && HOOK_OUTCOME[a.outcome]].filter(Boolean).join(' · '),
})));
const again = useAction(() => call('POST /tasks/{id}/hooks/{run}/again', { id: props.task, run: props.run.id }), { failed: 'The check was not started.' });
</script>

<template>
  <FollowedOutput v-if="run.kind === 'command'" :path="output" :run="run.id" :of="run.name" :ended="!!run.outcome" />
  <template v-for="a in answers" :key="a.path">
    <h4 v-if="answers.length > 1">{{ a.title }}</h4>
    <HookAnswer :path="a.path" />
  </template>
  <button v-if="repeats" type="button" class="btn quiet again" :disabled="again.busy()" @click="again.run()">Run again</button>
</template>

<style scoped>
h4 {
  margin: 12px 0 4px;
  font-size: var(--fs-sm);
  font-weight: var(--fw-medium);
  color: var(--ink-3);
}
.again {
  margin-top: 8px;
}
</style>
