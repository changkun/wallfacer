<script setup lang="ts">
// What a hook has printed, what its agents have answered, or what a review has found.
import { computed } from 'vue';
import type { HookRun } from '../../api/types.gen';
import { call } from '../../stores/call';
import { inWorkspace } from '../../stores/openWorkspace';
import { useAction } from '../../ui/action';
import FollowedOutput from '../../ui/FollowedOutput.vue';
import HookAnswers from './HookAnswers.vue';
import ReviewFound from './ReviewFound.vue';

const props = defineProps<{ task: string; run: HookRun; /** The hook can run again now. */ repeats: boolean }>();

const output = computed(() => inWorkspace(`/tasks/${props.task}/hooks/${props.run.id}/output`));
const again = useAction(() => call('POST /tasks/{id}/hooks/{run}/again', { id: props.task, run: props.run.id }), { failed: 'The check was not started.' });
</script>

<template>
  <ReviewFound v-if="run.kind === 'review'" :task="task" :run="run" :output="output">
    <button v-if="repeats" type="button" class="btn quiet" :disabled="again.busy()" @click="again.run()">Run again</button>
  </ReviewFound>
  <template v-else>
    <FollowedOutput v-if="run.kind === 'command'" :path="output" :run="run.id" :of="run.name" :ended="!!run.outcome" />
    <HookAnswers v-else :run="run" :output="output" />
    <button v-if="repeats" type="button" class="btn quiet again" :disabled="again.busy()" @click="again.run()">Run again</button>
  </template>
</template>

<style scoped>
.again {
  margin-top: 8px;
}
</style>
