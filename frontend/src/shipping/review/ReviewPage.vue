<script setup lang="ts">
// A pull request that no task has made. What agents say of it comes first, with one card for
// each problem, then what the person has written. The description and the changes are behind
// that, with what others have written on GitHub, and the answer is at the foot.
import { computed, nextTick, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import type { PullReadingAnswer } from '../../api/types.gen';
import { t } from '../../i18n';
import { SHIPPING } from '../../lib/links';
import { call } from '../../stores/call';
import { commentOn, fileKey, parseDiff, placeOf, type DiffFile, type DiffLine } from '../../task/open/diff';
import DiffFileView from '../../task/open/DiffFileView.vue';
import AppIcon from '../../ui/AppIcon.vue';
import { useOneThing } from '../../ui/bar';
import ChangeSize from '../../ui/ChangeSize.vue';
import { keepFresh } from '../../ui/keepFresh';
import LoadState from '../../ui/LoadState.vue';
import MarkdownText from '../../ui/MarkdownText.vue';
import PageFrame from '../../ui/PageFrame.vue';
import { useResource } from '../../ui/resource';
import PullTalk from '../PullTalk.vue';
import PullThread from '../PullThread.vue';
import { sizeOfTalk, usePullTalk } from '../pullTalk';
import { idOf, problemOf, useReviewStore, type PullPlace } from './draft';
import LineNote from './LineNote.vue';
import OwnComments from './OwnComments.vue';
import ProblemCard from './ProblemCard.vue';
import ReadingPart from './ReadingPart.vue';
import ReviewForm from './ReviewForm.vue';

useOneThing(() => ({ label: t('Shipping'), to: SHIPPING, over: true }));
const route = useRoute();
const router = useRouter();
const place = computed<PullPlace>(() => ({ folder: String(route.query.folder ?? ''), number: Number(route.query.number) || 0 }));
const id = computed(() => idOf(place.value));

const pull = useResource((signal) => call('GET /shipping/review', { query: { ...place.value }, signal }), { forgetOn: [id] });
const reading = keepFresh(
  useResource((signal) => call('GET /shipping/review/reading', { query: { ...place.value }, signal }), { forgetOn: [id] }),
  (got) => got?.reading?.state === 'looking' || got?.reading?.state === 'checking',
);
const files = computed(() => parseDiff(pull.data.value?.diff ?? ''));
const sum = (of: 'adds' | 'dels') => files.value.reduce((n, f) => n + f[of], 0);

const reviews = useReviewStore();
const draft = computed(() => reviews.of(id.value));
const done = computed(() => (reading.data.value?.reading?.state === 'done' ? reading.data.value.reading : undefined));
const same = computed(() => done.value?.head === pull.data.value?.head);
const problems = computed(() => (done.value?.findings ?? []).map((finding) => {
  const key = problemOf(finding);
  return { key, finding, kept: draft.value.comments.find((c) => c.problem === key), dropped: draft.value.dropped.includes(key) };
}));
const undecided = computed(() => done.value && problems.value.filter((p) => !p.kept && !p.dropped).length);

/** What has no card: the comments of the person, and the ones on problems that are gone. */
const own = computed(() => {
  const order = new Map(files.value.map((f, i) => [f.path, i]));
  const carded = new Set(problems.value.map((p) => p.key));
  return draft.value.comments.filter((c) => c.problem === undefined || !carded.has(c.problem))
    .sort((a, b) => (order.get(a.path) ?? 0) - (order.get(b.path) ?? 0) || a.line - b.line);
});
const comments = computed(() => new Map(own.value.map((c) => [c.at, c])));
const written = computed(() => new Set(comments.value.keys()));
const writing = ref('');
function comment(file: DiffFile, line: DiffLine) {
  writing.value = placeOf(file, line);
  if (!written.value.has(writing.value)) reviews.comment(id.value, commentOn(file, line, ''));
}

const onGitHub = usePullTalk(() => (place.value.number ? [{ ...place.value, repository: '' }] : []), () => files.value);
const said = computed(() => onGitHub.all.data.value?.[0]?.said);
const size = computed(() => (said.value ? sizeOfTalk(said.value) : 0));
const below = computed(() => new Set([...written.value, ...onGitHub.placed.value.keys()]));
watch([pull.data, reading.data], ([shown, got]) => {
  if (shown && got?.reading) reviews.follow(id.value, got.reading, shown, files.value);
}, { immediate: true });

/** Agents read the last commit, which can be a newer one than this page shows. What they find belongs to its lines. */
async function begun(answer: PullReadingAnswer) {
  if (answer.reading?.head !== pull.data.value?.head) await pull.reload();
  reading.data.value = answer;
}

const changes = ref<HTMLDetailsElement | null>(null);
const target = ref('');
/** Shows a comment again, also when it was the last one that was shown. */
async function show(at: string) {
  changes.value!.open = true;
  target.value = '';
  await nextTick();
  target.value = at;
}
</script>

<template>
  <PageFrame :title="pull.data.value?.title ?? t('Pull request #{0}', place.number)" :description="pull.data.value?.author">
    <template #actions>
      <a v-if="pull.data.value" class="btn quiet at-edge at-end" :href="pull.data.value.url" target="_blank" rel="noopener">#{{ place.number }} on GitHub</a>
    </template>
    <LoadState :of="pull" failed="The pull request could not be loaded.">
      <template #default="{ value }">
        <div class="pull">
          <LoadState :of="reading" failed="The agent review could not be loaded.">
            <template #default="{ value: got }"><ReadingPart :place="place" :reading="got.reading" :head="value.head" @begun="begun" /></template>
          </LoadState>
          <ul v-if="problems.length" class="pull__problems" aria-label="Problems">
            <ProblemCard
              v-for="p in problems" :key="p.key" :finding="p.finding" :files="files" :same="same" :kept="p.kept" :dropped="p.dropped"
              @decide="reviews.decide(id, p.finding, $event, files, same)" @write="reviews.comment(id, { ...p.kept!, text: $event })"
            />
          </ul>
          <OwnComments v-if="own.length" :comments="own" :files="files" @show="show" @remove="reviews.remove(id, $event)" />
          <div>
            <details v-if="value.text.trim()" class="pull__part">
              <summary><AppIcon name="chevron-right" :size="12" /> Description</summary>
              <MarkdownText :text="value.text" />
            </details>
            <details v-if="size || onGitHub.all.error.value" class="pull__part" open>
              <summary><AppIcon name="chevron-right" :size="12" /> Comments <span v-if="size" class="pull__size">{{ size }}</span></summary>
              <LoadState :of="onGitHub.all" failed="The comments on GitHub could not be loaded.">
                <template #default><PullTalk v-if="said" :folder="place.folder" :number="place.number" :said="said" @posted="onGitHub.all.reload()" /></template>
              </LoadState>
            </details>
            <details ref="changes" class="pull__part">
              <summary>
                <AppIcon name="chevron-right" :size="12" /> Changes
                <span class="pull__size">{{ tn(files.length, '{0} file', '{0} files') }}</span>
                <ChangeSize v-if="files.length" class="pull__sum" :added="sum('adds')" :removed="sum('dels')" short />
              </summary>
              <div class="pull__changes">
                <p v-if="!files.length" class="pull__none">No files changed.</p>
                <DiffFileView
                  v-for="f in files" :key="fileKey(f)" :file="f" :several="files.length > 1" :target="target" :below="below" commentable @comment="comment(f, $event)"
                >
                  <template #below="{ line, at }">
                    <PullThread v-for="talk in onGitHub.placed.value.get(at)" :key="talk.comment.thread" :talk="talk" @posted="onGitHub.all.reload()" />
                    <LineNote
                      v-if="comments.has(at)" :comment="comments.get(at)!" :writing="writing === at" @edit="writing = at" @done="writing = ''"
                      @write="reviews.comment(id, { ...commentOn(f, line, $event), problem: comments.get(at)!.problem })" @remove="reviews.remove(id, comments.get(at)!.problem ?? at)"
                    />
                  </template>
                </DiffFileView>
              </div>
            </details>
          </div>
          <ReviewForm :place="place" :pull="value" :files="files" :undecided="undecided" @posted="router.push(SHIPPING)" />
        </div>
      </template>
    </LoadState>
  </PageFrame>
</template>

<style scoped>
.pull {
  display: flex;
  flex-direction: column;
  gap: 18px;
}
.pull__problems {
  display: grid;
  gap: 10px;
  margin: 0;
  padding: 0;
  list-style: none;
}
.pull__part {
  border-top: 1px solid var(--rule);
}
.pull__part:last-child {
  border-bottom: 1px solid var(--rule);
}
.pull__part > summary {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: max(40px, var(--touch));
  font-size: var(--fs-base);
  font-weight: var(--fw-medium);
  list-style: none;
  cursor: pointer;
}
.pull__part > summary::-webkit-details-marker {
  display: none;
}
.pull__part > summary > svg {
  flex: none;
  color: var(--ink-4);
}
.pull__part[open] > summary > svg {
  rotate: 90deg;
}
.pull__part > .markdown-text {
  padding-bottom: 14px;
  font-size: var(--fs-base);
}
.pull__size {
  color: var(--ink-3);
  font-size: var(--fs-sm);
  font-weight: 400;
}
.pull__sum {
  margin-left: auto;
}
.pull__changes {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding-bottom: 14px;
}
.pull__none {
  margin: 0;
  color: var(--ink-3);
}
</style>
