<script setup lang="ts">
// What others wrote about a pull request, the newest first, with a way to answer.
import { computed, ref } from 'vue';
import type { PullReview } from '../api/types.gen';
import { t } from '../i18n';
import { ago, dateTime } from '../lib/format';
import { useNow } from '../lib/useNow';
import { call } from '../stores/call';
import LoadState from '../ui/LoadState.vue';
import MarkdownText from '../ui/MarkdownText.vue';
import { useResource } from '../ui/resource';
import AnswerField from './AnswerField.vue';
import StateGlyph from '../ui/StateGlyph.vue';
import { GLYPH_OF, type Dot } from './facts';

const props = defineProps<{ folder: string; number: number; /** What the agent said after it was sent the reviews: a text to begin an answer with. */ answer?: string }>();

const now = useNow();
const reviews = useResource(
  (signal) => call('GET /shipping/reviews', { query: { folder: props.folder, number: props.number }, signal }),
  { reloadOn: [() => props.number] },
);
const newest = computed(() => [...reviews.data.value?.reviews ?? []].reverse());
const told = (review: PullReview) => !!reviews.data.value?.told.includes(review.id);

const says = (r: PullReview): { dot: Dot; text: string } => (r.changes ? { dot: 'warn', text: t('asked for changes') }
  : r.approves ? { dot: 'ok', text: t('approved') } : { dot: 'none', text: t('commented') });
/** What is answered at the moment: a review by its ID, or a comment by its thread. */
const answering = ref('');
</script>

<template>
  <LoadState :of="reviews" :lines="2" failed="The reviews could not be loaded." :is-empty="(got) => !got.reviews.length">
    <template #default>
      <ul class="reviews">
        <li v-for="review in newest" :key="review.id">
          <div class="said">
            <header class="said__head">
              <StateGlyph :glyph="GLYPH_OF[says(review).dot]" label="" />
              <span class="said__who"><b>{{ review.author }}</b> {{ says(review).text }}</span>
              <a class="reach said__about" :href="review.url || undefined" target="_blank" rel="noopener" :title="dateTime(review.at, now)">{{ ago(review.at, now) }}</a>
              <span v-if="told(review)" class="said__about">Sent to the agent</span>
            </header>
            <button type="button" class="btn quiet at-end" :aria-label="t('Reply to {0}', review.author)" @click="answering = review.id">Reply</button>
            <MarkdownText v-if="review.text" class="said__text" :text="review.text" />
          </div>
          <AnswerField
            v-if="answering === review.id" :folder="folder" :number="number" :label="t('Your reply to {0}', review.author)"
            :start="told(review) ? answer : ''" @close="answering = ''"
          />
          <div v-for="comment in review.comments" :key="comment.thread" class="comment" :class="{ 'comment--resolved': comment.resolved }">
            <div class="said">
              <p class="said__head">
                <a class="reach said__where" :href="comment.url" target="_blank" rel="noopener"><code>{{ comment.path }}{{ comment.line ? `:${comment.line}` : '' }}</code></a>
                <span v-if="comment.resolved" class="said__about">Resolved</span>
              </p>
              <button v-if="!comment.resolved" type="button" class="btn quiet at-end" :aria-label="t('Reply to the comment on {0}', comment.path)" @click="answering = comment.thread">Reply</button>
              <MarkdownText class="said__text" :text="comment.text" />
            </div>
            <AnswerField
              v-if="answering === comment.thread" :folder="folder" :number="number" :thread="comment.thread" :label="t('Your reply to the comment on {0}', comment.path)" @close="answering = ''"
            />
          </div>
        </li>
      </ul>
    </template>
    <template #empty><p class="reviews__none">No reviews yet.</p></template>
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
  gap: 0 10px;
  min-height: var(--h-control);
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
  margin-left: 26px;
}
.comment {
  margin: 4px 0 0 26px;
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
    margin-left: calc(-1 * var(--beside));
  }
  li > .said > .btn {
    margin-left: calc(26px - var(--beside));
  }
}
</style>
