<script setup lang="ts">
// What the person says about a pull request: the comments on its lines, a text, what the
// review decides, and posting it.
import { computed } from 'vue';
import type { ReviewVerdict } from '../../api/types.gen';
import { fileSource } from '../../chat/mentions';
import { plural } from '../../lib/format';
import { useAction } from '../../ui/action';
import AppIcon from '../../ui/AppIcon.vue';
import AppSegments from '../../ui/AppSegments.vue';
import AtFoot from '../../ui/AtFoot.vue';
import MarkdownField from '../../ui/markdown/MarkdownField.vue';
import SendButton from '../../ui/SendButton.vue';
import { hint, matches } from '../../ui/shortcuts';
import type { DiffFile } from '../../task/open/diff';
import { idOf, isShown, reviewOf, useReviewStore, type Pull, type PullPlace } from './draft';

const props = defineProps<{ place: PullPlace; pull: Pull; files: readonly DiffFile[] }>();
const emit = defineEmits<{ show: [at: string]; posted: [] }>();

const VERDICTS: { value: ReviewVerdict; label: string }[] = [
  { value: 'comment', label: 'Comment' }, { value: 'approve', label: 'Approve' }, { value: 'changes', label: 'Request changes' },
];
const reviews = useReviewStore();
const id = computed(() => idOf(props.place));
const draft = computed(() => reviews.of(id.value));
const text = computed({ get: () => draft.value.text, set: (v) => reviews.write(id.value, { text: v }) });
const verdict = computed({ get: () => draft.value.verdict, set: (v) => reviews.write(id.value, { verdict: v }) });

const order = computed(() => new Map(props.files.map((f, i) => [f.path, i])));
const comments = computed(() => [...draft.value.comments].sort((a, b) => (order.value.get(a.path) ?? 0) - (order.value.get(b.path) ?? 0) || a.line - b.line));
const review = computed(() => reviewOf(props.place, props.pull, props.files, draft.value));
const problem = computed(() => (review.value.verdict === 'approve' || review.value.text || review.value.comments.length ? '' : 'Write a review or a comment first.'));

const verb = computed(() => (review.value.comments.length ? `Post with ${plural(review.value.comments.length, 'comment')}` : 'Post'));
const posting = useAction(() => reviews.post(props.place, props.pull, props.files), { failed: 'The review was not posted.', done: 'Review posted on GitHub', inline: true });
async function post() {
  if (!problem.value && await posting.run()) emit('posted');
}
function onKeydown(e: KeyboardEvent) {
  if (!matches('submit', e) || e.defaultPrevented) return;
  e.preventDefault();
  void post();
}
</script>

<template>
  <AtFoot v-slot="{ there }">
    <form class="review" :class="{ 'review--there': there, 'review--undecided': verdict === 'comment' }" aria-label="Your review" @submit.prevent="post" @keydown="onKeydown">
      <ul v-if="comments.length" class="review__comments" aria-label="Comments">
        <li v-for="c in comments" :key="c.at">
          <button type="button" class="review__comment" :disabled="!isShown(files, c)" :title="isShown(files, c) ? `Show ${c.path}, line ${c.line}` : 'This line is no longer in the changes. The comment is posted with your text.'" @click="emit('show', c.at)">
            <span class="review__says">{{ c.text.trim().split('\n')[0] || 'Empty comment' }}</span>
            <span class="review__place">{{ c.path.split('/').at(-1) }}:{{ c.line }}</span>
          </button>
          <button type="button" class="icon-btn sm" :aria-label="`Remove the comment on ${c.path}, line ${c.line}`" title="Remove" @click="reviews.remove(id, c.at)"><AppIcon name="close" :size="12" /></button>
        </li>
      </ul>
      <MarkdownField v-model="text" :rows="3" :sources="[fileSource]" label="Review text" placeholder="Write a review">
        <SendButton v-if="there" type="submit" :label="verb" :disabled="!!problem" :busy="posting.busy()" />
      </MarkdownField>
      <AppSegments v-if="!pull.mine" v-model="verdict" label="Review decision" :options="VERDICTS" @mousedown="there && $event.preventDefault()" />
      <button v-if="!there" type="submit" class="btn" :disabled="!!problem || posting.busy()" :title="problem || hint('submit')">{{ posting.busy() ? 'Posting…' : verb }}</button>
      <p v-if="posting.error.value" class="review__error" role="alert">{{ posting.error.value }}</p>
    </form>
  </AtFoot>
</template>

<style scoped>
.review {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 10px;
}
.review > .md-field {
  align-self: stretch;
}
/* At the foot of a phone, what it decides stands over the text. */
.review--there {
  align-items: stretch;
  gap: 8px;
}
.review--there > .seg {
  order: -1;
}
.review--there.review--undecided:has(.md-field--resting) > .seg {
  display: none;
}
.review--there > .review__comments {
  max-height: 88px;
  overflow-y: auto;
  overscroll-behavior-y: contain;
}
.review__comments {
  align-self: stretch;
  margin: 0;
  padding: 0;
  list-style: none;
}
.review__comments > li {
  display: flex;
  align-items: center;
  gap: 4px;
}
.review__comment {
  flex: 1;
  min-width: 0;
  display: flex;
  align-items: baseline;
  gap: 8px;
  min-height: max(30px, var(--touch));
  padding: 4px 8px;
  border: none;
  border-radius: var(--r-sm);
  background: none;
  font: inherit;
  font-size: var(--fs-base);
  color: var(--ink);
  text-align: left;
  cursor: pointer;
}
.review__comment:hover:not(:disabled) {
  background: var(--bg-hover);
}
.review__comment:disabled {
  cursor: default;
}
.review__says {
  flex: 1;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.review__place {
  flex: none;
  max-width: 50%;
  overflow: hidden;
  font-size: var(--fs-sm);
  color: var(--ink-3);
  text-overflow: ellipsis;
}
.review__error {
  margin: 0;
  font-size: var(--fs-sm);
  color: var(--err-ink);
}
</style>
