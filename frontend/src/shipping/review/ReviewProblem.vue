<script setup lang="ts">
// A problem that agents found in a pull request. One that the person has decided is one line,
// which opens again.
import { ref } from 'vue';
import type { ReviewFinding } from '../../api/types.gen';
import type { DiffFile } from '../../task/open/diff';
import FoldedPart from '../../ui/FoldedPart.vue';
import { problemOf, type ReviewComment } from './draft';
import ProblemBody from './ProblemBody.vue';

defineProps<{
  finding: ReviewFinding;
  files: readonly DiffFile[];
  /** Whether the changes on the page are those that the agents have read. */
  same: boolean;
  /** What it says in the review, once it is kept. */
  kept?: ReviewComment;
  dropped: boolean;
}>();
const emit = defineEmits<{ decide: [take: boolean]; write: [text: string]; show: [at: string] }>();

const opened = ref(false);
function decide(take: boolean) {
  opened.value = false;
  emit('decide', take);
}
</script>

<template>
  <li class="problem" :class="{ 'problem--open': opened || !(kept || dropped) }" :aria-label="finding.title" :data-keeps-focus="problemOf(finding)">
    <FoldedPart v-if="kept || dropped" v-model:open="opened" :title="finding.title">
      <template #beside>{{ kept ? 'Kept' : 'Dropped' }}</template>
      <ProblemBody v-bind="$props" @decide="decide" @write="emit('write', $event)" @show="emit('show', $event)" />
    </FoldedPart>
    <template v-else>
      <h3>{{ finding.title }}</h3>
      <ProblemBody v-bind="$props" @decide="decide" @show="emit('show', $event)" />
    </template>
  </li>
</template>

<style scoped>
/* What is decided stands line below line, and what is not has room around it. */
.problem--open:not(:first-child),
.problem--open + .problem {
  margin-top: 26px;
}
h3 {
  margin: 0 0 2px;
  color: var(--ink);
  font-size: var(--fs-base);
  font-weight: var(--fw-medium);
  line-height: 1.4;
}
</style>
