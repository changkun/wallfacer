<script setup lang="ts">
// What was written on GitHub about a pull request, the newest first, with a way to answer.
import { computed, ref } from 'vue';
import type { PullComment, PullReview, PullReviews } from '../api/types.gen';
import { t } from '../i18n';
import { ago, dateTime } from '../lib/format';
import { basename } from '../lib/paths';
import { useNow } from '../lib/useNow';
import MarkdownText from '../ui/MarkdownText.vue';
import StateGlyph from '../ui/StateGlyph.vue';
import AnswerField from './AnswerField.vue';
import { GLYPH_OF, type Dot } from './facts';
import { saysMore } from './pullTalk';

const props = defineProps<{
  folder: string;
  number: number;
  said: PullReviews;
  /** What the agent said after it was sent the reviews: a text to begin an answer with. */
  answer?: string;
}>();
const emit = defineEmits<{ posted: [] }>();

const now = useNow();
const says = (r: PullReview): { dot: Dot; text: string } => (r.changes ? { dot: 'warn', text: t('asked for changes') }
  : r.approves ? { dot: 'ok', text: t('approved') } : COMMENTED);
const COMMENTED: { dot: Dot; text: string } = { dot: 'none', text: t('commented') };

interface Entry extends PullComment {
  key: string;
  does: { dot: Dot; text: string };
  told: boolean;
  /** It is more than its comments on lines, which have an answer each. */
  whole: boolean;
  lines: PullReview['comments'];
}
const entries = computed(() => {
  const { reviews, comments, told } = props.said;
  const all: Entry[] = [
    ...reviews.filter((r) => saysMore(r) || r.comments.length).map((r) => ({ ...r, key: r.id, does: says(r), told: told.includes(r.id), whole: saysMore(r), lines: r.comments })),
    ...comments.map((c, i) => ({ ...c, key: c.url || `comment ${i}`, does: COMMENTED, told: false, whole: true, lines: [] })),
  ];
  return all.sort((a, b) => Date.parse(b.at) - Date.parse(a.at));
});
/** What is answered at the moment: an entry by its key, or a comment on a line by its thread. */
const answering = ref('');
</script>

<template>
  <ul class="reviews">
    <li v-for="entry in entries" :key="entry.key">
      <div class="said">
        <header class="said__head">
          <StateGlyph :glyph="GLYPH_OF[entry.does.dot]" label="" />
          <span class="said__who"><b>{{ entry.author }}</b> {{ entry.does.text }}</span>
          <a class="reach said__about" :href="entry.url || undefined" target="_blank" rel="noopener" :title="dateTime(entry.at, now)">{{ ago(entry.at, now) }}</a>
          <span v-if="entry.told" class="said__about">Sent to the agent</span>
        </header>
        <button v-if="entry.whole" type="button" class="btn quiet at-end" :aria-label="t('Reply to {0}', entry.author)" @click="answering = entry.key">Reply</button>
        <MarkdownText v-if="entry.text" class="said__text" :text="entry.text" />
      </div>
      <AnswerField
        v-if="answering === entry.key" :folder="folder" :number="number" :label="t('Your reply to {0}', entry.author)"
        :start="entry.told ? answer : ''" @close="answering = ''" @posted="emit('posted')"
      />
      <div v-for="comment in entry.lines" :key="comment.thread" class="comment">
        <div class="said">
          <p class="said__head">
            <a class="reach said__where" :href="comment.url" target="_blank" rel="noopener"><code>{{ comment.path }}{{ comment.line ? `:${comment.line}` : '' }}</code></a>
            <span v-if="comment.resolved" class="said__about">Resolved</span>
          </p>
          <button v-if="!comment.resolved" type="button" class="btn quiet at-end" :aria-label="t('Reply to the comment on {0}', comment.path)" @click="answering = comment.thread">Reply</button>
          <MarkdownText class="said__text" :text="comment.text" />
        </div>
        <div v-for="(reply, i) in comment.replies" :key="reply.url || i" class="said said--reply">
          <p class="said__head">
            <span class="said__who"><b>{{ reply.author }}</b> {{ t('replied') }}</span>
            <a class="reach said__about" :href="reply.url || undefined" target="_blank" rel="noopener" :title="dateTime(reply.at, now)">{{ ago(reply.at, now) }}</a>
          </p>
          <MarkdownText class="said__text" :text="reply.text" />
        </div>
        <AnswerField
          v-if="answering === comment.thread" :folder="folder" :number="number" :thread="comment.thread" :label="t('Your reply to the comment on {0}', basename(comment.path))"
          @close="answering = ''" @posted="emit('posted')"
        />
      </div>
    </li>
  </ul>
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
.said--reply {
  margin-left: 16px;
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
