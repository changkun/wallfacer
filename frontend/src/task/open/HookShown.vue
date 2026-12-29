<script setup lang="ts">
// What a hook has printed, or what its agents have answered.
import { computed } from 'vue';
import type { HookRun } from '../../api/types.gen';
import { inWorkspace } from '../../stores/openWorkspace';
import FollowedOutput from '../../ui/FollowedOutput.vue';
import HookAnswers from './HookAnswers.vue';
import RunAgain from './RunAgain.vue';

const props = defineProps<{ /** The address of the runs in the workspace. */ at: string; run: HookRun; /** Runs the hook again, where that is possible now. */ again?: () => Promise<unknown> }>();

const output = computed(() => inWorkspace(`${props.at}/${props.run.id}/output`));
</script>

<template>
  <FollowedOutput v-if="run.kind === 'command'" :path="output" :run="run.id" :of="run.name" :ended="!!run.outcome" />
  <HookAnswers v-else :run="run" :output="output" />
  <RunAgain v-if="again" class="again at-edge" :again="again" />
</template>

<style scoped>
.again {
  margin-top: 8px;
}
</style>
