<script setup lang="ts">
// Answers a pull request: a text, and one button for each answer. Each posts the whole
// review at once, so its word says what the author will read.
import { computed } from 'vue';
import type { ReviewVerdict } from '../../api/types.gen';
import { fileSource } from '../../chat/mentions';
import { plural } from '../../lib/format';
import { useAction } from '../../ui/action';
import AtFoot from '../../ui/AtFoot.vue';
import MarkdownField from '../../ui/markdown/MarkdownField.vue';
import UnderField from '../../ui/markdown/UnderField.vue';
import type { DiffFile } from '../../task/open/diff';
import { idOf, useReviewStore, type Pull, type PullPlace } from './draft';

const props = defineProps<{
  place: PullPlace;
  pull: Pull;
  files: readonly DiffFile[];
  /** How many problems are neither kept nor dropped, or undefined where no agent has looked. */
  undecided?: number;
  /** The author has pushed since the page got the pull request. */
  pushed: boolean;
}>();
const emit = defineEmits<{ posted: [] }>();

const reviews = useReviewStore();
const id = computed(() => idOf(props.place));
const draft = computed(() => reviews.of(id.value));
const text = computed({ get: () => draft.value.text, set: (v) => reviews.write(id.value, v) });
const comments = computed(() => draft.value.comments.filter((c) => c.text.trim()).length);
const missing = computed(() => (text.value.trim() || comments.value ? '' : 'Write a review or a comment first.'));

/** What the person should know before they answer, besides where it goes. */
const open = computed(() => [props.undecided && `${props.undecided} undecided`, props.pushed && 'new commits']);
const together = (...facts: unknown[]) => facts.flat().filter(Boolean).join(' · ');
const counted = computed(() => (comments.value ? plural(comments.value, 'comment') : ''));
const about = computed(() => together(`Posts to GitHub${counted.value && ` with ${counted.value}`}`, open.value));
/** The same in the line of the field, while nobody writes at the foot of a phone. */
const short = computed(() => together(counted.value, open.value) || 'Posts to GitHub');
/** GitHub lets nobody judge their own pull request. */
const answers = computed(() => {
  // While something is undecided, no answer is the next step.
  const next = props.undecided === 0 ? (props.pull.mine ? 'comment' : comments.value ? 'changes' : 'approve') : undefined;
  const all: { verdict: ReviewVerdict; label: string; does: string; problem: string }[] = [
    { verdict: 'comment', label: 'Comment', does: 'Comments on GitHub without a decision', problem: missing.value },
    { verdict: 'changes', label: 'Send back', does: 'Requests changes on GitHub', problem: missing.value },
    { verdict: 'approve', label: 'Approve', does: 'Approves the pull request on GitHub', problem: '' },
  ];
  return all.filter((a) => !props.pull.mine || a.verdict === 'comment').map((a) => ({ ...a, look: a.verdict === next ? 'sm' : 'quiet lead' }));
});

const posting = useAction((verdict: ReviewVerdict) => reviews.post(props.place, props.pull, props.files, verdict), { failed: 'The review was not posted.', done: 'Review posted on GitHub', inline: true });
async function post(verdict: ReviewVerdict) {
  if (await posting.run(verdict)) emit('posted');
}
</script>

<template>
  <AtFoot v-slot="{ there }" :about="about">
    <form class="review" aria-label="Your review" @submit.prevent>
      <MarkdownField v-model="text" :rows="2" :sources="[fileSource]" label="Review text" placeholder="Write a review">
        <template #rest><span class="review__short">{{ short }}</span></template>
        <template #answers>
          <button
            v-for="a in answers" :key="a.verdict" type="button" class="btn" :class="a.look" :disabled="!!a.problem || posting.busy()"
            :title="a.problem || a.does" aria-describedby="review-about" @click="post(a.verdict)"
          >{{ a.label }}</button>
        </template>
      </MarkdownField>
      <UnderField v-show="!there" id="review-about">{{ about }}</UnderField>
      <p v-if="posting.error.value" class="review__error" role="alert">{{ posting.error.value }}</p>
    </form>
  </AtFoot>
</template>

<style scoped>
.review__short {
  padding-right: 8px;
  color: var(--ink-3);
  font-size: var(--fs-sm);
  line-height: var(--in);
}
.review__error {
  margin: 4px 15px 0;
  font-size: var(--fs-sm);
  color: var(--err-ink);
}
</style>
