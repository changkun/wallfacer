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
import MarkdownField from '../../ui/markdown/MarkdownField.vue';
import { hint, matches } from '../../ui/shortcuts';
import type { DiffFile } from '../../task/open/diff';
import { idOf, isShown, reviewOf, useReviewStore, type Pull, type PullPlace } from './draft';

const props = defineProps<{ place: PullPlace; pull: Pull; files: readonly DiffFile[] }>();
const emit = defineEmits<{ show: [at: string]; posted: [] }>();

const VERDICTS: { value: ReviewVerdict; label: string }[] = [
  { value: 'comment', label: 'Comment' }, { value: 'approve', label: 'Approve' }, { value: 'changes', label: 'Ask for changes' },
];
const reviews = useReviewStore();
const id = computed(() => idOf(props.place));
const draft = computed(() => reviews.of(id.value));
const text = computed({ get: () => draft.value.text, set: (v) => reviews.write(id.value, { text: v }) });
const verdict = computed({ get: () => draft.value.verdict, set: (v) => reviews.write(id.value, { verdict: v }) });

const order = computed(() => new Map(props.files.map((f, i) => [f.path, i])));
const comments = computed(() => [...draft.value.comments].sort((a, b) => (order.value.get(a.path) ?? 0) - (order.value.get(b.path) ?? 0) || a.line - b.line));
const review = computed(() => reviewOf(props.place, props.pull, props.files, draft.value));
const problem = computed(() => (review.value.verdict === 'approve' || review.value.text || review.value.comments?.length ? '' : 'Write something first.'));

const posting = useAction(() => reviews.post(props.place, props.pull, props.files), { failed: 'The review was not posted.', done: 'The review is on GitHub.', inline: true });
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
  <form class="review" aria-label="Your review" @submit.prevent="post" @keydown="onKeydown">
    <ul v-if="comments.length" class="review__comments" aria-label="Comments">
      <li v-for="c in comments" :key="c.at">
        <button type="button" class="review__comment" :disabled="!isShown(files, c)" :title="isShown(files, c) ? `Show ${c.path}, line ${c.line}` : 'This line is no longer in the changes. The comment is posted with your text.'" @click="emit('show', c.at)">
          <span class="review__says">{{ c.text.trim().split('\n')[0] || 'Nothing written yet' }}</span>
          <span class="review__place">{{ c.path.split('/').at(-1) }}:{{ c.line }}</span>
        </button>
        <button type="button" class="icon-btn sm" :aria-label="`Remove the comment on ${c.path}, line ${c.line}`" title="Remove" @click="reviews.remove(id, c.at)"><AppIcon name="close" :size="12" /></button>
      </li>
    </ul>
    <MarkdownField v-model="text" :rows="3" :sources="[fileSource]" label="Text of the review" placeholder="Write a review" />
    <AppSegments v-if="!pull.mine" v-model="verdict" label="What the review decides" :options="VERDICTS" />
    <button type="submit" class="btn" :disabled="!!problem || posting.busy()" :title="problem || hint('submit')">
      {{ posting.busy() ? 'Posting…' : review.comments?.length ? `Post with ${plural(review.comments.length, 'comment')}` : 'Post' }}
    </button>
    <p v-if="posting.error.value" class="review__error" role="alert">{{ posting.error.value }}</p>
  </form>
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
  min-height: 30px;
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
