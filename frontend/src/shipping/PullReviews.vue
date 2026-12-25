<script setup lang="ts">
// What others wrote about a pull request, the newest first, with a way to answer.
import { computed, ref } from 'vue';
import { api } from '../api/client';
import type { Full } from '../api/types';
import type { PullReview, PullReviews } from '../api/types.gen';
import { ago, dateTime } from '../lib/format';
import { useNow } from '../lib/useNow';
import { inWorkspace } from '../stores/openWorkspace';
import LoadState from '../ui/LoadState.vue';
import MarkdownText from '../ui/MarkdownText.vue';
import { useResource } from '../ui/resource';
import AnswerField from './AnswerField.vue';
import StateDot from './StateDot.vue';
import type { Dot } from './facts';

const props = defineProps<{ folder: string; number: number; /** What the agent said after it was sent the reviews: a text to begin an answer with. */ answer?: string }>();

const now = useNow();
const reviews = useResource((signal) => {
  const query = new URLSearchParams({ folder: props.folder, number: String(props.number) });
  return api<Full<PullReviews>>('GET', inWorkspace(`/shipping/reviews?${query}`), undefined, signal);
}, { reloadOn: [() => props.number] });
const newest = computed(() => [...reviews.data.value?.reviews ?? []].reverse());
const told = (review: Full<PullReview>) => !!reviews.data.value?.told.includes(review.id);

const says = (r: Full<PullReview>): { dot: Dot; text: string } => (r.changes ? { dot: 'warn', text: 'asked for changes' }
  : r.approves ? { dot: 'ok', text: 'approved' } : { dot: 'none', text: 'commented' });
/** What is answered at the moment: a review by its ID, or a comment by its thread. */
const answering = ref('');
</script>

<template>
  <LoadState :of="reviews" failed="The reviews could not be loaded." :is-empty="(got) => !got.reviews.length">
    <template #default>
      <ul class="reviews">
        <li v-for="review in newest" :key="review.id">
          <div class="said">
            <header class="said__head">
              <StateDot :dot="says(review).dot" />
              <span class="said__who"><b>{{ review.author }}</b> {{ says(review).text }}</span>
              <a class="said__about" :href="review.url || undefined" target="_blank" rel="noopener" :title="dateTime(review.at, now)">{{ ago(review.at, now) }}</a>
              <span v-if="told(review)" class="said__about">The agent has it</span>
            </header>
            <button type="button" class="btn quiet" :aria-label="`Answer ${review.author}`" @click="answering = review.id">Answer</button>
            <MarkdownText v-if="review.text" class="said__text" :text="review.text" />
          </div>
          <AnswerField
            v-if="answering === review.id" :folder="folder" :number="number" :label="`Answer to ${review.author}`"
            :start="told(review) ? answer : ''" @close="answering = ''"
          />
          <div v-for="comment in review.comments" :key="comment.thread" class="comment" :class="{ 'comment--resolved': comment.resolved }">
            <div class="said">
              <p class="said__head">
                <a class="said__where" :href="comment.url" target="_blank" rel="noopener"><code>{{ comment.path }}{{ comment.line ? `:${comment.line}` : '' }}</code></a>
                <span v-if="comment.resolved" class="said__about">Resolved</span>
              </p>
              <button v-if="!comment.resolved" type="button" class="btn quiet" :aria-label="`Answer the comment on ${comment.path}`" @click="answering = comment.thread">Answer</button>
              <MarkdownText class="said__text" :text="comment.text" />
            </div>
            <AnswerField
              v-if="answering === comment.thread" :folder="folder" :number="number" :thread="comment.thread" :label="`Answer to the comment on ${comment.path}`" @close="answering = ''"
            />
          </div>
        </li>
      </ul>
    </template>
    <template #empty><p class="reviews__none">Nobody has written a review.</p></template>
  </LoadState>
</template>

<style scoped>
.reviews {
  container: reviews / inline-size;
  display: flex;
  flex-direction: column;
  gap: 10px;
  margin: 0;
  padding: 2px 0 8px;
  list-style: none;
  font-size: var(--fs-base);
}
.said {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  align-items: center;
}
.said__head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0 8px;
  min-height: 28px;
  margin: 0;
}
.said__who b {
  font-weight: var(--fw-medium);
}
.said__about,
.said__where {
  color: var(--ink-3);
  font-size: var(--fs-sm);
  text-decoration: none;
}
.said__where {
  min-width: 0;
  color: var(--ink-2);
  overflow-wrap: anywhere;
}
a[href].said__about:hover,
.said__where:hover {
  text-decoration: underline;
  text-underline-offset: 3px;
}
.said__text {
  grid-column: 1 / -1;
  color: var(--ink-2);
}
/* Below the name, which stands after the dot. */
li > .said > .said__text {
  margin-left: 16px;
}
.comment {
  margin: 4px 0 0 3px;
  padding-left: 13px;
  border-left: 1px solid var(--rule-2);
}
.comment--resolved {
  opacity: 0.6;
}
.reviews__none {
  margin: 0;
  color: var(--ink-3);
  font-size: var(--fs-base);
}
/* Beside a task there is no room at the end of the line. */
@container reviews (max-width: 420px) {
  .said {
    grid-template-columns: minmax(0, 1fr);
  }
  .said > .btn {
    order: 1;
    justify-self: start;
    margin-left: -8px;
  }
  li > .said > .btn {
    margin-left: 8px;
  }
}
</style>
