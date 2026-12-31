<script setup lang="ts">
// A problem that agents found in a pull request: what goes wrong, the lines of it, and
// whether it becomes a part of the review. One that is decided is a row, which opens again.
import { computed, ref } from 'vue';
import type { ReviewFinding } from '../../api/types.gen';
import CommentForm from '../../comments/CommentForm.vue';
import { highlightLines } from '../../lib/highlight';
import type { DiffFile, DiffLine } from '../../task/open/diff';
import AppIcon from '../../ui/AppIcon.vue';
import MarkdownText from '../../ui/MarkdownText.vue';
import { lineOf, type ReviewComment } from './draft';

const props = defineProps<{
  finding: ReviewFinding;
  files: readonly DiffFile[];
  /** Whether the changes on the page are those that the agents have read. */
  same: boolean;
  /** What it says in the review, once it is kept. */
  kept?: ReviewComment;
  dropped: boolean;
}>();
const emit = defineEmits<{ decide: [take: boolean]; write: [text: string] }>();

const AROUND = 2;
const opened = ref(false);
const writing = ref(false);
const open = computed(() => opened.value || (!props.kept && !props.dropped));
const place = computed(() => `${props.finding.path.split('/').at(-1)}${props.finding.line ? `:${props.finding.line}` : ''}`);

const isCode = ({ kind }: DiffLine) => kind !== 'cut' && kind !== 'note';
const lines = computed(() => {
  const found = lineOf(props.files, props.finding, props.same);
  if (!found) return [];
  const { file, at } = found;
  // What is around it, up to where the changes leave something out.
  let [from, to] = [at, at];
  while (from > 0 && at - from < AROUND && isCode(file.lines[from - 1]!)) from--;
  while (to < file.lines.length - 1 && to - at < AROUND && isCode(file.lines[to + 1]!)) to++;
  const part = file.lines.slice(from, to + 1);
  const colours = highlightLines(part.map((l) => l.text), file.path);
  return part.map((line, i) => ({ line, html: colours?.[i], here: from + i === at }));
});
/** The title stands above it already, unless the person has changed that. */
const text = computed(() => {
  const says = props.kept?.text ?? props.finding.text;
  return says.startsWith(`${props.finding.title}\n\n`) ? says.slice(props.finding.title.length + 2) : says;
});

function decide(take: boolean) {
  opened.value = false;
  writing.value = false;
  emit('decide', take);
}
</script>

<template>
  <li class="problem" :class="{ 'problem--open': open }" :aria-label="finding.title">
    <button v-if="kept || dropped" type="button" class="problem__row" :aria-expanded="open" @click="opened = !opened">
      <span class="problem__title">{{ finding.title }}</span>
      <span class="problem__quiet">{{ kept ? t('Kept') : t('Dropped') }}</span>
      <AppIcon class="problem__arrow" name="chevron-down" :size="14" />
    </button>
    <h3 v-else class="problem__title">{{ finding.title }}</h3>
    <template v-if="open">
      <span class="problem__quiet" :title="finding.path">{{ place }}</span>
      <div v-if="lines.length" class="problem__code">
        <div v-for="({ line, html, here }, i) in lines" :key="i" :class="[`is-${line.kind}`, { 'is-here': here }]">
          <span class="problem__no">{{ line.newLine ?? line.oldLine }}</span>
          <!-- The colours come from highlight.js, which escapes the code. -->
          <!-- eslint-disable-next-line vue/no-v-html -->
          <code v-if="html !== undefined" class="hljs" v-html="html" />
          <code v-else>{{ line.text }}</code>
        </div>
      </div>
      <CommentForm
        v-if="kept && writing" :model-value="kept.text" :label="t('Comment on {0}', place)" verb="OK" undo="Drop"
        :send="() => { writing = false; }" @update:model-value="emit('write', $event)" @undo="decide(false)"
      />
      <MarkdownText v-else class="problem__text" typed :text="text" />
      <div v-if="!writing" class="problem__foot">
        <button v-if="!kept" type="button" class="btn quiet lead" title="Adds it to your review" @click="decide(true)">{{ t('Keep', { as: 'problem' }) }}</button>
        <button v-if="!dropped" type="button" class="btn quiet" :class="{ 'at-edge': kept }" title="Leaves it out of your review" @click="decide(false)">Drop</button>
        <button v-if="kept" type="button" class="icon-btn" aria-label="Edit comment" title="Edit comment" @click="writing = true"><AppIcon name="edit" :size="14" /></button>
      </div>
    </template>
  </li>
</template>

<style scoped>
.problem {
  display: flex;
  flex-direction: column;
  gap: 8px;
  border: 1px solid var(--rule);
  border-radius: var(--r-lg);
  background: var(--bg-card);
}
.problem--open {
  padding: 14px 16px;
}
.problem__row {
  display: flex;
  align-items: center;
  gap: 10px;
  min-height: max(40px, var(--touch));
  padding: 0 16px;
  border: none;
  border-radius: inherit;
  background: none;
  color: var(--ink);
  font: inherit;
  text-align: left;
  cursor: pointer;
}
.problem:not(.problem--open) > .problem__row:hover {
  background: var(--bg-hover);
}
.problem--open > .problem__row {
  margin: -14px -16px;
}
.problem__arrow {
  flex: none;
  color: var(--ink-3);
  transition: transform var(--dur-hover);
}
.problem--open .problem__arrow {
  transform: rotate(180deg);
}
.problem__title {
  margin: 0;
  color: var(--ink);
  font-size: var(--fs-base);
  font-weight: var(--fw-medium);
  line-height: 1.4;
}
.problem:not(.problem--open) .problem__title {
  overflow: hidden;
  color: var(--ink-2);
  font-size: var(--fs-base);
  text-overflow: ellipsis;
  white-space: nowrap;
}
.problem__row > .problem__title {
  flex: 1;
  min-width: 0;
}
.problem__quiet {
  flex: none;
  color: var(--ink-3);
  font-size: var(--fs-sm);
}
.problem--open > .problem__quiet {
  margin-top: -6px;
}
.problem__code {
  padding: 6px 0;
  border-radius: var(--r-sm);
  background: var(--tint-neutral);
  font: var(--fs-xs) / 1.6 var(--font-mono);
}
.problem__code > div {
  display: grid;
  grid-template-columns: 40px 1fr;
}
.problem__code > .is-here {
  background: color-mix(in srgb, var(--ink) 9%, transparent);
}
.problem__code > .is-del > code {
  opacity: 0.6;
  text-decoration: line-through;
}
.problem__no {
  padding-right: 10px;
  color: var(--ink-2);
  text-align: right;
  font-variant-numeric: tabular-nums;
  user-select: none;
}
.problem__code code {
  min-width: 0;
  padding: 0 12px 0 0;
  background: none;
  font: inherit;
  overflow-wrap: anywhere;
  white-space: pre-wrap;
}
.problem__text {
  color: var(--ink-2);
  font-size: var(--fs-base);
  line-height: 1.5;
}
.problem__foot {
  display: flex;
  gap: 8px;
}
</style>
