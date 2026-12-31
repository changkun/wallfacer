<script setup lang="ts">
// Answers a pull request: a text, and one button for each answer. Each posts the whole
// review at once, so its word says what the author will read.
import { computed } from 'vue';
import type { ReviewVerdict } from '../../api/types.gen';
import { fileSource } from '../../chat/mentions';
import { t, tn } from '../../i18n';
import { useAction } from '../../ui/action';
import AtFoot from '../../ui/AtFoot.vue';
import MarkdownField from '../../ui/markdown/MarkdownField.vue';
import type { DiffFile } from '../../task/open/diff';
import { idOf, useReviewStore, type Pull, type PullPlace } from './draft';

const props = defineProps<{
  place: PullPlace;
  pull: Pull;
  files: readonly DiffFile[];
  /** How many problems are neither kept nor dropped, or undefined where no agent has looked. */
  undecided?: number;
}>();
const emit = defineEmits<{ posted: [] }>();

const reviews = useReviewStore();
const id = computed(() => idOf(props.place));
const draft = computed(() => reviews.of(id.value));
const text = computed({ get: () => draft.value.text, set: (v) => reviews.write(id.value, v) });
const comments = computed(() => draft.value.comments.filter((c) => c.text.trim()).length);
const missing = computed(() => (text.value.trim() || comments.value ? '' : t('Write a review or a comment first.')));

const about = computed(() => [
  comments.value ? tn(comments.value, 'Posts to GitHub with {0} comment', 'Posts to GitHub with {0} comments') : t('Posts to GitHub'),
  props.undecided && t('{0} undecided', props.undecided),
].filter(Boolean).join(' · '));
/** GitHub lets nobody judge their own pull request. */
const answers = computed(() => {
  // While something is undecided, no answer is the next step.
  const next = props.undecided === 0 ? (props.pull.mine ? 'comment' : comments.value ? 'changes' : 'approve') : undefined;
  const all: { verdict: ReviewVerdict; label: string; does: string; problem: string }[] = [
    { verdict: 'approve', label: t('Approve'), does: t('Approves the pull request on GitHub'), problem: '' },
    { verdict: 'changes', label: t('Send back'), does: t('Requests changes on GitHub'), problem: missing.value },
    { verdict: 'comment', label: t('Comment'), does: t('Comments on GitHub without a decision'), problem: missing.value },
  ];
  return all.filter((a) => !props.pull.mine || a.verdict === 'comment').map((a) => ({ ...a, look: a.verdict === next ? 'sm' : a.verdict === 'comment' ? 'quiet' : 'quiet lead' }));
});

const posting = useAction((verdict: ReviewVerdict) => reviews.post(props.place, props.pull, props.files, verdict), { failed: t('The review was not posted.'), done: t('Review posted on GitHub'), inline: true });
async function post(verdict: ReviewVerdict) {
  if (await posting.run(verdict)) emit('posted');
}
</script>

<template>
  <AtFoot>
    <form class="review" aria-label="Your review" @submit.prevent>
      <MarkdownField v-model="text" :rows="2" :sources="[fileSource]" kind="review" label="Review text" placeholder="Write a review" />
      <div class="review__answers">
        <button
          v-for="a in answers" :key="a.verdict" type="button" class="btn" :class="a.look" :disabled="!!a.problem || posting.busy()"
          :title="a.problem || a.does" aria-describedby="review-about" @click="post(a.verdict)"
        >{{ a.label }}</button>
        <span id="review-about" class="review__about">{{ about }}</span>
      </div>
      <p v-if="posting.error.value" class="review__error" role="alert">{{ posting.error.value }}</p>
    </form>
  </AtFoot>
</template>

<style scoped>
.review {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.review__answers {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}
.review__about {
  color: var(--ink-3);
  font-size: var(--fs-sm);
}
.review__error {
  margin: 0;
  font-size: var(--fs-sm);
  color: var(--err-ink);
}
</style>
