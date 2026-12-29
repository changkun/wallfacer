<script setup lang="ts">
// What a review has found: its problems, and who has voted how.
import { computed } from 'vue';
import type { HookRun } from '../../api/types.gen';
import { inWorkspace } from '../../stores/openWorkspace';
import LoadState from '../../ui/LoadState.vue';
import { useResource } from '../../ui/resource';
import CheckList from './CheckList.vue';
import HookAnswers from './HookAnswers.vue';
import { problemsOf } from './problems';
import ReviewVotes from './ReviewVotes.vue';
import { loadVerdict, useReviewerMark } from './verdicts';

const props = defineProps<{ task: string; run: HookRun; /** Runs the review again, where that is possible now. */ again?: () => Promise<unknown> }>();

const verdict = useResource((signal) => loadVerdict(props.task, props.run.id, signal), { forgetOn: [() => props.run.id] });
const output = computed(() => inWorkspace(`/tasks/${props.task}/hooks/${props.run.id}/output`));
const markOf = useReviewerMark();
/** Of one reviewer alone all of them are. */
const problems = computed(() => {
  const of = verdict.data.value;
  return of ? problemsOf(of).map(({ models, ...p }) => ({ ...p, by: of.votes.length > 1 ? models.map(markOf) : undefined })) : [];
});
</script>

<template>
  <LoadState v-slot="{ value }" :of="verdict" failed="The review could not be loaded." :lines="(run.problems ?? 0) + 1">
    <HookAnswers v-if="!value" :run="run" :output="output" />
    <CheckList v-else-if="problems.length" :checks="problems" label="Problems" />
    <ReviewVotes :votes="value?.votes ?? []" :again="again" />
  </LoadState>
</template>
