<script setup lang="ts">
// A pull request that no task has made: what it changes, with comments on its lines, and
// beside it what agents say and the review of the person.
import { computed, nextTick, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { api } from '../../api/client';
import type { Full } from '../../api/types';
import type { PullReadingAnswer } from '../../api/types.gen';
import { plural } from '../../lib/format';
import { SHIPPING } from '../../lib/links';
import { inWorkspace } from '../../stores/openWorkspace';
import { commentOn, fileKey, parseDiff, placeOf, type DiffFile, type DiffLine } from '../../task/open/diff';
import DiffFileView from '../../task/open/DiffFileView.vue';
import { keepFresh } from '../../ui/keepFresh';
import LoadState from '../../ui/LoadState.vue';
import MarkdownText from '../../ui/MarkdownText.vue';
import PageFrame from '../../ui/PageFrame.vue';
import { useResource } from '../../ui/resource';
import { idOf, useReviewStore, type Pull, type PullPlace } from './draft';
import LineNote from './LineNote.vue';
import ReadingPart from './ReadingPart.vue';
import ReviewForm from './ReviewForm.vue';

const route = useRoute();
const router = useRouter();
const place = computed<PullPlace>(() => ({ folder: String(route.query.folder ?? ''), number: Number(route.query.number) || 0 }));
const id = computed(() => idOf(place.value));
const query = () => new URLSearchParams({ folder: place.value.folder, number: String(place.value.number) });

const pull = useResource((signal) => api<Pull>('GET', inWorkspace(`/shipping/review?${query()}`), undefined, signal), { forgetOn: [id] });
const reading = keepFresh(
  useResource((signal) => api<Full<PullReadingAnswer>>('GET', inWorkspace(`/shipping/review/reading?${query()}`), undefined, signal), { forgetOn: [id] }),
  (got) => got?.reading?.state === 'looking' || got?.reading?.state === 'checking',
);
const files = computed(() => parseDiff(pull.data.value?.diff ?? ''));
const sum = (of: 'adds' | 'dels') => files.value.reduce((n, f) => n + f[of], 0);
const about = computed(() => (pull.data.value
  ? `${pull.data.value.author} · ${plural(files.value.length, 'file')}, ${plural(sum('adds'), 'line')} added, ${sum('dels')} removed` : ''));

const reviews = useReviewStore();
const comments = computed(() => new Map(reviews.of(id.value).comments.map((c) => [c.at, c])));
const below = computed(() => new Set(comments.value.keys()));
const writing = ref('');
function comment(file: DiffFile, line: DiffLine) {
  writing.value = placeOf(file, line);
  if (!below.value.has(writing.value)) reviews.comment(id.value, commentOn(file, line, ''));
}
watch([pull.data, reading.data], ([shown, got]) => {
  if (shown && got?.reading) reviews.take(id.value, got.reading, shown, files.value);
}, { immediate: true });

/** Agents read the last commit, which can be a newer one than this page shows. What they find belongs to its lines. */
async function begun(answer: Full<PullReadingAnswer>) {
  if (answer.reading?.head !== pull.data.value?.head) await pull.reload();
  reading.data.value = answer;
}

const target = ref('');
/** Shows a comment again, also when it was the last one that was shown. */
async function show(at: string) {
  target.value = '';
  await nextTick();
  target.value = at;
}
</script>

<template>
  <PageFrame width="full" :title="pull.data.value?.title ?? `Pull request #${place.number}`" :description="about">
    <template #actions>
      <a v-if="pull.data.value" class="btn quiet" :href="pull.data.value.url" target="_blank" rel="noopener">#{{ place.number }} on GitHub</a>
    </template>
    <LoadState :of="pull" failed="The pull request could not be loaded.">
      <template #default="{ value }">
        <div class="pull">
          <aside class="pull__side">
            <LoadState :of="reading" failed="What agents found could not be loaded.">
              <template #default="{ value: got }"><ReadingPart :place="place" :reading="got.reading" :head="value.head" @begun="begun" /></template>
            </LoadState>
            <ReviewForm :place="place" :pull="value" :files="files" @show="show" @posted="router.push(SHIPPING)" />
          </aside>
          <div class="pull__changes">
            <div v-if="value.text.trim()" class="pull__text"><MarkdownText :text="value.text" /></div>
            <p v-if="!files.length" class="pull__none">It changes no file.</p>
            <DiffFileView
              v-for="f in files" :key="fileKey(f)" :file="f" :target="target" :below="below" commentable @comment="comment(f, $event)"
            >
              <template #below="{ line, at }">
                <LineNote
                  :comment="comments.get(at)!" :writing="writing === at" @edit="writing = at" @done="writing = ''"
                  @write="reviews.comment(id, commentOn(f, line, $event))" @remove="reviews.remove(id, at)"
                />
              </template>
            </DiffFileView>
          </div>
        </div>
      </template>
    </LoadState>
  </PageFrame>
</template>

<style scoped>
.pull {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(280px, 360px);
  align-items: start;
  gap: 24px;
}
.pull__side {
  position: sticky;
  top: 16px;
  order: 1;
  display: flex;
  flex-direction: column;
  gap: 16px;
}
.pull__changes {
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.pull__text {
  padding-bottom: 6px;
  font-size: var(--fs-base);
}
.pull__none {
  margin: 0;
  color: var(--ink-3);
}
@media (max-width: 1000px) {
  .pull {
    grid-template-columns: minmax(0, 1fr);
  }
  /* What agents say stands above the changes, and the form below them. */
  .pull__side {
    display: contents;
  }
  .pull__side > :last-child {
    order: 1;
  }
}
</style>
